package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrAccessDenied = errors.New("access denied")
	ErrNotFound     = errors.New("not found")
)

type PathResolver struct {
	roots        map[string]string
	resolvedRoot map[string]string
}

func NewPathResolver(roots map[string]string) (*PathResolver, error) {
	pr := &PathResolver{
		roots:        roots,
		resolvedRoot: make(map[string]string, len(roots)),
	}
	for label, p := range roots {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("resolve root %s: %w", label, err)
		}
		evaled, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("eval symlinks for root %s: %w", label, err)
		}
		pr.resolvedRoot[label] = evaled
	}
	return pr, nil
}

func (pr *PathResolver) Labels() []string {
	out := make([]string, 0, len(pr.resolvedRoot))
	for k := range pr.resolvedRoot {
		out = append(out, k)
	}
	return out
}

// HasLabel reports whether the given label is one of the configured roots.
func (pr *PathResolver) HasLabel(label string) bool {
	_, ok := pr.resolvedRoot[label]
	return ok
}

// RootPath returns the absolute path of the root when relPath is exactly a
// root label ("demo"), or "" otherwise.
func (pr *PathResolver) RootPath(relPath string) string {
	if strings.Contains(relPath, "/") {
		return ""
	}
	root, ok := pr.resolvedRoot[relPath]
	if !ok {
		return ""
	}
	return root
}

// SplitLabel returns (label, sub, ok).
func SplitLabel(relPath string) (label, sub string, ok bool) {
	idx := strings.Index(relPath, "/")
	if idx < 0 {
		return relPath, "", false
	}
	return relPath[:idx], relPath[idx+1:], true
}

// StripLabel removes the leading "<label>/" prefix. If no slash is present,
// returns the input unchanged.
func StripLabel(relPath string) string {
	idx := strings.Index(relPath, "/")
	if idx < 0 {
		return relPath
	}
	return relPath[idx+1:]
}

// Resolve returns the absolute filesystem path for relPath and verifies that
// the target (after symlink resolution) stays under the matching root. Works
// for both existing and non-existing targets (the latter is needed for
// new-file / rename flows): for non-existing targets, walks up to the first
// existing ancestor, evaluates that, and verifies it stays under root.
func (pr *PathResolver) Resolve(relPath string) (full string, err error) {
	if strings.ContainsRune(relPath, 0) {
		return "", ErrAccessDenied
	}
	label, sub, ok := SplitLabel(relPath)
	if !ok {
		return "", ErrAccessDenied
	}
	root, ok := pr.resolvedRoot[label]
	if !ok {
		return "", ErrAccessDenied
	}
	if filepath.IsAbs(sub) {
		return "", ErrAccessDenied
	}
	joined := filepath.Join(root, sub)

	// Try full eval first (existing file).
	if evaled, err := filepath.EvalSymlinks(joined); err == nil {
		if !underRoot(evaled, root) {
			return "", ErrAccessDenied
		}
		return evaled, nil
	}

	// Non-existing target: walk up to first existing ancestor and verify it
	// is safely under root. If we reach the root itself, return root + tail
	// (all components are new, which is the new-file-in-new-subdir case).
	cur := joined
	tail := ""
	for {
		evaled, err := filepath.EvalSymlinks(cur)
		if err == nil {
			if !underRoot(evaled, root) {
				return "", ErrAccessDenied
			}
			if tail == "" {
				return evaled, nil
			}
			return filepath.Join(evaled, tail), nil
		}
		if cur == root || !strings.HasPrefix(cur, root+string(filepath.Separator)) {
			// Walked past root without finding an existing ancestor.
			return "", ErrAccessDenied
		}
		// Move one level up, prepending the descended segment to tail.
		base := filepath.Base(cur)
		if tail == "" {
			tail = base
		} else {
			tail = filepath.Join(base, tail)
		}
		cur = filepath.Dir(cur)
		// If cur is now the root, the next iteration will eval root and
		// succeed (root exists by construction).
	}
}

func underRoot(target, root string) bool {
	if target == root {
		return true
	}
	return strings.HasPrefix(target, root+string(filepath.Separator))
}

// CheckGroupAccess returns true if the session may access relPath. Admin
// sessions (Groups == nil) see everything.
func CheckGroupAccess(sess *Session, relPath string) bool {
	if sess == nil || sess.Groups == nil {
		return true
	}
	sub := StripLabel(relPath)
	for _, g := range sess.Groups {
		if sub == g || strings.HasPrefix(sub, g+"/") {
			return true
		}
	}
	return false
}

// AtomicWrite writes data to a temp file in the same directory, fsyncs, then
// renames over the target. mode is applied to the final file.
func AtomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".cfgedit-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
