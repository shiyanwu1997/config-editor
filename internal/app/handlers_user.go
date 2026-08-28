package app

import (
	"errors"
	"net/http"
)

func (a *App) handleUserPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	err := a.users.UpdatePassword(sess.Username, req.Old, req.New)
	if errors.Is(err, ErrBadCredentials) {
		http.Error(w, "old password incorrect", http.StatusUnauthorized)
		return
	}
	if errors.Is(err, ErrPasswordTooShort) {
		http.Error(w, "new password too short (min 8 chars)", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "failed to update password", http.StatusInternalServerError)
		return
	}
	// Revoke all other sessions of this user; keep the current one alive.
	a.sessions.DeleteAllForUser(sess.Username, sessionTokenFromCtx(r))
	a.writeAudit(r, AuditEntry{Action: "password_change", Path: "", Note: "self-service change"})
	a.metrics.Op("password_change")
	writeJSON(w, map[string]string{"status": "ok"})
}

func (a *App) handleUserPrefs(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if sess == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet:
		prefs, err := a.prefs.Get(sess.Username)
		if err != nil {
			if errors.Is(err, ErrStoreDisabled) {
				prefs = UserPrefs{Favorites: []string{}}
			} else {
				http.Error(w, "failed to read prefs", http.StatusInternalServerError)
				return
			}
		}
		writeJSON(w, prefs)
	case http.MethodPut:
		var prefs UserPrefs
		if !decodeJSON(w, r, &prefs) {
			return
		}
		if err := a.prefs.Put(sess.Username, prefs); err != nil && !errors.Is(err, ErrStoreDisabled) {
			http.Error(w, "failed to save prefs", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
