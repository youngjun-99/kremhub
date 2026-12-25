package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registryevents"
	"github.com/sirupsen/logrus"
)

const retentionConfirm = "DELETE_RETENTION_CANDIDATES"

type retentionRegistry interface {
	catalog() ([]string, error)
	tags(string) ([]string, error)
	resolveDigest(string, string) (string, error)
	untag(context.Context, string, string) error
	deleteDigest(string, string) error
	children(repo, digest string) ([]string, error)
}

type retentionDecision struct {
	Repository       string     `json:"repository"`
	Action           string     `json:"action"`
	Tag              string     `json:"tag,omitempty"`
	Digest           string     `json:"digest"`
	PushedAt         *time.Time `json:"pushedAt,omitempty"`
	UnreferencedAt   *time.Time `json:"unreferencedAt,omitempty"`
	Reason           string     `json:"reason"`
	Protected        bool       `json:"protected"`
	ProtectionReason string     `json:"protectionReason,omitempty"`
}

type retentionResult struct {
	RuleID    string              `json:"ruleId"`
	DryRun    bool                `json:"dryRun"`
	Deleted   int                 `json:"deleted"`
	Decisions []retentionDecision `json:"decisions"`
}

type retentionEngine struct {
	store    *store.Store
	registry retentionRegistry
	mu       sync.Mutex
}

func newRetentionEngine(s *store.Store, registry retentionRegistry) *retentionEngine {
	engine := &retentionEngine{store: s, registry: registry}
	registryevents.Register(engine.handleRegistryEvent)
	return engine
}

func (e *retentionEngine) handleRegistryEvent(event registryevents.Event) {
	if event.Repository == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	now := event.OccurredAt.UTC()
	if event.OccurredAt.IsZero() {
		now = time.Now().UTC()
	}
	switch event.Type {
	case "push":
		if event.Digest != "" {
			_ = e.store.RecordManifestPush(ctx, event.Repository, event.Reference, event.Digest, now)
		}
	case "delete":
		if event.Reference != "" {
			_ = e.store.RecordTagDelete(ctx, event.Repository, event.Reference, now)
		} else if event.Digest != "" {
			_ = e.store.RecordManifestDelete(ctx, event.Repository, event.Digest, now)
		}
	}
}

// reachableManifests returns every manifest that has to stay: the tagged ones,
// the untagged ones that are not expired yet, and whatever their image indexes
// point at. Platform images are pushed by digest, so on their own they look
// untagged although a tag needs them.
func (e *retentionEngine) reachableManifests(ctx context.Context, repository string, references map[string]int, expired []*store.RegistryManifestState) (map[string]bool, error) {
	if len(expired) == 0 {
		return nil, nil
	}
	isExpired := make(map[string]bool, len(expired))
	for _, manifest := range expired {
		isExpired[manifest.Digest] = true
	}
	var queue []string
	for digest, count := range references {
		if count > 0 {
			queue = append(queue, digest)
		}
	}
	untagged, err := e.store.ListUnreferencedManifestStates(ctx, repository, time.Now().Add(24*time.Hour))
	if err != nil {
		return nil, err
	}
	for _, manifest := range untagged {
		if !isExpired[manifest.Digest] {
			queue = append(queue, manifest.Digest)
		}
	}
	reachable := map[string]bool{}
	for len(queue) > 0 {
		digest := queue[0]
		queue = queue[1:]
		if reachable[digest] {
			continue
		}
		reachable[digest] = true
		children, err := e.registry.children(repository, digest)
		if err != nil {
			return nil, fmt.Errorf("read %s@%s: %w", repository, digest, err)
		}
		queue = append(queue, children...)
	}
	return reachable, nil
}

func (e *retentionEngine) runEnabled(ctx context.Context) {
	rules, err := e.store.ListTagRetentionRules(ctx, true)
	if err != nil {
		logrus.Warnf("kremhub: list tag retention rules: %v", err)
		return
	}
	for _, rule := range rules {
		if _, err := e.runRule(ctx, rule, false, "system:retention"); err != nil {
			logrus.Warnf("kremhub: tag retention for %s: %v", rule.Repository, err)
		}
	}
}

