package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setupResolverRoots(t *testing.T) (string, map[string]string, func()) {
	t.Helper()
	root, err := os.MkdirTemp("", "cfgedit-test-*")
	if err != nil {
		t.Fatalf("mktemp: %v", err)
	}
	// Create a normal subdirectory with a file.
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "file.yaml"), []byte("hello: world\n"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	// Create a symlink that escapes root.
	target := "/etc"
	if runtime.GOOS == "windows" {
		target = `C:\Windows`
	}
	_ = os.Symlink(target, filepath.Join(root, "escape"))

	roots := map[string]string{"demo": root}
	cleanup := func() { os.RemoveAll(root) }
	return root, roots, cleanup
}

func TestPathResolver_Existing(t *testing.T) {
	root, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, err := NewPathResolver(roots)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pr.Resolve("demo/sub/file.yaml")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	// EvalSymlinks resolves /var -> /private/var on macOS, so compare against
	// the evaluated root, not the raw temp dir path.
	rootEvaled, _ := filepath.EvalSymlinks(root)
	want := filepath.Join(rootEvaled, "sub", "file.yaml")
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestPathResolver_NewFileInNewDir(t *testing.T) {
	_, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, err := NewPathResolver(roots)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pr.Resolve("demo/brand/new/path/file.yaml")
	if err != nil {
		t.Fatalf("resolve new path: %v", err)
	}
	if !strings.HasSuffix(got, filepath.FromSlash("brand/new/path/file.yaml")) {
		t.Errorf("unexpected resolved path: %s", got)
	}
}

func TestPathResolver_TraversalBlocked(t *testing.T) {
	_, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, _ := NewPathResolver(roots)
	cases := []string{
		"demo/../../../etc/passwd",
		"demo/sub/../../../../etc/passwd",
		"demo/../..",
	}
	for _, c := range cases {
		if _, err := pr.Resolve(c); err == nil {
			t.Errorf("expected denial for %q, got nil", c)
		}
	}
}

func TestPathResolver_SymlinkEscape(t *testing.T) {
	_, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, _ := NewPathResolver(roots)
	// "demo/escape" points to /etc — must be denied even though it exists.
	if _, err := pr.Resolve("demo/escape"); err != ErrAccessDenied {
		t.Errorf("expected ErrAccessDenied for symlink escape, got %v", err)
	}
	// "demo/escape/passwd" — same.
	if _, err := pr.Resolve("demo/escape/passwd"); err != ErrAccessDenied {
		t.Errorf("expected ErrAccessDenied for symlink escape child, got %v", err)
	}
}

func TestPathResolver_NullByte(t *testing.T) {
	_, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, _ := NewPathResolver(roots)
	if _, err := pr.Resolve("demo/\x00evil"); err == nil {
		t.Error("expected denial for NUL byte")
	}
}

func TestPathResolver_AbsoluteSub(t *testing.T) {
	_, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, _ := NewPathResolver(roots)
	if _, err := pr.Resolve("demo//etc/passwd"); err != nil {
		// Note: filepath.Join cleans this to /etc/passwd which is absolute;
		// EvalSymlinks would resolve and prefix check would deny.
		// Either denial at absolute check or prefix check is acceptable.
	} else {
		// Should not succeed.
		t.Errorf("absolute sub-path should not resolve to a valid path")
	}
}

func TestPathResolver_UnknownLabel(t *testing.T) {
	_, roots, cleanup := setupResolverRoots(t)
	defer cleanup()
	pr, _ := NewPathResolver(roots)
	if _, err := pr.Resolve("unknown/x"); err == nil {
		t.Error("expected denial for unknown label")
	}
	if _, err := pr.Resolve("nolabel"); err == nil {
		t.Error("expected denial for missing slash")
	}
}

func TestStripLabel(t *testing.T) {
	cases := []struct{ in, want string }{
		{"label", "label"},
		{"label/", ""},
		{"label/sub", "sub"},
		{"label/a/b/c", "a/b/c"},
		{"", ""},
	}
	for _, c := range cases {
		if got := StripLabel(c.in); got != c.want {
			t.Errorf("StripLabel(%q) = %q want %q", c.in, got, c.want)
		}
	}
}

func TestCheckGroupAccess(t *testing.T) {
	admin := &Session{Username: "admin", Groups: nil}
	ad := &Session{Username: "ad", Groups: []string{"ad"}}
	ts := &Session{Username: "ts", Groups: []string{"ts"}}

	cases := []struct {
		sess *Session
		path string
		want bool
	}{
		{admin, "demo/anything", true},
		{ad, "demo/ad/file", true},
		{ad, "demo/ts/file", false},
		{ad, "demo/admin", false}, // "admin" is not "ad" or "ad/..."
		{ad, "demo/ad", true},
		{ts, "demo/ts/x/y", true},
		{ts, "demo/ts", true},
		{nil, "demo/x", true}, // nil session treated as full access (defensive)
	}
	for _, c := range cases {
		if got := CheckGroupAccess(c.sess, c.path); got != c.want {
			t.Errorf("sess=%v path=%q: got %v want %v", c.sess == nil, c.path, got, c.want)
		}
	}
}

func TestAtomicWrite(t *testing.T) {
	dir, err := os.MkdirTemp("", "cfgedit-atomic-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "target.yaml")
	if err := os.WriteFile(target, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(target, []byte("new content"), 0644); err != nil {
		t.Fatalf("atomic write: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new content" {
		t.Errorf("got %q want %q", got, "new content")
	}
	// Ensure no tmp files leaked.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") || strings.HasPrefix(e.Name(), ".cfgedit-tmp-") {
			t.Errorf("temp file leaked: %s", e.Name())
		}
	}
}
