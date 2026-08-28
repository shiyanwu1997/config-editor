package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxPreviewBytes = 64 * 1024

func (a *App) handleFile(w http.ResponseWriter, r *http.Request) {
	relPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if relPath == "" {
		http.Error(w, "path parameter required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil || !CheckGroupAccess(sess, relPath) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	full, err := a.resolver.Resolve(relPath)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	switch r.Method {
	case http.MethodGet:
		a.fileGet(w, r, relPath, full)
	case http.MethodPost:
		a.filePost(w, r, relPath, full, sess)
	case http.MethodDelete:
		a.fileDelete(w, r, relPath, full, sess)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) fileGet(w http.ResponseWriter, r *http.Request, relPath, full string) {
	if r.URL.Query().Get("meta") == "1" {
		a.fileMeta(w, full, relPath)
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		a.logf("stat %s: %v", relPath, err)
		http.Error(w, "failed to read file", http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		http.Error(w, "not a file", http.StatusBadRequest)
		return
	}
	content, err := os.ReadFile(full)
	if err != nil {
		a.logf("read %s: %v", relPath, err)
		http.Error(w, "failed to read file", http.StatusInternalServerError)
		return
	}
	etag := etagFor(content)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", etag)
	a.writeAudit(r, AuditEntry{Action: "read", Path: relPath})
	json.NewEncoder(w).Encode(map[string]interface{}{
		"path":    relPath,
		"content": string(content),
		"etag":    etag,
		"size":    info.Size(),
		"mtime":   info.ModTime().Unix(),
	})
}

func (a *App) fileMeta(w http.ResponseWriter, full, relPath string) {
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"path":  relPath,
		"size":  info.Size(),
		"mode":  info.Mode().String(),
		"mtime": info.ModTime().Unix(),
	})
}

func (a *App) filePost(w http.ResponseWriter, r *http.Request, relPath, full string, sess *Session) {
	var req struct {
		Content string `json:"content"`
		Note    string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		a.metrics.bodyLimitHits.Add(1)
		return
	}

	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		http.Error(w, "not a file", http.StatusBadRequest)
		return
	}

	if ifMatch := r.Header.Get("If-Match"); ifMatch != "" {
		existing, err := os.ReadFile(full)
		if err != nil {
			http.Error(w, "read failed", http.StatusInternalServerError)
			return
		}
		current := etagFor(existing)
		if strings.Trim(ifMatch, `"`) != current {
			w.Header().Set("ETag", current)
			http.Error(w, "precondition failed: file modified by someone else", http.StatusPreconditionFailed)
			return
		}
	}

	data := []byte(req.Content)
	if err := ValidateContent(filepath.Base(full), data); err != nil {
		http.Error(w, "syntax error: "+err.Error(), http.StatusBadRequest)
		return
	}

	oldContent, _ := os.ReadFile(full)
	changed := diffLineCount(oldContent, data)

	if err := AtomicWrite(full, data, info.Mode()); err != nil {
		a.logf("write %s: %v", relPath, err)
		http.Error(w, "failed to write file", http.StatusInternalServerError)
		return
	}
	if _, err := a.history.Capture(relPath, data, sess.Username, "save", req.Note); err != nil {
		a.logf("history capture after save %s: %v", relPath, err)
	}
	// Saved content supersedes any pending draft for this file.
	a.drafts.Clear(relPath)
	a.git.Commit(relPath, sess.Username, "save")
	a.metrics.Op("save")

	newEtag := etagFor(data)
	a.logf("file saved: %s (by %s, %d lines changed, etag=%s)", relPath, sess.Username, changed, newEtag)
	a.writeAudit(r, AuditEntry{
		Action:       "save",
		Path:         relPath,
		LinesChanged: changed,
		Note:         strings.TrimSpace(req.Note),
	})

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", newEtag)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"etag":   newEtag,
	})
}

func (a *App) fileDelete(w http.ResponseWriter, r *http.Request, relPath, full string, sess *Session) {
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		http.Error(w, "is a directory", http.StatusBadRequest)
		return
	}
	content, readErr := os.ReadFile(full)
	if readErr != nil {
		http.Error(w, "failed to read file before delete", http.StatusInternalServerError)
		return
	}
	if _, err := a.history.Capture(relPath, content, sess.Username, "delete"); err != nil {
		a.logf("history capture before delete %s: %v", relPath, err)
	}
	if err := os.Remove(full); err != nil {
		a.logf("delete %s: %v", relPath, err)
		http.Error(w, "failed to delete file", http.StatusInternalServerError)
		return
	}
	a.git.Commit(relPath, sess.Username, "delete")
	a.metrics.Op("delete")
	a.logf("file deleted: %s (by %s)", relPath, sess.Username)
	a.writeAudit(r, AuditEntry{Action: "delete", Path: relPath})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (a *App) handleFileNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Path = strings.TrimSpace(req.Path)
	if req.Path == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil || !CheckGroupAccess(sess, req.Path) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	full, err := a.resolver.Resolve(req.Path)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if _, err := os.Stat(full); err == nil {
		http.Error(w, "file already exists", http.StatusConflict)
		return
	} else if !os.IsNotExist(err) {
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}
	data := []byte(req.Content)
	if err := ValidateContent(filepath.Base(full), data); err != nil {
		http.Error(w, "syntax error: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		http.Error(w, "mkdir failed", http.StatusInternalServerError)
		return
	}
	if err := AtomicWrite(full, data, 0644); err != nil {
		http.Error(w, "write failed", http.StatusInternalServerError)
		return
	}
	if _, err := a.history.Capture(req.Path, data, sess.Username, "create"); err != nil {
		a.logf("history capture after create %s: %v", req.Path, err)
	}
	a.git.Commit(req.Path, sess.Username, "new")
	a.metrics.Op("new")
	a.writeAudit(r, AuditEntry{Action: "new", Path: req.Path})
	writeJSON(w, map[string]string{"status": "ok"})
}

