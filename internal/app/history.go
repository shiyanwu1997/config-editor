package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxHistoryVersions = 100

var ErrVersionNotFound = errors.New("version not found")

// FileVersion is an immutable snapshot of one managed configuration file.
// Snapshots live in a hidden directory under the matching root, so they stay
// with the configuration set without appearing in the editor's file tree.
type FileVersion struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Action    string    `json:"action"`
	User      string    `json:"user"`
	CreatedAt time.Time `json:"created_at"`
	Size      int       `json:"size"`
	Checksum  string    `json:"checksum"`
	Note      string    `json:"note,omitempty"`
	Content   string    `json:"content,omitempty"`
}

type HistoryStore struct {
	mu    sync.Mutex
	roots map[string]string
}

func NewHistoryStore(roots map[string]string) *HistoryStore {
	copyRoots := make(map[string]string, len(roots))
	for label, root := range roots {
		copyRoots[label] = root
	}
	return &HistoryStore{roots: copyRoots}
}

func (s *HistoryStore) Capture(relPath string, content []byte, user, action string, notes ...string) (FileVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dir, err := s.versionDir(relPath)
	if err != nil {
		return FileVersion{}, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return FileVersion{}, fmt.Errorf("create history directory: %w", err)
	}
	now := time.Now().UTC()
	id := strconv.FormatInt(now.UnixNano(), 10)
	sum := sha256.Sum256(content)
	note := ""
	if len(notes) > 0 {
		note = strings.TrimSpace(notes[0])
	}
	v := FileVersion{
		ID: id, Path: relPath, Action: action, User: user, CreatedAt: now,
		Size: len(content), Checksum: hex.EncodeToString(sum[:8]), Note: note, Content: string(content),
	}
	data, err := json.Marshal(v)
	if err != nil {
		return FileVersion{}, err
	}
	if err := AtomicWrite(filepath.Join(dir, id+".json"), data, 0600); err != nil {
		return FileVersion{}, fmt.Errorf("write history snapshot: %w", err)
	}
	if err := pruneHistory(dir, maxHistoryVersions); err != nil {
		return FileVersion{}, err
	}
	return v, nil
}

func (s *HistoryStore) List(relPath string) ([]FileVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.versionDir(relPath)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []FileVersion{}, nil
	}
	if err != nil {
		return nil, err
	}
	versions := make([]FileVersion, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		v, err := readVersion(filepath.Join(dir, entry.Name()))
		if err != nil || v.Path != relPath {
			continue
		}
		v.Content = ""
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].CreatedAt.After(versions[j].CreatedAt) })
	return versions, nil
}

func (s *HistoryStore) Get(relPath, id string) (FileVersion, error) {
	if id == "" || strings.ContainsAny(id, `/\\`) {
		return FileVersion{}, ErrVersionNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.versionDir(relPath)
	if err != nil {
		return FileVersion{}, err
	}
	v, err := readVersion(filepath.Join(dir, id+".json"))
	if os.IsNotExist(err) {
		return FileVersion{}, ErrVersionNotFound
	}
	if err != nil {
		return FileVersion{}, err
	}
	if v.Path != relPath {
		return FileVersion{}, ErrVersionNotFound
	}
	return v, nil
}

func (s *HistoryStore) versionDir(relPath string) (string, error) {
	label, _, ok := SplitLabel(relPath)
	if !ok {
		return "", ErrAccessDenied
	}
	root, ok := s.roots[label]
	if !ok {
		return "", ErrAccessDenied
	}
	sum := sha256.Sum256([]byte(relPath))
	return filepath.Join(root, ".config-editor-history", hex.EncodeToString(sum[:])), nil
}

func readVersion(path string) (FileVersion, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FileVersion{}, err
	}
	var v FileVersion
	if err := json.Unmarshal(data, &v); err != nil {
		return FileVersion{}, err
	}
	return v, nil
}

func pruneHistory(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}