func (e *retentionEngine) runRule(ctx context.Context, rule *store.TagRetentionRule, dryRun bool, actor string) (retentionResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	result := retentionResult{RuleID: rule.ID, DryRun: dryRun, Decisions: []retentionDecision{}}

	tags, err := e.registry.tags(rule.Repository)
	if err != nil {
		return result, err
	}
	now := time.Now().UTC()
	liveTags := make(map[string]string, len(tags))
	liveDigestReferences := map[string]int{}
	for _, tag := range tags {
		digest, err := e.registry.resolveDigest(rule.Repository, tag)
		if err != nil {
			return result, fmt.Errorf("resolve %s:%s: %w", rule.Repository, tag, err)
		}
		liveTags[tag] = digest
		liveDigestReferences[digest]++
		if err := e.store.ObserveTag(ctx, rule.Repository, tag, digest, now); err != nil {
			return result, err
		}
	}
	states, err := e.store.ListRegistryTagStates(ctx, rule.Repository)
	if err != nil {
		return result, err
	}
	for _, state := range states {
		if _, live := liveTags[state.Tag]; !live {
			if err := e.store.RecordTagDelete(ctx, rule.Repository, state.Tag, now); err != nil {
				return result, err
			}
		}
	}
	states, err = e.store.ListRegistryTagStates(ctx, rule.Repository)
	if err != nil {
		return result, err
	}

	if rule.KeepCount > 0 {
		sort.Slice(states, func(i, j int) bool {
			if states[i].PushedAt == nil || states[j].PushedAt == nil {
				if states[i].PushedAt == nil && states[j].PushedAt == nil {
					return states[i].Tag < states[j].Tag
				}
				return states[i].PushedAt != nil
			}
			if states[i].PushedAt.Equal(*states[j].PushedAt) {
				return states[i].Tag < states[j].Tag
			}
			return states[i].PushedAt.After(*states[j].PushedAt)
		})
		preserve, err := regexp.Compile(rule.PreserveRegex)
		if err != nil {
			return result, err
		}
		knownRank := 0
		for _, state := range states {
			decision := retentionDecision{
				Repository: rule.Repository, Action: "untag", Tag: state.Tag, Digest: state.Digest,
				PushedAt: state.PushedAt, Reason: fmt.Sprintf("outside most recent %d pushed tags", rule.KeepCount),
			}
			if state.PushedAt == nil {
				decision.Protected = true
				decision.ProtectionReason = "push time unknown"
				result.Decisions = append(result.Decisions, decision)
				continue
			}
			knownRank++
			if knownRank <= rule.KeepCount {
				decision.Protected = true
				decision.ProtectionReason = "within most recent pushed tags"
				result.Decisions = append(result.Decisions, decision)
				continue
			}
			if rule.PreserveRegex != "" && preserve.MatchString(state.Tag) {
				decision.Protected = true
				decision.ProtectionReason = "matches preserve regex"
				result.Decisions = append(result.Decisions, decision)
				continue
			}
			immutable, err := e.store.IsTagImmutable(ctx, rule.Repository, state.Tag)
			if err != nil {
				return result, fmt.Errorf("check immutable tag %s:%s: %w", rule.Repository, state.Tag, err)
			}
			if immutable {
				decision.Protected = true
				decision.ProtectionReason = "tag immutability rule"
				result.Decisions = append(result.Decisions, decision)
				continue
			}
			result.Decisions = append(result.Decisions, decision)
			if dryRun {
				continue
			}
			if err := e.registry.untag(ctx, rule.Repository, state.Tag); err != nil {
				e.audit(actor, "retention_untag", rule.Repository, "failure", fmt.Sprintf("rule=%s tag=%s reason=%s", rule.ID, state.Tag, decision.Reason))
				return result, err
			}
			if err := e.store.RecordTagDelete(ctx, rule.Repository, state.Tag, now); err != nil {
				return result, err
			}
			liveDigestReferences[state.Digest]--
			result.Deleted++
			e.audit(actor, "retention_untag", rule.Repository, "success", fmt.Sprintf("rule=%s tag=%s reason=%s", rule.ID, state.Tag, decision.Reason))
			registryevents.Emit(registryevents.Event{Type: "retention", Repository: rule.Repository, Reference: state.Tag, Digest: state.Digest, Detail: decision.Reason})
		}
	}

	if rule.UntaggedDays > 0 {
		cutoff := now.AddDate(0, 0, -rule.UntaggedDays)
		manifests, err := e.store.ListUnreferencedManifestStates(ctx, rule.Repository, cutoff)
		if err != nil {
			return result, err
		}
		inUse, err := e.reachableManifests(ctx, rule.Repository, liveDigestReferences, manifests)
		if err != nil {
			return result, err
		}
		for _, manifest := range manifests {
			if inUse[manifest.Digest] {
				continue
			}
			decision := retentionDecision{
				Repository: rule.Repository, Action: "delete_manifest", Digest: manifest.Digest,
				UnreferencedAt: manifest.UnreferencedAt,
				Reason:         fmt.Sprintf("untagged for at least %d days", rule.UntaggedDays),
			}
			result.Decisions = append(result.Decisions, decision)
			if dryRun {
				continue
			}
			if err := e.registry.deleteDigest(rule.Repository, manifest.Digest); err != nil {
				e.audit(actor, "retention_manifest_delete", rule.Repository, "failure", fmt.Sprintf("rule=%s digest=%s reason=%s", rule.ID, manifest.Digest, decision.Reason))
				return result, err
			}
			if err := e.store.RecordManifestDelete(ctx, rule.Repository, manifest.Digest, now); err != nil {
				return result, err
			}
			result.Deleted++
			e.audit(actor, "retention_manifest_delete", rule.Repository, "success", fmt.Sprintf("rule=%s digest=%s reason=%s", rule.ID, manifest.Digest, decision.Reason))
			registryevents.Emit(registryevents.Event{Type: "retention", Repository: rule.Repository, Digest: manifest.Digest, Detail: decision.Reason})
		}
	}
	if !dryRun {
		if err := e.store.MarkTagRetentionRuleRun(ctx, rule.ID, now); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (e *retentionEngine) audit(actor, action, repository, outcome, detail string) {
	_ = e.store.CreateAuditLog(context.Background(), &store.AuditLog{
		Source: store.AuditSourceConsole, Actor: actor, Action: action, Detail: detail,
		TargetRepository: repository, Outcome: outcome,
	})
}

func (h *Handler) handleListTagRetentionRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.store.ListTagRetentionRules(r.Context(), false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if rules == nil {
		rules = []*store.TagRetentionRule{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (h *Handler) handleCreateTagRetentionRule(w http.ResponseWriter, r *http.Request) {
	var rule store.TagRetentionRule
	if !readJSON(w, r, &rule) {
		return
	}
	rule.ID = ""
	if err := h.store.CreateTagRetentionRule(r.Context(), &rule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.auditMutation(r, "tag_retention_create", rule.Repository)
	writeJSON(w, http.StatusCreated, map[string]any{"rule": rule})
}

func (h *Handler) handleUpdateTagRetentionRule(w http.ResponseWriter, r *http.Request) {
	var rule store.TagRetentionRule
	if !readJSON(w, r, &rule) {
		return
	}
	rule.ID = r.PathValue("id")
	if err := h.store.UpdateTagRetentionRule(r.Context(), &rule); err != nil {
		if errors.Is(err, store.ErrRetentionPreviewRequired) {
			writeError(w, http.StatusConflict, err.Error())
		} else {
			writeStoreError(w, err)
		}
		return
	}
	h.auditMutation(r, "tag_retention_update", fmt.Sprintf("repository=%s enabled=%t", rule.Repository, rule.Enabled))
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (h *Handler) handleDeleteTagRetentionRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.store.DeleteTagRetentionRule(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "tag_retention_delete", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) handlePreviewTagRetentionRule(w http.ResponseWriter, r *http.Request) {
	rule, err := h.store.GetTagRetentionRule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	actor := principalFrom(r).User.Username
	result, err := h.retention.runRule(r.Context(), rule, true, actor)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := h.store.MarkTagRetentionRulePreviewed(r.Context(), rule.ID, time.Now().UTC()); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "tag_retention_preview", fmt.Sprintf("repository=%s candidates=%d", rule.Repository, len(result.Decisions)))
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleRunTagRetentionRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Confirm != retentionConfirm {
		writeError(w, http.StatusBadRequest, "destructive retention requires confirm value "+retentionConfirm)
		return
	}
	rule, err := h.store.GetTagRetentionRule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if rule.PreviewedAt == nil {
		writeError(w, http.StatusConflict, store.ErrRetentionPreviewRequired.Error())
		return
	}
	actor := principalFrom(r).User.Username
	result, err := h.retention.runRule(r.Context(), rule, false, actor)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}
