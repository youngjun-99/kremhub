package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/registryevents"
)

var webhookEvents = map[string]bool{"push": true, "delete": true, "retention": true, "gc": true, "scan": true}

type webhookManager struct {
	store *store.Store
	queue chan string
}

func newWebhookManager(s *store.Store) *webhookManager {
	m := &webhookManager{store: s, queue: make(chan string, 256)}
	go m.worker()
	registryevents.Register(m.emit)
	return m
}

func (m *webhookManager) emit(event registryevents.Event) {
	payload, err := json.Marshal(map[string]any{"event": event, "timestamp": time.Now().UTC()})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	endpoints, err := m.store.ListWebhookEndpoints(ctx)
	if err != nil {
		return
	}
	for _, endpoint := range endpoints {
		if !endpoint.Enabled || !contains(endpoint.Events, event.Type) {
			continue
		}
		d := &store.WebhookDelivery{EndpointID: endpoint.ID, EventType: event.Type, Payload: string(payload)}
		if m.store.CreateWebhookDelivery(ctx, d) != nil {
			continue
		}
		select {
		case m.queue <- d.ID:
		default:
		}
	}
}
func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
func (m *webhookManager) worker() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case id := <-m.queue:
			m.deliver(id)
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			due, _ := m.store.ListDueWebhookDeliveries(ctx, 100)
			cancel()
			for _, d := range due {
				select {
				case m.queue <- d.ID:
				default:
				}
			}
		}
	}
}
func (m *webhookManager) deliver(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d, err := m.store.GetWebhookDelivery(ctx, id)
	if err != nil || d.Status == "delivered" || d.Status == "failed" {
		return
	}
	e, err := m.store.GetWebhookEndpoint(ctx, d.EndpointID)
	if err != nil || !e.Enabled {
		d.Status = "failed"
		d.Error = "endpoint unavailable"
		_ = m.store.UpdateWebhookDelivery(ctx, d)
		return
	}
	d.Attempts++
	code, err := postWebhook(ctx, e, d.EventType, []byte(d.Payload))
	if code != 0 {
		d.ResponseCode = &code
	}
	if err == nil && code >= 200 && code < 300 {
		now := time.Now().UTC()
		d.Status = "delivered"
		d.DeliveredAt = &now
		d.NextAttemptAt = nil
		d.Error = ""
	} else if d.Attempts >= 4 {
		d.Status = "failed"
		d.Error = safeWebhookError(err, code)
	} else {
		backoffs := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}
		next := time.Now().UTC().Add(backoffs[d.Attempts-1])
		d.Status = "retrying"
		d.NextAttemptAt = &next
		d.Error = safeWebhookError(err, code)
	}
	_ = m.store.UpdateWebhookDelivery(ctx, d)
}
func safeWebhookError(err error, code int) string {
	if err != nil {
		return "delivery failed: " + err.Error()
	}
	return fmt.Sprintf("unexpected HTTP status %d", code)
}

func postWebhook(parent context.Context, e *store.WebhookEndpoint, eventType string, payload []byte) (int, error) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(e.TimeoutSeconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.URL, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	mac := hmac.New(sha256.New, []byte(e.SigningSecret))
	_, _ = mac.Write(payload)
	req.Header.Set("Content-Type", "application/json")
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	// Receivers written before the project was renamed read X-Dotgan-*.
	for _, prefix := range []string{"X-Kremistry-", "X-Dotgan-"} {
		req.Header.Set(prefix+"Event", eventType)
		req.Header.Set(prefix+"Signature", signature)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: safeDialer(e.AllowPrivate)}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirects are disabled") }}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func safeDialer(allowPrivate bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, resolved := range ips {
			if !allowPrivate && blockedWebhookIP(resolved.IP) {
				return nil, fmt.Errorf("target address is not public")
			}
		}
		if len(ips) == 0 {
			return nil, errors.New("target did not resolve")
		}
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}
}
func blockedWebhookIP(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	_, cgn, _ := net.ParseCIDR("100.64.0.0/10")
	return cgn.Contains(ip)
}
func validateWebhookEndpoint(e *store.WebhookEndpoint) error {
	u, err := url.Parse(e.URL)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("url must be an absolute http or https URL")
	}
	if u.User != nil {
		return errors.New("url credentials are forbidden")
	}
	if e.Name == "" {
		return errors.New("name is required")
	}
	if len(e.Events) == 0 {
		return errors.New("at least one event is required")
	}
	seen := map[string]bool{}
	for _, event := range e.Events {
		if !webhookEvents[event] {
			return fmt.Errorf("unsupported event %q", event)
		}
		if seen[event] {
			return fmt.Errorf("duplicate event %q", event)
		}
		seen[event] = true
	}
	if e.TimeoutSeconds < 1 || e.TimeoutSeconds > 30 {
		return errors.New("timeoutSeconds must be between 1 and 30")
	}
	if !e.AllowPrivate {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
		if err != nil {
			return fmt.Errorf("resolve webhook target: %w", err)
		}
		for _, ip := range ips {
			if blockedWebhookIP(ip.IP) {
				return errors.New("private, loopback, link-local, and non-public targets are denied")
			}
		}
	}
	return nil
}

func (h *Handler) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	endpoints, err := h.store.ListWebhookEndpoints(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if endpoints == nil {
		endpoints = []*store.WebhookEndpoint{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoints": endpoints})
}
func (h *Handler) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	var e store.WebhookEndpoint
	if !readJSON(w, r, &e) {
		return
	}
	e.ID = ""
	e.Enabled = true
	if e.TimeoutSeconds == 0 {
		e.TimeoutSeconds = 10
	}
	if err := validateWebhookEndpoint(&e); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	secret, err := generateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	e.SigningSecret = secret
	if err := h.store.CreateWebhookEndpoint(r.Context(), &e); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "webhook_create", e.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"endpoint": e, "signingSecret": secret})
}
func (h *Handler) handleUpdateWebhook(w http.ResponseWriter, r *http.Request) {
	old, err := h.store.GetWebhookEndpoint(r.Context(), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var e store.WebhookEndpoint
	if !readJSON(w, r, &e) {
		return
	}
	e.ID = old.ID
	e.SigningSecret = old.SigningSecret
	if err := validateWebhookEndpoint(&e); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.store.UpdateWebhookEndpoint(r.Context(), &e); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "webhook_update", e.ID)
	writeJSON(w, http.StatusOK, map[string]any{"endpoint": e})
}
func (h *Handler) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.store.DeleteWebhookEndpoint(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "webhook_delete", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
func (h *Handler) handleRotateWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	secret, err := generateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.store.RotateWebhookSecret(r.Context(), id, secret); err != nil {
		writeStoreError(w, err)
		return
	}
	h.auditMutation(r, "webhook_rotate", id)
	writeJSON(w, http.StatusOK, map[string]string{"signingSecret": secret})
}
func (h *Handler) handleListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, next, err := h.store.ListWebhookDeliveries(r.Context(), r.PathValue("id"), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if items == nil {
		items = []*store.WebhookDelivery{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": items, "nextCursor": next})
}
