package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type SearchOptions struct {
	Query        string
	Regex        bool
	CaseSensitive bool
	FileGlob     string
}

type SearchMatch struct {
	Line    int    `json:"line"`
	Content string `json:"content"`
}

type SearchResult struct {
	Path    string        `json:"path"`
	Matches []SearchMatch `json:"matches"`
}

type FileCollector struct {
	roots     map[string]string
	rootOrder []string

	mu          sync.Mutex
	cachedFiles []string
	cachedAt    map[string]time.Time
}

func NewFileCollector(roots map[string]string, order []string) *FileCollector {
	return &FileCollector{
		roots:       roots,
		rootOrder:   order,
		cachedAt:    make(map[string]time.Time),
	}
}

func (c *FileCollector) Collect() ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Invalidate cache if any root mtime changed.
	changed := false
	for _, label := range c.rootOrder {
		rootPath := c.roots[label]
		info, err := os.Stat(rootPath)
		if err != nil {
			continue
		}
		if prev, ok := c.cachedAt[label]; !ok || !info.ModTime().Equal(prev) {
			changed = true
			c.cachedAt[label] = info.ModTime()
		}
	}
	if !changed && c.cachedFiles != nil {
		return c.cachedFiles, nil
	}

	var files []string
	for _, label := range c.rootOrder {
		rootPath := c.roots[label]
		err := filepath.WalkDir(rootPath, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			rel, _ := filepath.Rel(rootPath, path)
			files = append(files, label+"/"+rel)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	c.cachedFiles = files
	return files, nil
}

func FilterFiles(files []string, sess *Session) []string {
	if sess == nil || sess.Groups == nil {
		return files
	}
	var out []string
	for _, f := range files {
		if CheckGroupAccess(sess, f) {
			out = append(out, f)
		}
	}
	return out
}

func BuildMatcher(opts SearchOptions) (func(string) bool, error) {
	q := opts.Query
	if !opts.CaseSensitive {
		q = strings.ToLower(q)
	}
	if opts.Regex {
		re, err := compileSearchRegex(opts.Query, opts.CaseSensitive)
		if err != nil {
			return nil, err
		}
		return func(line string) bool { return re.MatchString(line) }, nil
	}
	return func(line string) bool {
		l := line
		if !opts.CaseSensitive {
			l = strings.ToLower(l)
		}
		return strings.Contains(l, q)
	}, nil
}

func fileMatchesGlob(relPath, glob string) bool {
	if glob == "" {
		return true
	}
	base := relPath
	if idx := strings.LastIndex(relPath, "/"); idx >= 0 {
		base = relPath[idx+1:]
	}
	matched, err := filepath.Match(glob, base)
	if err != nil {
		return false
	}
	return matched
}
