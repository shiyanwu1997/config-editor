package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrBadCredentials   = errors.New("bad credentials")
	ErrPasswordTooShort = errors.New("password too short")
	ErrStoreDisabled    = errors.New("store disabled")
)

func sha256Sum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// UserStore persists per-user password hashes on disk so passwords survive
// restarts and can be changed at runtime. The file maps username -> bcrypt
// hash. Env-configured passwords act as a seed (auto-hashed on first boot)
// and as a fallback verifier while no hash exists for the user.
type UserStore struct {
	mu    sync.RWMutex
	file  string
	users map[string]string // username -> bcrypt hash
}

const minPasswordLength = 8

func LoadUserStore(dir string) (*UserStore, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &UserStore{
		file:  filepath.Join(dir, "users.json"),
		users: make(map[string]string),
	}
	data, err := os.ReadFile(s.file)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.users); err != nil {
		return nil, err
	}
	return s, nil
}

// Seed hashes and stores the env password for a user when that user has no
// entry yet. Cheap no-op when the hash already exists.
func (s *UserStore) Seed(username, password string) error {
	if username == "" || password == "" {
		return nil
	}
	s.mu.RLock()
	_, exists := s.users[username]
	s.mu.RUnlock()
	if exists {
		return nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[username]; exists {
		return nil
	}
	s.users[username] = hash
	return s.persistLocked()
}

func (s *UserStore) Verify(username, password string) bool {
	s.mu.RLock()
	hash, ok := s.users[username]
	s.mu.RUnlock()
	if !ok {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *UserStore) Has(username string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.users[username]
	return ok
}

// UpdatePassword verifies the old password (hash compare), enforces policy,
// and persists the new hash.
func (s *UserStore) UpdatePassword(username, oldPass, newPass string) error {
	if !s.Verify(username, oldPass) {
		return ErrBadCredentials
	}
	if len(newPass) < minPasswordLength {
		return ErrPasswordTooShort
	}
	hash, err := HashPassword(newPass)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[username] = hash
	return s.persistLocked()
}

func (s *UserStore) persistLocked() error {
	if s.file == "" {
		return nil // memory-only store
	}
	data, err := json.MarshalIndent(s.users, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWrite(s.file, data, 0600)
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// UserPrefs is the per-user preference blob synced from the frontend.
type UserPrefs struct {
	Favorites []string `json:"favorites"`
	Recents   []struct {
		Path string `json:"path"`
		At   int64  `json:"at"`
	} `json:"recents"`
	Theme string `json:"theme,omitempty"`
}

type PrefsStore struct {
	mu  sync.Mutex
	dir string
}

func NewPrefsStore(dir string) (*PrefsStore, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &PrefsStore{dir: dir}, nil
}

func (p *PrefsStore) prefsFile(username string) (string, error) {
	if username == "" {
		return "", ErrBadCredentials
	}
	if p.dir == "" {
		return "", ErrStoreDisabled // memory-only store: no file backing
	}
	sum := sha256Sum(username)
	return filepath.Join(p.dir, sum[:16]+".json"), nil
}

func (p *PrefsStore) Get(username string) (UserPrefs, error) {
	if p.dir == "" {
		return UserPrefs{Favorites: []string{}}, nil
	}
	file, err := p.prefsFile(username)
	if err != nil {
		return UserPrefs{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return UserPrefs{Favorites: []string{}, Recents: nil}, nil
	}
	if err != nil {
		return UserPrefs{}, err
	}
	var prefs UserPrefs
	if err := json.Unmarshal(data, &prefs); err != nil {
		return UserPrefs{}, err
	}
	return prefs, nil
}

func (p *PrefsStore) Put(username string, prefs UserPrefs) error {
	if p.dir == "" {
		return nil // memory-only: accepted but not persisted
	}
	file, err := p.prefsFile(username)
	if err != nil {
		return err
	}
	// Bound sizes to keep the store tidy.
	if len(prefs.Favorites) > 200 {
		prefs.Favorites = prefs.Favorites[:200]
	}
	if len(prefs.Recents) > 50 {
		prefs.Recents = prefs.Recents[:50]
	}
	data, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return AtomicWrite(file, data, 0600)
}
