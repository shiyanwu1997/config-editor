package app

import (
	"net/http"
	"os"
	"strings"
)

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Query    string `json:"query"`
		Regex    bool   `json:"regex"`
		CaseSens bool   `json:"case_sensitive"`
		FileGlob string `json:"file_glob"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		http.Error(w, "query required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	opts := SearchOptions{
		Query: req.Query, Regex: req.Regex, CaseSensitive: req.CaseSens, FileGlob: req.FileGlob,
	}
	results, total, err := a.search.Search(sess, opts)
	if err != nil {
		a.logf("search error: %v", err)
		http.Error(w, "search failed", http.StatusInternalServerError)
		return
	}
	a.writeAudit(r, AuditEntry{
		Action:       "search",
		Query:        req.Query,
		FilesMatched: len(results),
	})
	a.metrics.Op("search")
	writeJSON(w, map[string]interface{}{
		"query":         req.Query,
		"results":       results,
		"total_matches": total,
	})
}

func (a *App) handleReplace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Query    string `json:"query"`
		Replace  string `json:"replace"`
		Regex    bool   `json:"regex"`
		CaseSens bool   `json:"case_sensitive"`
		FileGlob string `json:"file_glob"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		http.Error(w, "query required", http.StatusBadRequest)
		return
	}
	sess := sessionFromCtx(r)
	opts := SearchOptions{
		Query: req.Query, Regex: req.Regex, CaseSensitive: req.CaseSens, FileGlob: req.FileGlob,
	}

	if r.URL.Query().Get("dry_run") == "1" {
		previews, total, err := a.search.PreviewReplace(sess, opts, req.Replace)
		if err != nil {
			http.Error(w, "preview failed", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]interface{}{
			"files":          previews,
			"total_matches":  total,
			"files_affected": len(previews),
		})
		return
	}

	files, err := a.collector.Collect()
	if err != nil {
		http.Error(w, "collect failed", http.StatusInternalServerError)
		return
	}
	files = FilterFiles(files, sess)
	totalFiles := 0
	totalReplaced := 0
	for _, rel := range files {
		if !fileMatchesGlob(rel, opts.FileGlob) {
			continue
		}
		full, err := a.resolver.Resolve(rel)
		if err != nil {
			continue
		}
		content, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		old := string(content)
		var newStr string
		if opts.Regex {
			re, err := compileSearchRegex(opts.Query, opts.CaseSensitive)
			if err != nil {
				continue
			}
			newStr = re.ReplaceAllString(old, req.Replace)
		} else {
			newStr = replaceAllLiteral(old, opts.Query, req.Replace, opts.CaseSensitive)
		}
		if newStr == old {
			continue
		}
		info, _ := os.Stat(full)
		mode := os.FileMode(0644)
		if info != nil {
			mode = info.Mode()
		}
		if err := AtomicWrite(full, []byte(newStr), mode); err != nil {
			a.logf("replace %s: %v", rel, err)
			continue
		}
		if _, err := a.history.Capture(rel, []byte(newStr), sess.Username, "replace", "批量替换: "+req.Query+" -> "+req.Replace); err != nil {
			a.logf("history capture after replace %s: %v", rel, err)
		}
		a.git.Commit(rel, sess.Username, "replace")
		totalFiles++
		if opts.Regex {
			re, _ := compileSearchRegex(opts.Query, opts.CaseSensitive)
			if re != nil {
				totalReplaced += len(re.FindAllStringIndex(old, -1))
			}
		} else {
			totalReplaced += strings.Count(old, opts.Query)
		}
	}
	a.metrics.Op("replace")
	a.logf("replace '%s' -> '%s' in %d files (by %s)", req.Query, req.Replace, totalFiles, sess.Username)
	a.writeAudit(r, AuditEntry{
		Action:       "replace",
		Query:        req.Query,
		Replace:      req.Replace,
		FilesChanged: totalFiles,
	})
	writeJSON(w, map[string]interface{}{
		"status":           "ok",
		"files_changed":    totalFiles,
		"matches_replaced": totalReplaced,
	})
}
