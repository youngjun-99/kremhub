package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registryevents"
	"github.com/distribution/distribution/v3/internal/repositoryname"
)

type ScanResult struct {
	Digest                               string
	Report                               []byte
	SBOM                                 []byte
	Critical, High, Medium, Low, Unknown int
}
type ScanRunner interface {
	Scan(context.Context, string) (ScanResult, error)
}
type trivyRunner struct {
	path, registry, username, password string
	insecure                           bool
}

func (t trivyRunner) configured() bool {
	return t.path != "" && t.registry != "" && validScanRegistry(t.registry) == nil
}

func validScanRegistry(registry string) error {
	if registry == "" {
		return errors.New("KREMISTRY_SCAN_REGISTRY is required")
	}
	if strings.Contains(registry, "://") || strings.ContainsAny(registry, "/@ \t\r\n") {
		return errors.New("KREMISTRY_SCAN_REGISTRY must be a registry host[:port] without scheme, path, or credentials")
	}
	return nil
}

func (t trivyRunner) Scan(ctx context.Context, target string) (ScanResult, error) {
	if t.path == "" {
		return ScanResult{}, errors.New("Trivy unavailable: configure KREMISTRY_TRIVY_PATH with a verified operator-installed binary")
	}
	registry := strings.TrimSuffix(strings.TrimSpace(t.registry), "/")
	if err := validScanRegistry(registry); err != nil {
		return ScanResult{}, fmt.Errorf("Trivy unavailable: %w", err)
	}
	qualifiedTarget := registry + "/" + target
	credentialEnv := []string{"TRIVY_USERNAME=" + t.username, "TRIVY_PASSWORD=" + t.password}
	baseArgs := []string{"image", "--quiet"}
	if t.insecure {
		baseArgs = append(baseArgs, "--insecure")
	}
	reportArgs := append(append([]string{}, baseArgs...), "--format", "json", "--", qualifiedTarget)
	report, err := runScanCommand(ctx, t.path, reportArgs, credentialEnv)
	if err != nil {
		return ScanResult{}, err
	}
	var parsed struct {
		Results []struct {
			Vulnerabilities []struct {
				Severity string `json:"Severity"`
			} `json:"Vulnerabilities"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(report, &parsed); err != nil {
		return ScanResult{}, fmt.Errorf("parse Trivy report: %w", err)
	}
	result := ScanResult{Report: report}
	for _, group := range parsed.Results {
		for _, v := range group.Vulnerabilities {
			switch strings.ToUpper(v.Severity) {
			case "CRITICAL":
				result.Critical++
			case "HIGH":
				result.High++
			case "MEDIUM":
				result.Medium++
			case "LOW":
				result.Low++
			default:
				result.Unknown++
			}
		}
	}
	sbomArgs := append(append([]string{}, baseArgs...), "--format", "cyclonedx", "--", qualifiedTarget)
	sbom, err := runScanCommand(ctx, t.path, sbomArgs, credentialEnv)
	if err != nil {
		return ScanResult{}, fmt.Errorf("generate CycloneDX SBOM: %w", err)
	}
	result.SBOM = sbom
	return result, nil
}
func runScanCommand(ctx context.Context, path string, args, environment []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = mergeEnvironment(os.Environ(), environment)
	var out scanOutput
	var stderr scanOutput
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("Trivy execution failed: %w", err)
	}
	if out.truncated {
		return nil, errors.New("Trivy output exceeded 16 MiB")
	}
	return []byte(out.String()), nil
}

func mergeEnvironment(base, overrides []string) []string {
	keys := map[string]bool{}
	for _, value := range overrides {
		if key, _, ok := strings.Cut(value, "="); ok {
			keys[key] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, value := range base {
		key, _, ok := strings.Cut(value, "=")
		if !ok || !keys[key] {
			out = append(out, value)
		}
	}
	return append(out, overrides...)
}

type scanOutput struct {
	strings.Builder
	truncated bool
}

func (b *scanOutput) Write(p []byte) (int, error) {
	n := len(p)
	const max = 16 << 20
	if b.Len()+len(p) > max {
		room := max - b.Len()
		if room > 0 {
			_, _ = b.Builder.Write(p[:room])
		}
		b.truncated = true
		return n, nil
	}
	_, err := b.Builder.Write(p)
	return n, err
}

type scanManager struct {
	store  *store.Store
	runner ScanRunner
	queue  chan string
}

func newScanManager(s *store.Store, runner ScanRunner) *scanManager {
	m := &scanManager{store: s, runner: runner, queue: make(chan string, 128)}
	_ = s.FailInterruptedArtifactScans(context.Background())
	for range 2 {
		go m.worker()
	}
	registryevents.Register(m.onEvent)
	return m
}
func (m *scanManager) enqueue(id string) bool {
	select {
	case m.queue <- id:
		return true
	default:
		return false
	}
}
func (m *scanManager) onEvent(event registryevents.Event) {
	if event.Type != "push" {
		return
	}
	enabled, _ := m.store.GetSetting(context.Background(), store.SettingScanOnPush)
	if enabled != "true" {
		return
	}
	x := &store.ArtifactScan{Repository: event.Repository, Reference: event.Reference, Digest: event.Digest}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if m.store.CreateArtifactScan(ctx, x) == nil {
		if !m.enqueue(x.ID) {
			m.failQueued(x.ID, "scan queue is full")
		}
	}
}
func (m *scanManager) failQueued(id, message string) {
	x, err := m.store.GetArtifactScan(context.Background(), id)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	x.Status = "failed"
	x.Error = message
	x.FinishedAt = &now
	_ = m.store.UpdateArtifactScan(context.Background(), x)
}
func (m *scanManager) worker() {
	for id := range m.queue {
		m.run(id)
	}
}
func (m *scanManager) run(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	x, err := m.store.GetArtifactScan(ctx, id)
	cancel()
	if err != nil {
		return
	}
	started := time.Now().UTC()
	x.Status = "running"
	x.StartedAt = &started
	_ = m.store.UpdateArtifactScan(context.Background(), x)
	timeout := 300
	if raw, e := m.store.GetSetting(context.Background(), store.SettingScanTimeoutSeconds); e == nil {
		if n, e := strconv.Atoi(raw); e == nil {
			timeout = n
		}
	}
	runCtx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	target := scanTarget(x)
	result, err := m.runner.Scan(runCtx, target)
	cancel()
	finished := time.Now().UTC()
	x.FinishedAt = &finished
	if err != nil {
		x.Status = "failed"
		x.Error = err.Error()
	} else {
		x.Status = "succeeded"
		x.Digest = result.Digest
		x.Report = string(result.Report)
		x.SBOM = string(result.SBOM)
		x.CriticalCount = result.Critical
		x.HighCount = result.High
		x.MediumCount = result.Medium
		x.LowCount = result.Low
		x.UnknownCount = result.Unknown
	}
	_ = m.store.UpdateArtifactScan(context.Background(), x)
	registryevents.Emit(registryevents.Event{Type: "scan", Repository: x.Repository, Reference: x.Reference, Digest: x.Digest, Detail: x.Status})
}
func scanTarget(x *store.ArtifactScan) string {
	ref := x.Reference
	if x.Digest != "" {
		ref = x.Digest
	}
	sep := ":"
	if strings.Contains(ref, ":") {
		sep = "@"
	}
	target := x.Repository + sep + ref
	return target
}

func (h *Handler) handleTriggerScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repository string `json:"repository"`
		Reference  string `json:"reference"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	repo, err := repositoryname.Normalize(req.Repository)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid repository")
		return
	}
	if req.Reference == "" || strings.ContainsAny(req.Reference, "/@ \t\r\n") {
		writeError(w, http.StatusBadRequest, "invalid reference")
		return
	}
	x := &store.ArtifactScan{Repository: repo, Reference: req.Reference}
	if err := h.store.CreateArtifactScan(r.Context(), x); err != nil {
		writeStoreError(w, err)
		return
	}
	if !h.scans.enqueue(x.ID) {
		h.scans.failQueued(x.ID, "scan queue is full")
		writeError(w, http.StatusServiceUnavailable, "scan queue is full")
		return
	}
	h.auditMutation(r, "scan_trigger", x.ID)
	writeJSON(w, http.StatusAccepted, map[string]any{"scan": x})
}
func (h *Handler) handleListScans(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, next, err := h.store.ListArtifactScans(r.Context(), r.URL.Query().Get("repository"), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, x := range items {
		x.Report = ""
		x.SBOM = ""
	}
	if items == nil {
		items = []*store.ArtifactScan{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scans": items, "nextCursor": next})
}
func (h *Handler) handleGetScan(w http.ResponseWriter, r *http.Request) {
	x, err := h.store.GetArtifactScan(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scan": x})
}
func (h *Handler) handleGetScanSettings(w http.ResponseWriter, r *http.Request) {
	enabled, _ := h.store.GetSetting(r.Context(), store.SettingScanOnPush)
	timeout := 300
	if raw, err := h.store.GetSetting(r.Context(), store.SettingScanTimeoutSeconds); err == nil {
		timeout, _ = strconv.Atoi(raw)
	}
	writeJSON(w, http.StatusOK, map[string]any{"scanOnPush": enabled == "true", "timeoutSeconds": timeout, "maxConcurrency": 2, "trivyConfigured": h.scans != nil && h.scans.configured(), "trivyInsecure": h.scans != nil && h.scans.insecure()})
}

func (m *scanManager) configured() bool {
	if runner, ok := m.runner.(interface{ configured() bool }); ok {
		return runner.configured()
	}
	return m.runner != nil
}

func (m *scanManager) insecure() bool {
	runner, ok := m.runner.(trivyRunner)
	return ok && runner.insecure
}
func (h *Handler) handlePutScanSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ScanOnPush     bool `json:"scanOnPush"`
		TimeoutSeconds int  `json:"timeoutSeconds"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.TimeoutSeconds < 30 || req.TimeoutSeconds > 3600 {
		writeError(w, http.StatusBadRequest, "timeoutSeconds must be between 30 and 3600")
		return
	}
	if err := h.store.SetSetting(r.Context(), store.SettingScanOnPush, strconv.FormatBool(req.ScanOnPush)); err != nil {
		writeStoreError(w, err)
		return
	}
	if err := h.store.SetSetting(r.Context(), store.SettingScanTimeoutSeconds, strconv.Itoa(req.TimeoutSeconds)); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "scan_settings_update", "")
	h.handleGetScanSettings(w, r)
}
