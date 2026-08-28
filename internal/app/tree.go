package app

import (
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type TreeNode struct {
	Name     string
	Path     string
	IsDir    bool
	Children []*TreeNode
}

type TreeBuilder struct {
	roots     map[string]string
	rootOrder []string
}

func NewTreeBuilder(roots map[string]string, order []string) *TreeBuilder {
	return &TreeBuilder{roots: roots, rootOrder: order}
}

func (b *TreeBuilder) Build() ([]*TreeNode, error) {
	var nodes []*TreeNode
	for _, label := range b.rootOrder {
		rootPath, ok := b.roots[label]
		if !ok {
			continue
		}
		entries, err := os.ReadDir(rootPath)
		if err != nil {
			continue
		}
		node := &TreeNode{Name: label, Path: label, IsDir: true}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			child := &TreeNode{Name: e.Name(), Path: label + "/" + e.Name(), IsDir: true}
			walkDir(filepath.Join(rootPath, e.Name()), child, child.Path)
			node.Children = append(node.Children, child)
		}
		sort.Slice(node.Children, func(i, j int) bool { return node.Children[i].Name < node.Children[j].Name })
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func walkDir(fullPath string, parent *TreeNode, relPath string) {
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return
	}
	var dirs, files []fs.DirEntry
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, e)
		} else {
			files = append(files, e)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
	sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })

	for _, d := range dirs {
		childRel := relPath + "/" + d.Name()
		child := &TreeNode{Name: d.Name(), Path: childRel, IsDir: true}
		parent.Children = append(parent.Children, child)
		walkDir(filepath.Join(fullPath, d.Name()), child, childRel)
	}
	for _, f := range files {
		childRel := relPath + "/" + f.Name()
		parent.Children = append(parent.Children, &TreeNode{Name: f.Name(), Path: childRel, IsDir: false})
	}
}

func FilterTree(nodes []*TreeNode, sess *Session) []*TreeNode {
	if sess == nil || sess.Groups == nil {
		return nodes
	}
	var out []*TreeNode
	for _, n := range nodes {
		var matching []*TreeNode
		for _, child := range n.Children {
			for _, g := range sess.Groups {
				if child.Name == g {
					matching = append(matching, child)
					break
				}
			}
		}
		if len(matching) > 0 {
			clone := *n
			clone.Children = matching
			out = append(out, &clone)
		}
	}
	return out
}

func RenderTreeHTML(nodes []*TreeNode) template.HTML {
	return buildTreeHTML(nodes, nil)
}

func buildTreeHTML(nodes []*TreeNode, prefix []bool) template.HTML {
	var b strings.Builder
	for i, n := range nodes {
		isLast := i == len(nodes)-1
		var lines strings.Builder
		for _, show := range prefix {
			if show {
				lines.WriteString("│  ")
			} else {
				lines.WriteString("   ")
			}
		}
		if isLast {
			lines.WriteString("└─ ")
		} else {
			lines.WriteString("├─ ")
		}
		if n.IsDir {
			if len(n.Children) > 0 {
				b.WriteString(fmt.Sprintf(
					`<div class="tree-row dir" data-path="%s"><span class="tree-lines">%s</span><span class="tree-icon">▸</span><span class="tree-name">%s</span></div>`,
					template.HTMLEscapeString(n.Path), template.HTMLEscapeString(lines.String()), template.HTMLEscapeString(n.Name)))
				b.WriteString(`<div class="tree-children">`)
				newPrefix := append(prefix, !isLast)
				b.WriteString(string(buildTreeHTML(n.Children, newPrefix)))
				b.WriteString(`</div>`)
			} else {
				b.WriteString(fmt.Sprintf(
					`<div class="tree-row dir empty" data-path="%s"><span class="tree-lines">%s</span><span class="tree-icon">·</span><span class="tree-name">%s</span></div>`,
					template.HTMLEscapeString(n.Path), template.HTMLEscapeString(lines.String()), template.HTMLEscapeString(n.Name)))
			}
		} else {
			b.WriteString(fmt.Sprintf(
				`<div class="tree-row file" data-path="%s"><span class="tree-lines">%s</span><span class="tree-icon">📄</span><span class="tree-name">%s</span></div>`,
				template.HTMLEscapeString(n.Path), template.HTMLEscapeString(lines.String()), template.HTMLEscapeString(n.Name)))
		}
	}
	return template.HTML(b.String())
}
