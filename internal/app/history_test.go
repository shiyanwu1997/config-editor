package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryStoreCaptureListAndGet(t *testing.T) {
	root := t.TempDir()
	store := NewHistoryStore(map[string]string{"demo": root})

	first, err := store.Capture("demo/team/app.yaml", []byte("port: 8080\n"), "alice", "create")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Capture("demo/team/app.yaml", []byte("port: 9090\n"), "bob", "save"); err != nil {
		t.Fatal(err)
	}
	versions, err := store.List("demo/team/app.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(versions))
	}
	if versions[0].Content != "" {
		t.Error("list response must not include snapshot content")
	}
	got, err := store.Get("demo/team/app.yaml", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "port: 8080\n" || got.User != "alice" {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".config-editor-history")); err != nil {
		t.Fatalf("history directory missing: %v", err)
	}
}

func TestHistoryStorePathAndIDIsolation(t *testing.T) {
	store := NewHistoryStore(map[string]string{"demo": t.TempDir()})
	v, err := store.Capture("demo/a.yaml", []byte("a: 1\n"), "admin", "save")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("demo/b.yaml", v.ID); err != ErrVersionNotFound {
		t.Fatalf("version leaked across paths: %v", err)
	}
	if _, err := store.Get("demo/a.yaml", "../"+v.ID); err != ErrVersionNotFound {
		t.Fatalf("unsafe version id accepted: %v", err)
	}
}

func TestHistoryStorePrunesOldVersions(t *testing.T) {
	root := t.TempDir()
	store := NewHistoryStore(map[string]string{"demo": root})
	for i := 0; i < maxHistoryVersions+5; i++ {
		if _, err := store.Capture("demo/app.yaml", []byte{byte(i)}, "admin", "save"); err != nil {
			t.Fatal(err)
		}
	}
	versions, err := store.List("demo/app.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != maxHistoryVersions {
		t.Fatalf("expected %d retained versions, got %d", maxHistoryVersions, len(versions))
	}
}