func (a *App) handleFileRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.From = strings.TrimSpace(req.From)
	req.To = strings.TrimSpace(req.To)
	if req.From == "" || req.To == "" {
		http.Error(w, "from and to required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil || !CheckGroupAccess(sess, req.From) || !CheckGroupAccess(sess, req.To) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	srcFull, err := a.resolver.Resolve(req.From)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	dstFull, err := a.resolver.Resolve(req.To)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if _, err := os.Stat(dstFull); err == nil {
		http.Error(w, "destination exists", http.StatusConflict)
		return
	} else if !os.IsNotExist(err) {
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}
	if err := os.MkdirAll(filepath.Dir(dstFull), 0755); err != nil {
		http.Error(w, "mkdir failed", http.StatusInternalServerError)
		return
	}
	if err := os.Rename(srcFull, dstFull); err != nil {
		http.Error(w, "rename failed", http.StatusInternalServerError)
		return
	}
	if content, err := os.ReadFile(dstFull); err == nil {
		if _, err := a.history.Capture(req.To, content, sess.Username, "rename"); err != nil {
			a.logf("history capture after rename %s: %v", req.To, err)
		}
	}
	a.git.Commit(req.From, sess.Username, "rename-from")
	a.git.Commit(req.To, sess.Username, "rename-to")
	a.metrics.Op("rename")
	a.writeAudit(r, AuditEntry{Action: "rename", Source: req.From, Dest: req.To})
	writeJSON(w, map[string]string{"status": "ok"})
}

func (a *App) handleDirNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Path = strings.TrimSpace(req.Path)
	if req.Path == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil || !CheckGroupAccess(sess, req.Path) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	full, err := a.resolver.Resolve(req.Path)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if err := os.MkdirAll(full, 0755); err != nil {
		http.Error(w, "mkdir failed", http.StatusInternalServerError)
		return
	}
	a.writeAudit(r, AuditEntry{Action: "mkdir", Path: req.Path})
	writeJSON(w, map[string]string{"status": "ok"})
}

func (a *App) handleCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Source string `json:"source"`
		Dest   string `json:"dest"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Source == "" || req.Dest == "" {
		http.Error(w, "source and dest required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil || !CheckGroupAccess(sess, req.Source) || !CheckGroupAccess(sess, req.Dest) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	srcFull, err := a.resolver.Resolve(req.Source)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	dstFull, err := a.resolver.Resolve(req.Dest)
	if err != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	srcInfo, err := os.Stat(srcFull)
	if err != nil || srcInfo.IsDir() {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}
	if _, err := os.Stat(dstFull); err == nil {
		http.Error(w, "destination exists", http.StatusConflict)
		return
	}
	content, err := os.ReadFile(srcFull)
	if err != nil {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}
	if err := os.MkdirAll(filepath.Dir(dstFull), 0755); err != nil {
		http.Error(w, "mkdir failed", http.StatusInternalServerError)
		return
	}
	if err := AtomicWrite(dstFull, content, srcInfo.Mode()); err != nil {
		http.Error(w, "write failed", http.StatusInternalServerError)
		return
	}
	if _, err := a.history.Capture(req.Dest, content, sess.Username, "copy"); err != nil {
		a.logf("history capture after copy %s: %v", req.Dest, err)
	}
	a.git.Commit(req.Dest, sess.Username, "copy")
	a.metrics.Op("copy")
	a.writeAudit(r, AuditEntry{Action: "copy", Source: req.Source, Dest: req.Dest})
	writeJSON(w, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func etagFor(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

func diffLineCount(old, new []byte) int {
	oldLines := strings.Split(string(old), "\n")
	newLines := strings.Split(string(new), "\n")
	changed := 0
	min := len(oldLines)
	if len(newLines) < min {
		min = len(newLines)
	}
	for i := 0; i < min; i++ {
		if oldLines[i] != newLines[i] {
			changed++
		}
	}
	changed += abs(len(newLines) - len(oldLines))
	return changed
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func isMaxBytesError(err error) bool {
	if err == nil {
		return false
	}
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "request body too large") || strings.Contains(msg, "MaxBytesError")
}

// decodeJSON reads a JSON body into v. Returns true on success; on failure it
// has already written the appropriate HTTP error response. The body is read
// through the middleware-installed MaxBytesReader, so oversized payloads are
// reported as 413 regardless of where in the stream the limit is hit.
func decodeJSON(w http.ResponseWriter, r *http.Request, v interface{}) bool {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if isMaxBytesError(err) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return false
	}
	if len(body) == 0 {
		http.Error(w, "empty request body", http.StatusBadRequest)
		return false
	}
	if err := json.Unmarshal(body, v); err != nil {
		if isMaxBytesError(err) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return false
	}
	return true
}

// readLimited is a safety helper used by handlers that read raw bodies
// without JSON parsing.
func readLimited(r io.ReadCloser, max int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, max))
}
