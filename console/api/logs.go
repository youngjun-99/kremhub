package api

import (
	"net/http"
	"strconv"
	"time"
)

type logView struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail"`
	IP        string    `json:"ip"`
	CreatedAt time.Time `json:"createdAt"`
}

func (h *Handler) handleListLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, err := h.store.ListAuditLogs(r.Context(), limit)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	views := make([]logView, 0, len(logs))
	for _, e := range logs {
		views = append(views, logView{
			ID: e.ID, Source: e.Source, Actor: e.Actor, Action: e.Action,
			Detail: e.Detail, IP: e.IP, CreatedAt: e.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": views})
}
