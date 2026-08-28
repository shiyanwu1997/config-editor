package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupSearchFixture(t *testing.T) (string, map[string]string, []string) {
	t.Helper()
	root, err := os.MkdirTemp("", "cfgedit-search-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })

	files := map[string]string{
		"svc_a/configs/log.yaml":  "level: info\nlogger: stdout\n",
		"svc_a/configs/app.yaml":  "name: a\nport: 8080\n",
		"svc_b/configs/log.yaml":  "level: debug\nlogger: file\n",
		"svc_b/configs/extra.txt": "plain text\nlevel: text\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	roots := map[string]string{"demo": root}
	return root, roots, []string{"demo"}
}

func TestFileCollector(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	got, err := c.Collect()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Errorf("expected 4 files, got %d: %v", len(got), got)
	}
	for _, f := range got {
		if !strings.HasPrefix(f, "demo/") {
			t.Errorf("file %q missing label prefix", f)
		}
	}
}

func TestSearchRunner_LiteralCaseInsensitive(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	pr, _ := NewPathResolver(roots)
	r := NewSearchRunner(c, pr)
	results, total, err := r.Search(nil, SearchOptions{Query: "LEVEL"})
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Errorf("case-insensitive search for LEVEL should match 'level:' lines, got 0")
	}
	_ = results
}

func TestSearchRunner_LiteralCaseSensitive(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	pr, _ := NewPathResolver(roots)
	r := NewSearchRunner(c, pr)
	_, total, err := r.Search(nil, SearchOptions{Query: "LEVEL", CaseSensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Errorf("case-sensitive search for uppercase LEVEL should not match lowercase 'level:'; got %d", total)
	}
	_, total, err = r.Search(nil, SearchOptions{Query: "level", CaseSensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Errorf("case-sensitive search for 'level' should match")
	}
}

func TestSearchRunner_Regex(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	pr, _ := NewPathResolver(roots)
	r := NewSearchRunner(c, pr)
	_, total, err := r.Search(nil, SearchOptions{Query: "^level:", Regex: true})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Errorf("expected 3 matches for ^level: regex (3 yaml files have it at start of line); got %d", total)
	}
}

func TestSearchRunner_FileGlob(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	pr, _ := NewPathResolver(roots)
	r := NewSearchRunner(c, pr)
	results, _, err := r.Search(nil, SearchOptions{Query: "level", FileGlob: "*.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 file matching *.txt, got %d", len(results))
	}
	if !strings.HasSuffix(results[0].Path, "extra.txt") {
		t.Errorf("wrong file matched: %s", results[0].Path)
	}
}

func TestSearchRunner_InvalidRegex(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	pr, _ := NewPathResolver(roots)
	r := NewSearchRunner(c, pr)
	_, _, err := r.Search(nil, SearchOptions{Query: "[unclosed", Regex: true})
	if err == nil {
		t.Error("expected error for invalid regex")
	}
}

func TestSearchRunner_PreviewReplace(t *testing.T) {
	_, roots, order := setupSearchFixture(t)
	c := NewFileCollector(roots, order)
	pr, _ := NewPathResolver(roots)
	r := NewSearchRunner(c, pr)
	previews, total, err := r.PreviewReplace(nil, SearchOptions{Query: "info"}, "INFO")
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Errorf("expected at least 1 match for 'info'")
	}
	changed := 0
	for _, p := range previews {
		for _, line := range p.After {
			if strings.Contains(line, "INFO") {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Error("preview does not contain replacement")
	}
}

func TestFilterFiles(t *testing.T) {
	files := []string{"demo/ad/x", "demo/ts/y", "demo/ad/sub/z", "demo/other"}
	ad := &Session{Groups: []string{"ad"}}
	got := FilterFiles(files, ad)
	if len(got) != 2 {
		t.Errorf("expected 2 files for ad group, got %d: %v", len(got), got)
	}
	for _, f := range got {
		if !strings.HasPrefix(StripLabel(f), "ad") {
			t.Errorf("non-ad file leaked: %s", f)
		}
	}
}
