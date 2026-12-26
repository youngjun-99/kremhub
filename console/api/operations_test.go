package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/distribution/distribution/v3/console/store"
)

func TestMain(m *testing.M) {
	if os.Getenv("KREMHUB_TRIVY_TEST_HELPER") == "1" {
		username, password := os.Getenv("TRIVY_USERNAME"), os.Getenv("TRIVY_PASSWORD")
		if username == "" || password == "" {
			os.Exit(41)
		}
		format := ""
		for i, arg := range os.Args {
			if strings.Contains(arg, username) || strings.Contains(arg, password) {
				os.Exit(42)
			}
			if arg == "--insecure" {
				os.Exit(43)
			}
			if arg == "--format" && i+1 < len(os.Args) {
				format = os.Args[i+1]
			}
		}
		if format == "cyclonedx" {
			_, _ = fmt.Fprint(os.Stdout, `{"bomFormat":"CycloneDX"}`)
		} else {
			_, _ = fmt.Fprint(os.Stdout, `{"Results":[{"Vulnerabilities":[{"Severity":"HIGH"}]}]}`)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestTagRuleAPI(t *testing.T) {
	h, s := testSecretHandler(t)
	w, req := secretRequest(t, http.MethodPost, "/api/tag-immutability-rules", `{"repositoryGlob":"prod/*","tagGlob":"v*"}`)
	h.handleCreateTagRule(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", w.Code, w.Body.String())
	}
	rules, err := s.ListTagImmutabilityRules(context.Background())
	if err != nil || len(rules) != 1 {
		t.Fatalf("rules=%v %v", rules, err)
	}
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/tag-immutability-rules/"+rules[0].ID, nil)
	req.SetPathValue("id", rules[0].ID)
	h.handleDeleteTagRule(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("delete=%d %s", w.Code, w.Body.String())
	}
}

func TestWebhookSSRFDefaultDenyAndHMAC(t *testing.T) {
	e := &store.WebhookEndpoint{Name: "local", URL: "http://127.0.0.1/hook", Events: []string{"push"}, TimeoutSeconds: 2}
	if err := validateWebhookEndpoint(e); err == nil {
		t.Fatal("loopback target accepted by default")
	}
	var signature, event, legacySignature, legacyEvent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signature = r.Header.Get("X-Kremhub-Signature")
		event = r.Header.Get("X-Kremhub-Event")
		legacySignature = r.Header.Get("X-Dotgan-Signature")
		legacyEvent = r.Header.Get("X-Dotgan-Event")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	e.URL = server.URL
	e.AllowPrivate = true
	secret, err := generateSecret()
	if err != nil {
		t.Fatal(err)
	}
	e.SigningSecret = secret
	if err := validateWebhookEndpoint(e); err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"hello":"world"}`)
	code, err := postWebhook(context.Background(), e, "push", payload)
	if err != nil || code != http.StatusNoContent {
		t.Fatalf("post=%d %v", code, err)
	}
	mac := hmac.New(sha256.New, []byte(e.SigningSecret))
	mac.Write(payload)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if signature != want || event != "push" {
		t.Fatalf("headers signature=%q event=%q", signature, event)
	}
	if legacySignature != want || legacyEvent != "push" {
		t.Fatalf("legacy headers signature=%q event=%q", legacySignature, legacyEvent)
	}
}

func TestWebhookSigningSecretIsOneTime(t *testing.T) {
	h, _ := testSecretHandler(t)
	w, req := secretRequest(t, http.MethodPost, "/api/webhooks", `{"name":"receiver","url":"http://127.0.0.1/hook","events":["push"],"allowPrivate":true,"timeoutSeconds":2}`)
	h.handleCreateWebhook(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status=%d", w.Code)
	}
	var created struct {
		SigningSecret string `json:"signingSecret"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.SigningSecret == "" {
		t.Fatalf("invalid one-time secret response: %v", err)
	}
	w = httptest.NewRecorder()
	h.handleListWebhooks(w, httptest.NewRequest(http.MethodGet, "/api/webhooks", nil))
	if strings.Contains(w.Body.String(), created.SigningSecret) {
		t.Fatal("list exposed signing secret")
	}
}

type fakeScanRunner struct{ result ScanResult }

func (f fakeScanRunner) Scan(context.Context, string) (ScanResult, error) { return f.result, nil }
func TestFakeScanRunnerIntegration(t *testing.T) {
	s, err := store.Open(context.Background(), store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := newScanManager(s, fakeScanRunner{result: ScanResult{Critical: 1, High: 2, Report: []byte(`{"ok":true}`), SBOM: []byte(`{"bomFormat":"CycloneDX"}`)}})
	x := &store.ArtifactScan{Repository: "org/app", Reference: "v1"}
	if err := s.CreateArtifactScan(context.Background(), x); err != nil {
		t.Fatal(err)
	}
	if !m.enqueue(x.ID) {
		t.Fatal("enqueue failed")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, err := s.GetArtifactScan(context.Background(), x.ID)
		if err == nil && got.Status == "succeeded" {
			if got.CriticalCount != 1 || got.HighCount != 2 || got.SBOM == "" {
				t.Fatalf("scan result=%+v", got)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
}

func TestTrivyRunnerRequiresRegistryAndKeepsCredentialsOutOfArgumentsAndOutput(t *testing.T) {
	username, err := generateSecret()
	if err != nil {
		t.Fatal(err)
	}
	password, err := generateSecret()
	if err != nil {
		t.Fatal(err)
	}
	missing := trivyRunner{path: os.Args[0], username: username, password: password}
	_, err = missing.Scan(context.Background(), "org/app:v1")
	if err == nil || !strings.Contains(err.Error(), "KREMHUB_SCAN_REGISTRY") {
		t.Fatalf("missing-registry error=%v", err)
	}
	if strings.Contains(err.Error(), username) || strings.Contains(err.Error(), password) {
		t.Fatal("missing-registry error exposed credentials")
	}

	t.Setenv("KREMHUB_TRIVY_TEST_HELPER", "1")
	runner := trivyRunner{path: os.Args[0], registry: "registry.internal:5000", username: username, password: password}
	result, err := runner.Scan(context.Background(), "org/app:v1")
	if err != nil {
		t.Fatalf("helper scan: %v", err)
	}
	if result.High != 1 || len(result.SBOM) == 0 {
		t.Fatalf("unexpected scan result: high=%d sbom=%d", result.High, len(result.SBOM))
	}
	combined := string(result.Report) + string(result.SBOM)
	if strings.Contains(combined, username) || strings.Contains(combined, password) {
		t.Fatal("scan output exposed credentials")
	}
}

func TestScanSettingsExposeInsecureMode(t *testing.T) {
	h, _ := testSecretHandler(t)
	h.scans = &scanManager{runner: trivyRunner{path: "/usr/bin/trivy", registry: "registry.internal:5000", insecure: true}}
	w := httptest.NewRecorder()
	h.handleGetScanSettings(w, httptest.NewRequest(http.MethodGet, "/api/scan-settings", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Configured bool `json:"trivyConfigured"`
		Insecure   bool `json:"trivyInsecure"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Configured || !got.Insecure {
		t.Fatalf("scan settings=%+v", got)
	}
}

func TestRecentUploadSafetyWindow(t *testing.T) {
	root := t.TempDir()
	upload := filepath.Join(root, "docker", "registry", "v2", "repositories", "r", "_uploads", "id", "data")
	if err := os.MkdirAll(filepath.Dir(upload), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upload, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	unsafe, err := recentUploads(root, time.Hour)
	if err != nil || !unsafe {
		t.Fatalf("recentUploads=%t,%v", unsafe, err)
	}
	// A finished upload leaves only the changed _uploads directory behind.
	if err := os.RemoveAll(filepath.Dir(upload)); err != nil {
		t.Fatal(err)
	}
	if unsafe, err = recentUploads(root, time.Hour); err != nil || !unsafe {
		t.Fatalf("after a push: recentUploads=%t,%v", unsafe, err)
	}
	quiet := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Dir(filepath.Dir(upload)), quiet, quiet); err != nil {
		t.Fatal(err)
	}
	if unsafe, err = recentUploads(root, time.Hour); err != nil || unsafe {
		t.Fatalf("two hours later: recentUploads=%t,%v", unsafe, err)
	}
}

func TestDestructiveGCRequiresExplicitConfirmation(t *testing.T) {
	h, _ := testSecretHandler(t)
	w, req := secretRequest(t, http.MethodPost, "/api/maintenance/gc", `{"dryRun":false}`)
	h.handleCreateGCRun(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestLogicalUsageDeduplicatesSharedBlobs(t *testing.T) {
	u := newLogicalUsage()
	u.add("one", &manifestInfo{Digest: "m1", Blobs: map[string]int64{"shared": 100, "config-1": 10}})
	u.add("one", &manifestInfo{Digest: "m2", Blobs: map[string]int64{"shared": 100, "config-2": 20}})
	u.add("two", &manifestInfo{Digest: "m3", Blobs: map[string]int64{"shared": 100, "config-3": 30}})
	if u.total != 160 {
		t.Fatalf("global logical bytes=%d", u.total)
	}
	if u.repositories["one"] != 130 || u.repositories["two"] != 130 {
		t.Fatalf("repository logical bytes=%v", u.repositories)
	}
}
