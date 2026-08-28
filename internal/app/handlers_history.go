package app

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) handleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	relPath := strings.TrimSpace(r.URL.Query().Get("path"))
	sess := sessionFromCtx(r)
	if relPath == "" || sess == nil || !CheckGroupAccess(sess, relPath) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if _, err := a.resolver.Resolve(relPath); err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
		version, err := a.history.Get(relPath, id)
		if errors.Is(err, ErrVersionNotFound) {
			http.Error(w, "version not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "failed to read version", http.StatusInternalServerError)
			return
		}
		writeJSON(w, version)
		return
	}
	versions, err := a.history.List(relPath)
	if err != nil {
		http.Error(w, "failed to read history", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"path": relPath, "versions": versions})
}

func (a *App) handleHistoryRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path      string `json:"path"`
		VersionID string `json:"version_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Path = strings.TrimSpace(req.Path)
	req.VersionID = strings.TrimSpace(req.VersionID)
	sess := sessionFromCtx(r)
	if req.Path == "" || req.VersionID == "" || sess == nil || !CheckGroupAccess(sess, req.Path) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	full, err := a.resolver.Resolve(req.Path)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	version, err := a.history.Get(req.Path, req.VersionID)
	if errors.Is(err, ErrVersionNotFound) {
		http.Error(w, "version not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to read version", http.StatusInternalServerError)
		return
	}
	content := []byte(version.Content)
	if err := ValidateContent(filepath.Base(full), content); err != nil {
		http.Error(w, "snapshot validation failed: "+err.Error(), http.StatusBadRequest)
		return
	}
	mode := os.FileMode(0644)
	if info, err := os.Stat(full); err == nil {
		mode = info.Mode()
	}
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		http.Error(w, "mkdir failed", http.StatusInternalServerError)
		return
	}
	if err := AtomicWrite(full, content, mode); err != nil {
		http.Error(w, "restore failed", http.StatusInternalServerError)
		return
	}
	if _, err := a.history.Capture(req.Path, content, sess.Username, "restore", "回滚至版本 "+req.VersionID); err != nil {
		a.logf("history capture after restore %s: %v", req.Path, err)
	}
	a.git.Commit(req.Path, sess.Username, "restore")
	a.metrics.Op("restore")
	a.writeAudit(r, AuditEntry{Action: "restore", Path: req.Path, Note: "回滚至版本 " + req.VersionID})
	writeJSON(w, map[string]interface{}{
		"status": "ok", "content": version.Content, "etag": etagFor(content), "mtime": time.Now().Unix(),
	})
}
