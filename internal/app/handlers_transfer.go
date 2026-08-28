package app

import (
	"archive/zip"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// skipDirNames are metadata directories that must never leak into downloads.
var skipDirNames = map[string]bool{
	".config-editor-history": true,
	".config-editor-drafts": true,
	".git":                   true,
}

func (a *App) handleDownload(w http.ResponseWriter, r *http.Request) {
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
	// A bare root label ("demo") has no "/" so Resolve rejects it; the root
	// directory itself is a valid download target.
	full := a.resolver.RootPath(relPath)
	if full == "" {
		var err error
		full, err = a.resolver.Resolve(relPath)
		if err != nil {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}

	if !info.IsDir() {
		a.writeAudit(r, AuditEntry{Action: "download", Path: relPath})
		a.metrics.Op("download")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+sanitizeDownloadName(filepath.Base(full))+"\"")
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeFile(w, r, full)
		return
	}

	// Directory: stream a zip archive.
	_, rest, _ := SplitLabel(relPath)
	if rest == "" {
		rest = relPath // bare root label
	}
	archiveName := sanitizeDownloadName(strings.ReplaceAll(rest, "/", "_") + ".zip")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+archiveName+"\"")
	w.Header().Set("Content-Type", "application/zip")
	a.writeAudit(r, AuditEntry{Action: "download", Path: relPath, Note: "directory zip"})
	a.metrics.Op("download")
	zw := zip.NewWriter(w)
	defer zw.Close()
	_ = filepath.WalkDir(full, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries, keep streaming
		}
		rel, relErr := filepath.Rel(full, path)
		if relErr != nil || rel == "." {
			return nil
		}
		if d.IsDir() {
			if skipDirNames[d.Name()] {
				return filepath.SkipDir
			}
			return mkZipDir(zw, rel)
		}
		return addZipFile(zw, path, rel)
	})
}

func mkZipDir(zw *zip.Writer, rel string) error {
	_, err := zw.Create(filepath.ToSlash(rel) + "/")
	return err
}

func addZipFile(zw *zip.Writer, full, rel string) error {
	f, err := os.Open(full)
	if err != nil {
		return nil // unreadable file: skip rather than abort the archive
	}
	defer f.Close()
	w, err := zw.Create(filepath.ToSlash(rel))
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

func sanitizeDownloadName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 0x20 {
			return '_'
		}
		return r
	}, name)
	if name == "" {
		return "download"
	}
	return name
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	// Parse multipart manually instead of relying on r.FormValue so the
	// maxBody middleware limit is enforced on the raw stream.
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		http.Error(w, "invalid multipart form: "+err.Error(), http.StatusBadRequest)
		return
	}
	targetDir := strings.TrimSpace(r.FormValue("path"))
	if targetDir == "" {
		http.Error(w, "path parameter required", http.StatusBadRequest)
		return
	}
	if !CheckGroupAccess(sess, targetDir) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		http.Error(w, "no files uploaded", http.StatusBadRequest)
		return
	}

	type uploaded struct {
		Path string `json:"path"`
		Size int64  `json:"size"`
	}
	var saved []uploaded
	var failed []map[string]string
	names := make([]string, 0, len(files))
	for _, fh := range files {
		name := filepath.Base(fh.Filename) // strip any client-side path components
		relPath := strings.TrimSuffix(targetDir, "/") + "/" + name
		full, err := a.resolver.Resolve(relPath)
		if err != nil {
			failed = append(failed, map[string]string{"path": relPath, "error": "access denied"})
			continue
		}
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			failed = append(failed, map[string]string{"path": relPath, "error": "is a directory"})
			continue
		}
		data, err := readMultipartFile(fh)
		if err != nil {
			failed = append(failed, map[string]string{"path": relPath, "error": err.Error()})
			continue
		}
		if err := ValidateContent(name, data); err != nil {
			failed = append(failed, map[string]string{"path": relPath, "error": "syntax error: " + err.Error()})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			failed = append(failed, map[string]string{"path": relPath, "error": "mkdir failed"})
			continue
		}
		mode := os.FileMode(0644)
		if err := AtomicWrite(full, data, mode); err != nil {
			failed = append(failed, map[string]string{"path": relPath, "error": "write failed"})
			continue
		}
		if _, err := a.history.Capture(relPath, data, sess.Username, "upload"); err != nil {
			a.logf("history capture after upload %s: %v", relPath, err)
		}
		a.git.Commit(relPath, sess.Username, "upload")
		saved = append(saved, uploaded{Path: relPath, Size: fh.Size})
		names = append(names, relPath)
	}
	a.metrics.Op("upload")
	a.writeAudit(r, AuditEntry{
		Action: "upload",
		Path:   targetDir,
		Note:   strings.Join(names, ", "),
	})
	writeJSON(w, map[string]interface{}{
		"status": "ok",
		"saved":  saved,
		"failed": failed,
	})
}

func readMultipartFile(fh *multipart.FileHeader) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 64<<20))
}
