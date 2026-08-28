package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// GitTracker auto-commits changes to a root if that root is a git repository.
// Operations are best-effort: failures are logged but do not break the
// primary file operation.
type GitTracker struct {
	mu      sync.Mutex
	roots   map[string]string // label -> root path (only git-enabled ones)
	enabled bool
}

func NewGitTracker(roots map[string]string, noGit bool) *GitTracker {
	t := &GitTracker{
		roots:   make(map[string]string),
		enabled: !noGit,
	}
	if !t.enabled {
		return t
	}
	for label, p := range roots {
		if isGitRepo(p) {
			t.roots[label] = p
			log.Printf("git auto-backup enabled for root %s (%s)", label, p)
		}
	}
	return t
}

func isGitRepo(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && info != nil
}

// Commit stages relPath ("label/sub" form) and creates a commit. Failures are
// logged but not surfaced to the caller.
func (g *GitTracker) Commit(relPath, user, action string) {
	if g == nil || !g.enabled {
		return
	}
	label, _, ok := SplitLabel(relPath)
	if !ok {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	rootPath, ok := g.roots[label]
	if !ok {
		return
	}
	sub := StripLabel(relPath)
	if err := runGit(rootPath, "add", "--", sub); err != nil {
		// File may have been deleted; stage removal explicitly.
		_ = runGit(rootPath, "add", "-A", "--", sub)
	}
	author := fmt.Sprintf("%s <%s>", sanitizeAuthorName(user), sanitizeAuthorEmail(user))
	msg := fmt.Sprintf("config-editor: %s %s by %s", action, relPath, user)
	if err := runGit(rootPath,
		"-c", "user.name=config-editor", "-c", "user.email=ce@local",
		"commit", "--author", author, "-m", msg); err != nil {
		if !strings.Contains(err.Error(), "nothing to commit") &&
			!strings.Contains(err.Error(), "no changes added to commit") {
			log.Printf("git commit failed for %s: %v", relPath, err)
		}
	}
}

var errGitFailed = errors.New("git command failed")

func runGit(dir string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", errGitFailed, strings.TrimSpace(string(out)))
	}
	return nil
}

func sanitizeAuthorName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '>' || r == '<' || r == '"' {
			return '_'
		}
		return r
	}, s)
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" {
		s = "config-editor"
	}
	return s
}

func sanitizeAuthorEmail(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '>' || r == '<' || r == '"' || r == ' ' {
			return '_'
		}
		return r
	}, s)
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" {
		s = "user"
	}
	return s + "@config-editor.local"
}
