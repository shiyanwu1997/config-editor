package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DraftStore holds one in-progress draft per managed file so edits survive
// browser crashes and accidental closes. Drafts live in a hidden directory
// under the matching root, mirroring HistoryStore's layout.
type Draft struct {
	Path      string    `json:"path"`
	User      string    `json:"user"`
	Content   string    `json:"content"`
	UpdatedAt time.Time `json:"updated_at"`
}

var ErrNoDraft = errors.New("no draft")

const (
	draftTTL        = 7 * 24 * time.Hour
	draftCleanupTick = 1 * time.Hour
)

type DraftStore struct {
	mu    sync.Mutex
	roots map[string]string
}

func NewDraftStore(roots map[string]string) *DraftStore {
	copyRoots := make(map[string]string, len(roots))
	for label, root := range roots {
		copyRoots[label] = root
	}
	return &DraftStore{roots: copyRoots}
}

func (s *DraftStore) Save(relPath, user, content string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := s.draftFile(relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	d := Draft{Path: relPath, User: user, Content: content, UpdatedAt: time.Now().UTC()}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return AtomicWrite(file, data, 0600)
}

func (s *DraftStore) Get(relPath string) (Draft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := s.draftFile(relPath)
	if err != nil {
		return Draft{}, false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Draft{}, false
	}
	var d Draft
	if json.Unmarshal(data, &d) != nil || d.Path != relPath {
		return Draft{}, false
	}
	if time.Since(d.UpdatedAt) > draftTTL {
		_ = os.Remove(file)
		return Draft{}, false
	}
	return d, true
}

func (s *DraftStore) Clear(relPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := s.draftFile(relPath)
	if err != nil {
		return
	}
	_ = os.Remove(file)
}

// CleanupLoop removes drafts older than the TTL. Runs until ctx is done.
func (s *DraftStore) CleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(draftCleanupTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cleanupOnce(time.Now())
		}
	}
}

func (s *DraftStore) cleanupOnce(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, root := range s.roots {
		dir := filepath.Join(root, ".config-editor-drafts")
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			data, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			var d Draft
			if json.Unmarshal(data, &d) != nil || now.Sub(d.UpdatedAt) > draftTTL {
				_ = os.Remove(full)
			}
		}
	}
}

func (s *DraftStore) draftFile(relPath string) (string, error) {
	label, _, ok := SplitLabel(relPath)
	if !ok {
		return "", ErrAccessDenied
	}
	root, ok := s.roots[label]
	if !ok {
		return "", ErrAccessDenied
	}
	sum := sha256.Sum256([]byte(relPath))
	return filepath.Join(root, ".config-editor-drafts", hex.EncodeToString(sum[:16])+".json"), nil
}
