package app

import (
	"net/http"
	"strings"
)

// handleValidate runs the same YAML/JSON validation that the save handler
// uses, but without touching disk. Used by the editor for real-time syntax
// feedback as the user types.
//
// POST /api/validate
//   body: {"path": "gfx_dev/foo.yaml", "content": "..."}
//   resp: {"valid": true, "validated": true} on success
//         {"valid": false, "validated": true, "errors": [{"line": 7, "message": "..."}]} on failure
//         {"valid": true, "validated": false} for non-YAML/JSON extensions
func (a *App) handleValidate(w http.ResponseWriter, r *http.Request) {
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
	if !CheckGroupAccess(sess, req.Path) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	// Reject paths whose label isn't a known root. We don't run full
	// EvalSymlinks — the file might not exist on disk yet (the user is
	// previewing a brand-new buffer).
	label, _, ok := SplitLabel(req.Path)
	if !ok || !a.resolver.HasLabel(label) {
		http.Error(w, "unknown root label", http.StatusBadRequest)
		return
	}

	errs := ValidateContentDetailed(req.Path, []byte(req.Content))
	resp := map[string]interface{}{
		"valid":     len(errs) == 0,
		"validated": ValidatedExtension(req.Path),
		"errors":    errs,
	}
	writeJSON(w, resp)
}
