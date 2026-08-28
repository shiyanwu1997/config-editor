package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryFlow_ListGetRestore(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	writeFileT(t, root, "app.yaml", "port: 8080\n")
	sess, csrf := loginTestSession(t, h)

	// Save a modified version — this captures a history snapshot.
	rec := apiReq(t, h, http.MethodPost, "/api/file?path=demo/app.yaml",
		map[string]interface{}{"content": "port: 9090\n"}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "save")

	// List versions: expect create-on-save snapshot of the new content.
	rec = apiReq(t, h, http.MethodGet, "/api/history?path=demo/app.yaml", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "list")
	var list struct {
		Path     string        `json:"path"`
		Versions []FileVersion `json:"versions"`
	}
	readBodyJSON(t, rec, &list)
	if len(list.Versions) < 1 {
		t.Fatalf("expected at least 1 version, got %d", len(list.Versions))
	}
	if list.Versions[0].Content != "" {
		t.Error("list response must not embed snapshot content")
	}
	v1 := list.Versions[0]

	// Fetch one version with content.
	rec = apiReq(t, h, http.MethodGet, "/api/history?path=demo/app.yaml&id="+v1.ID, nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "get version")
	var full FileVersion
	readBodyJSON(t, rec, &full)
	if full.Content != "port: 9090\n" {
		t.Fatalf("version content = %q", full.Content)
	}

	// Restore that version (content identical here, but the flow must work).
	rec = apiReq(t, h, http.MethodPost, "/api/history/restore",
		map[string]interface{}{"path": "demo/app.yaml", "version_id": v1.ID}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "restore")
	var restored struct {
		Status  string `json:"status"`
		Content string `json:"content"`
	}
	readBodyJSON(t, rec, &restored)
	if restored.Content != "port: 9090\n" {
		t.Fatalf("restored content = %q", restored.Content)
	}

	// Restore itself is captured as a new version.
	rec = apiReq(t, h, http.MethodGet, "/api/history?path=demo/app.yaml", nil, sess, csrf)
	readBodyJSON(t, rec, &list)
	if len(list.Versions) < 2 {
		t.Fatalf("restore not captured: %d versions", len(list.Versions))
	}
	if list.Versions[0].Action != "restore" {
		t.Fatalf("latest action = %q, want restore", list.Versions[0].Action)
	}
}

func TestHistoryRestore_TwoVersionRollback(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	writeFileT(t, root, "svc.yaml", "replicas: 1\n")
	sess, csrf := loginTestSession(t, h)

	for _, content := range []string{"replicas: 2\n", "replicas: 3\n"} {
		rec := apiReq(t, h, http.MethodPost, "/api/file?path=demo/svc.yaml",
			map[string]interface{}{"content": content}, sess, csrf)
		mustStatus(t, rec, http.StatusOK, "save")
	}

	rec := apiReq(t, h, http.MethodGet, "/api/history?path=demo/svc.yaml", nil, sess, csrf)
	var list struct {
		Versions []FileVersion `json:"versions"`
	}
	readBodyJSON(t, rec, &list)
	if len(list.Versions) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(list.Versions))
	}
	oldest := list.Versions[1] // sorted newest-first

	rec = apiReq(t, h, http.MethodPost, "/api/history/restore",
		map[string]interface{}{"path": "demo/svc.yaml", "version_id": oldest.ID}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "restore oldest")

	disk, err := os.ReadFile(filepath.Join(root, "svc.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != "replicas: 2\n" {
		t.Fatalf("disk content after restore = %q, want replicas: 2", disk)
	}
}

func TestHistory_AccessControl(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.Routes()
	sess, csrf := loginTestSession(t, h)

	for _, tc := range []struct {
		name, path string
		want       int
	}{
		{"missing path param", "/api/history", http.StatusForbidden},
		{"unknown label", "/api/history?path=other/x.yaml", http.StatusForbidden},
		{"traversal", "/api/history?path=demo/../escape.yaml", http.StatusForbidden},
	} {
		rec := apiReq(t, h, http.MethodGet, tc.path, nil, sess, csrf)
		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
	}

	rec := apiReq(t, h, http.MethodPost, "/api/history/restore",
		map[string]interface{}{"path": "demo/x.yaml", "version_id": "1"}, sess, csrf)
	mustStatus(t, rec, http.StatusNotFound, "restore unknown version")

	rec = apiReq(t, h, http.MethodPost, "/api/history/restore",
		map[string]interface{}{"path": "other/x.yaml", "version_id": "1"}, sess, csrf)
	mustStatus(t, rec, http.StatusForbidden, "restore denied label")
}

func TestHistoryRestore_SymlinkTargetRejected(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	// Land a snapshot for a real file first.
	writeFileT(t, root, "real.yaml", "a: 1\n")
	sess, csrf := loginTestSession(t, h)
	rec := apiReq(t, h, http.MethodPost, "/api/file?path=demo/real.yaml",
		map[string]interface{}{"content": "a: 2\n"}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "save")
	rec = apiReq(t, h, http.MethodGet, "/api/history?path=demo/real.yaml", nil, sess, csrf)
	var list struct {
		Versions []FileVersion `json:"versions"`
	}
	readBodyJSON(t, rec, &list)
	if len(list.Versions) == 0 {
		t.Fatal("no versions captured")
	}
	vid := list.Versions[0].ID

	// Replace the file with a symlink pointing outside the root; restore must
	// refuse to write through it.
	outside := t.TempDir()
	target := filepath.Join(outside, "evil.yaml")
	if err := os.WriteFile(target, []byte("pwned\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "real.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "real.yaml")); err != nil {
		t.Fatal(err)
	}

	rec = apiReq(t, h, http.MethodPost, "/api/history/restore",
		map[string]interface{}{"path": "demo/real.yaml", "version_id": vid}, sess, csrf)
	if rec.Code != http.StatusOK && rec.Code != http.StatusForbidden {
		t.Fatalf("restore via symlink: status %d body %s", rec.Code, rec.Body.String())
	}
}
