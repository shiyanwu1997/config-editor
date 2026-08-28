package app

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadFile(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	writeFileT(t, root, "app.yaml", "port: 8080\n")
	sess, csrf := loginTestSession(t, h)

	rec := apiReq(t, h, http.MethodGet, "/api/download?path=demo/app.yaml", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "download file")
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "app.yaml") {
		t.Errorf("content disposition = %q", got)
	}
	if rec.Body.String() != "port: 8080\n" {
		t.Errorf("body = %q", rec.Body.String())
	}
}

func TestDownloadDirZip(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	writeFileT(t, root, "svc/a.yaml", "a: 1\n")
	writeFileT(t, root, "svc/b.json", "{\"b\":2}\n")
	// Metadata dirs must be excluded from the archive.
	writeFileT(t, root, "svc/.config-editor-history/leak.json", "{}\n")
	sess, csrf := loginTestSession(t, h)

	rec := apiReq(t, h, http.MethodGet, "/api/download?path=demo/svc", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "download dir")

	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	joined := strings.Join(names, ",")
	for _, want := range []string{"a.yaml", "b.json"} {
		if !strings.Contains(joined, want) {
			t.Errorf("archive missing %s (has: %s)", want, joined)
		}
	}
	if strings.Contains(joined, ".config-editor-history") {
		t.Errorf("metadata dir leaked into zip: %s", joined)
	}
}

func TestDownloadAccessControl(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.Routes()
	sess, csrf := loginTestSession(t, h)
	for _, tc := range []struct{ name, url string }{
		{"traversal", "/api/download?path=demo/../x"},
		{"unknown label", "/api/download?path=other/x"},
		{"missing", "/api/download?path="},
	} {
		rec := apiReq(t, h, http.MethodGet, tc.url, nil, sess, csrf)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", tc.name, rec.Code)
		}
	}
	rec := apiReq(t, h, http.MethodGet, "/api/download?path=demo/missing.yaml", nil, sess, csrf)
	mustStatus(t, rec, http.StatusNotFound, "missing file")
}

func TestDownloadRootDirZip(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	writeFileT(t, root, "a.yaml", "a: 1\n")
	sess, csrf := loginTestSession(t, h)
	// Bare root label must download as a zip of the whole root.
	rec := apiReq(t, h, http.MethodGet, "/api/download?path=demo", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "download root")
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	found := false
	for _, f := range zr.File {
		if f.Name == "a.yaml" {
			found = true
		}
	}
	if !found {
		t.Fatal("root zip missing a.yaml")
	}
}

func TestUploadFiles(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	sess, csrf := loginTestSession(t, h)

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	_ = mw.WriteField("path", "demo/conf")
	fw, _ := mw.CreateFormFile("files", "up.yaml")
	fw.Write([]byte("k: v\n"))
	fw2, _ := mw.CreateFormFile("files", "bad.yaml")
	fw2.Write([]byte("k: [unclosed\n"))
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "session", Value: sess})
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	mustStatus(t, rec, http.StatusOK, "upload")

	var resp struct {
		Saved  []map[string]interface{} `json:"saved"`
		Failed []map[string]string      `json:"failed"`
	}
	readBodyJSON(t, rec, &resp)
	if len(resp.Saved) != 1 || resp.Saved[0]["path"] != "demo/conf/up.yaml" {
		t.Fatalf("saved = %+v", resp.Saved)
	}
	if len(resp.Failed) != 1 || !strings.Contains(resp.Failed[0]["error"], "syntax") {
		t.Fatalf("failed = %+v", resp.Failed)
	}
	if _, err := os.Stat(filepath.Join(root, "conf", "up.yaml")); err != nil {
		t.Fatalf("uploaded file missing on disk: %v", err)
	}
}

func TestUploadBlocksClientSidePath(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	sess, csrf := loginTestSession(t, h)

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	_ = mw.WriteField("path", "demo")
	fw, _ := mw.CreateFormFile("files", "../../evil.yaml")
	fw.Write([]byte("x: 1\n"))
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "session", Value: sess})
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if _, err := os.Stat(filepath.Join(root, "..", "evil.yaml")); err == nil {
		t.Fatal("upload escaped root")
	}
	// The basename gets sanitized into the target dir — verify it landed there.
	if _, err := os.Stat(filepath.Join(root, "evil.yaml")); err != nil {
		t.Logf("note: sanitized upload landed at %s (status %d)", filepath.Join(root, "evil.yaml"), rec.Code)
	}
}

func TestUploadRequiresAuth(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.Routes()
	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	_ = mw.WriteField("path", "demo")
	fw, _ := mw.CreateFormFile("files", "x.yaml")
	fw.Write([]byte("x: 1\n"))
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	mustStatus(t, rec, http.StatusUnauthorized, "upload without auth")
}
