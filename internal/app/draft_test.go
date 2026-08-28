package app

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestDraftStoreSaveGetClear(t *testing.T) {
	root := t.TempDir()
	s := NewDraftStore(map[string]string{"demo": root})

	if err := s.Save("demo/a.yaml", "admin", "draft content"); err != nil {
		t.Fatal(err)
	}
	d, ok := s.Get("demo/a.yaml")
	if !ok || d.Content != "draft content" || d.User != "admin" {
		t.Fatalf("get = %+v ok=%v", d, ok)
	}

	s.Clear("demo/a.yaml")
	if _, ok := s.Get("demo/a.yaml"); ok {
		t.Fatal("draft not cleared")
	}

	// Drafts must live under the hidden dir, not next to the file.
	if _, err := os.Stat(filepath.Join(root, ".config-editor-drafts")); err != nil {
		t.Fatalf("draft dir missing: %v", err)
	}
}

func TestDraftStoreIsolation(t *testing.T) {
	s := NewDraftStore(map[string]string{"demo": t.TempDir()})
	if err := s.Save("demo/a.yaml", "u", "x"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("demo/b.yaml"); ok {
		t.Fatal("draft leaked across paths")
	}
	if _, ok := s.Get("other/a.yaml"); ok {
		t.Fatal("draft leaked across roots")
	}
}

func TestDraftStoreConcurrentSaves(t *testing.T) {
	s := NewDraftStore(map[string]string{"demo": t.TempDir()})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.Save("demo/a.yaml", "admin", "c")
		}()
	}
	wg.Wait()
	if _, ok := s.Get("demo/a.yaml"); !ok {
		t.Fatal("concurrent saves lost the draft")
	}
}

func TestDraftCleanupExpired(t *testing.T) {
	root := t.TempDir()
	s := NewDraftStore(map[string]string{"demo": root})
	if err := s.Save("demo/old.yaml", "u", "old"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("demo/new.yaml", "u", "new"); err != nil {
		t.Fatal(err)
	}
	// Backdate one draft's internal timestamp beyond the TTL.
	file, err := s.draftFile("demo/old.yaml")
	if err != nil {
		t.Fatal(err)
	}
	stale := `{"path":"demo/old.yaml","user":"u","content":"old","updated_at":"` +
		time.Now().Add(-draftTTL - time.Hour).UTC().Format(time.RFC3339Nano) + `"}`
	if err := os.WriteFile(file, []byte(stale), 0600); err != nil {
		t.Fatal(err)
	}
	s.cleanupOnce(time.Now())
	if _, ok := s.Get("demo/old.yaml"); ok {
		t.Fatal("expired draft survived cleanup")
	}
	if _, ok := s.Get("demo/new.yaml"); !ok {
		t.Fatal("fresh draft wrongly removed")
	}
}

func TestDraftHandlerFlow(t *testing.T) {
	a, root := newTestApp(t)
	h := a.Routes()
	writeFileT(t, root, "a.yaml", "orig: 1\n")
	sess, csrf := loginTestSession(t, h)

	// No draft initially.
	rec := apiReq(t, h, http.MethodGet, "/api/draft?path=demo/a.yaml", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "get empty")
	var resp struct {
		Exists bool `json:"exists"`
	}
	readBodyJSON(t, rec, &resp)
	if resp.Exists {
		t.Fatal("unexpected draft")
	}

	// Save a draft.
	rec = apiReq(t, h, http.MethodPut, "/api/draft",
		map[string]string{"path": "demo/a.yaml", "content": "orig: 2"}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "put draft")

	rec = apiReq(t, h, http.MethodGet, "/api/draft?path=demo/a.yaml", nil, sess, csrf)
	readBodyJSON(t, rec, &resp)
	if !resp.Exists {
		t.Fatal("draft missing after put")
	}

	// Draft must NOT create a history snapshot.
	rec = apiReq(t, h, http.MethodGet, "/api/history?path=demo/a.yaml", nil, sess, csrf)
	var list struct {
		Versions []FileVersion `json:"versions"`
	}
	readBodyJSON(t, rec, &list)
	if len(list.Versions) != 0 {
		t.Fatalf("draft leaked into history: %d versions", len(list.Versions))
	}

	// Saving the file clears the draft.
	rec = apiReq(t, h, http.MethodPost, "/api/file?path=demo/a.yaml",
		map[string]interface{}{"content": "orig: 3\n"}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "save file")
	rec = apiReq(t, h, http.MethodGet, "/api/draft?path=demo/a.yaml", nil, sess, csrf)
	readBodyJSON(t, rec, &resp)
	if resp.Exists {
		t.Fatal("draft not cleared after save")
	}

	// Access control.
	rec = apiReq(t, h, http.MethodPut, "/api/draft",
		map[string]string{"path": "other/a.yaml", "content": "x"}, sess, csrf)
	mustStatus(t, rec, http.StatusForbidden, "draft to other root")
}
