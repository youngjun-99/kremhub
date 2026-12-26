package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/distribution/distribution/v3/console/store"
)

func (h *Handler) recordAudit(r *http.Request, actor, action, repository, outcome, detail string) {
	if actor == "" {
		if p := principalFrom(r); p != nil && p.User != nil {
			actor = p.User.Username
		}
	}
	if actor == "" {
		actor = "anonymous"
	}
	_ = h.store.CreateAuditLog(r.Context(), &store.AuditLog{
		Source: store.AuditSourceConsole, Actor: actor, Action: action, Detail: detail,
		IP: clientIP(r), TargetRepository: repository, Outcome: outcome,
	})
}

type logView struct {
	ID               string    `json:"id"`
	Source           string    `json:"source"`
	Actor            string    `json:"actor"`
	Action           string    `json:"action"`
	Detail           string    `json:"detail"`
	IP               string    `json:"ip"`
	TargetRepository string    `json:"targetRepository"`
	Outcome          string    `json:"outcome"`
	CreatedAt        time.Time `json:"createdAt"`
}

type logCursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

func encodeLogCursor(e *store.AuditLog) string {
	b, _ := json.Marshal(logCursor{CreatedAt: e.CreatedAt, ID: e.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeLogCursor(raw string) (*logCursor, error) {
	if raw == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	var cursor logCursor
	err = json.Unmarshal(b, &cursor)
	if err != nil || cursor.ID == "" || cursor.CreatedAt.IsZero() {
		return nil, fmt.Errorf("invalid cursor")
	}
	return &cursor, nil
}

func (h *Handler) handleListLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	cursor, err := decodeLogCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid cursor")
		return
	}
	parseTime := func(key string) (*time.Time, bool) {
		raw := r.URL.Query().Get(key)
		if raw == "" {
			return nil, true
		}
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, false
		}
		return &value, true
	}
	from, ok := parseTime("from")
	if !ok {
		writeError(w, http.StatusBadRequest, "from must be RFC3339")
		return
	}
	to, ok := parseTime("to")
	if !ok {
		writeError(w, http.StatusBadRequest, "to must be RFC3339")
		return
	}
	filter := store.AuditLogFilter{
		Actor: r.URL.Query().Get("actor"), Action: r.URL.Query().Get("action"),
		TargetRepository: r.URL.Query().Get("targetRepository"), Outcome: r.URL.Query().Get("outcome"),
		From: from, To: to, Limit: limit,
	}
	if cursor != nil {
		filter.CursorTime, filter.CursorID = &cursor.CreatedAt, cursor.ID
	}
	logs, err := h.store.ListAuditLogs(r.Context(), filter)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	views := make([]logView, 0, len(logs))
	for _, e := range logs {
		views = append(views, logView{
			ID: e.ID, Source: e.Source, Actor: e.Actor, Action: e.Action,
			Detail: e.Detail, IP: e.IP, TargetRepository: e.TargetRepository,
			Outcome: e.Outcome, CreatedAt: e.CreatedAt,
		})
	}
	nextCursor := ""
	if len(logs) == limit && len(logs) > 0 {
		nextCursor = encodeLogCursor(logs[len(logs)-1])
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": views, "nextCursor": nextCursor})
}
