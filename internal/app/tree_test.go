package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildTree(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "svc_a", "configs"), 0755)
	os.WriteFile(filepath.Join(root, "svc_a", "configs", "log.yaml"), []byte("x"), 0644)
	os.MkdirAll(filepath.Join(root, "svc_b"), 0755)
	os.MkdirAll(filepath.Join(root, ".hidden"), 0755) // should be skipped

	b := NewTreeBuilder(map[string]string{"demo": root}, []string{"demo"})
	nodes, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 root node, got %d", len(nodes))
	}
	if len(nodes[0].Children) != 2 {
		t.Errorf("expected 2 children (svc_a, svc_b), got %d", len(nodes[0].Children))
	}
	// Verify .hidden is excluded.
	var names []string
	for _, c := range nodes[0].Children {
		names = append(names, c.Name)
	}
	if contains(names, ".hidden") {
		t.Errorf(".hidden should be excluded: %v", names)
	}
}

func TestRenderTreeHTML_NoInlineHandlers(t *testing.T) {
	// After the refactor, tree rows must not have inline onclick handlers.
	// All interaction is wired via event delegation in app.js.
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "f.yaml"), []byte("x"), 0644)
	b := NewTreeBuilder(map[string]string{"demo": root}, []string{"demo"})
	nodes, _ := b.Build()
	html := string(RenderTreeHTML(nodes))
	if strings.Contains(html, "onclick") {
		t.Errorf("tree HTML must not contain inline onclick handlers:\n%s", html)
	}
	if strings.Contains(html, "loadFile(") {
		t.Errorf("tree HTML must not reference removed loadFile function")
	}
	// XSS protection: a malicious filename must be HTML-escaped.
	os.WriteFile(filepath.Join(root, "<script>.yaml"), []byte("x"), 0644)
	nodes2, _ := b.Build()
	html2 := string(RenderTreeHTML(nodes2))
	if strings.Contains(html2, "<script>") && !strings.Contains(html2, "&lt;script&gt;") {
		t.Errorf("filename with HTML chars not escaped:\n%s", html2)
	}
}

func TestFilterTree_Groups(t *testing.T) {
	nodes := []*TreeNode{
		{Name: "demo", Path: "demo", IsDir: true, Children: []*TreeNode{
			{Name: "ad", Path: "demo/ad", IsDir: true},
			{Name: "ts", Path: "demo/ts", IsDir: true},
			{Name: "ops", Path: "demo/ops", IsDir: true},
		}},
	}
	ad := &Session{Groups: []string{"ad"}}
	out := FilterTree(nodes, ad)
	if len(out) != 1 || len(out[0].Children) != 1 || out[0].Children[0].Name != "ad" {
		t.Errorf("filter should leave only ad group, got %+v", out)
	}
	// admin sees everything.
	out = FilterTree(nodes, &Session{Groups: nil})
	if len(out[0].Children) != 3 {
		t.Errorf("admin should see all groups, got %d", len(out[0].Children))
	}
}

func contains(slice []string, s string) bool {
	for _, x := range slice {
		if x == s {
			return true
		}
	}
	return false
}
