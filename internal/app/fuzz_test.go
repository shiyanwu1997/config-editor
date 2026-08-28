package app

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzResolvePath ensures no input can escape the root or panic.
func FuzzResolvePath(f *testing.F) {
	root, err := os.MkdirTemp("", "cfgedit-fuzz-*")
	if err != nil {
		f.Fatal(err)
	}
	f.Cleanup(func() { os.RemoveAll(root) })
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0755); err != nil {
		f.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "file.txt"), []byte("x"), 0644); err != nil {
		f.Fatal(err)
	}
	// Seed corpus.
	f.Add("demo/sub/file.txt")
	f.Add("demo/../../etc/passwd")
	f.Add("demo/\x00x")
	f.Add("demo/sub/../../..")
	f.Add("demo//etc/passwd")
	f.Add("demo")
	f.Add("")

	pr, err := NewPathResolver(map[string]string{"demo": root})
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, in string) {
		got, err := pr.Resolve(in)
		if err != nil {
			return
		}
		// Any successful resolution must be inside the root.
		rootEvaled, _ := filepath.EvalSymlinks(root)
		if got != rootEvaled && !startsWith(got, rootEvaled+string(filepath.Separator)) {
			t.Errorf("path escaped root: %q (root=%q)", got, rootEvaled)
		}
	})
}

func startsWith(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}
