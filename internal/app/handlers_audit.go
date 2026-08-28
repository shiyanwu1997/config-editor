package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const auditQueryLimit = 500

func (a *App) handleAuditQuery(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	user := strings.TrimSpace(q.Get("user"))
	action := strings.TrimSpace(q.Get("action"))
	pathFilter := strings.TrimSpace(q.Get("path"))
	limit := auditQueryLimit
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 && l < auditQueryLimit {
		limit = l
	}
	var since time.Time
	if s := q.Get("since"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			since = t
		}
	}

	filter := func(e AuditEntry) bool {
		if user != "" && e.User != user {
			return false
		}
		if action != "" && e.Action != action {
			return false
		}
		if pathFilter != "" && !strings.Contains(e.Path, pathFilter) {
			return false
		}
		if !since.IsZero() {
			if t, err := time.Parse(time.RFC3339, e.Time); err == nil && t.Before(since) {
				return false
			}
		}
		return true
	}

	entries, err := a.audit.ReadEntries(filter, limit)
	if err != nil {
		http.Error(w, "read audit log failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"entries": entries,
		"count":   len(entries),
	})
}
