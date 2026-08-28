package app

import (
	"net/http"
	"strings"
)

// handleDraft: GET ?path= (fetch draft), PUT {path,content} (autosave),
// DELETE ?path= (discard). Drafts bypass history/git/audit — they are
// transient scratch state; only metrics record the traffic.
func (a *App) handleDraft(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if sess == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	relPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if r.Method == http.MethodGet || r.Method == http.MethodDelete {
		if relPath == "" || !CheckGroupAccess(sess, relPath) {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
		if _, err := a.resolver.Resolve(relPath); err != nil {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
	}
	switch r.Method {
	case http.MethodGet:
		draft, ok := a.drafts.Get(relPath)
		if !ok {
			writeJSON(w, map[string]interface{}{"exists": false})
			return
		}
		a.metrics.Op("draft_read")
		writeJSON(w, map[string]interface{}{
			"exists":     true,
			"content":    draft.Content,
			"user":       draft.User,
			"updated_at": draft.UpdatedAt,
		})
	case http.MethodDelete:
		a.drafts.Clear(relPath)
		a.metrics.Op("draft_delete")
		writeJSON(w, map[string]string{"status": "ok"})
	case http.MethodPut:
		var req struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		req.Path = strings.TrimSpace(req.Path)
		if req.Path == "" || !CheckGroupAccess(sess, req.Path) {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
		if _, err := a.resolver.Resolve(req.Path); err != nil {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
		if err := a.drafts.Save(req.Path, sess.Username, req.Content); err != nil {
			http.Error(w, "failed to save draft", http.StatusInternalServerError)
			return
		}
		a.metrics.Op("draft_save")
		writeJSON(w, map[string]string{"status": "ok"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
