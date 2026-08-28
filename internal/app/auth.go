package app

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	sessionTTL       = 24 * time.Hour
	loginCleanupTick = 1 * time.Hour

	loginRateLimit      = 10               // burst size
	loginRateInterval   = 10 * time.Second // refill window — 6 tokens/min sustained
	userFreezeThreshold = 10
	userFreezeDuration  = 15 * time.Minute
	ipLimiterRetention  = 30 * time.Minute
)

type Session struct {
	Username  string
	Groups    []string
	CSRFToken string
	CreatedAt time.Time
}

// SessionStore keeps sessions in memory and mirrors them to a JSON file so
// logged-in users survive a server restart. Sessions are keyed by random
// 256-bit tokens; the on-disk copy is rewritten on every create/delete.
type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]*Session
	file     string // empty = memory only (tests)
}

func NewSessionStore() *SessionStore {
	return &SessionStore{sessions: make(map[string]*Session)}
}

// NewPersistentSessionStore loads previous sessions (dropping expired ones)
// from dir/sessions.json.
func NewPersistentSessionStore(dir string) (*SessionStore, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &SessionStore{
		sessions: make(map[string]*Session),
		file:     filepath.Join(dir, "sessions.json"),
	}
	data, err := os.ReadFile(s.file)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var stored map[string]*Session
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, err
	}
	now := time.Now()
	for token, sess := range stored {
		if sess == nil || now.Sub(sess.CreatedAt) > sessionTTL {
			continue
		}
		s.sessions[token] = sess
	}
	return s, nil
}

func (s *SessionStore) Create(username string, groups []string) (token, csrf string) {
	tokenRaw := make([]byte, 32)
	if _, err := rand.Read(tokenRaw); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	csrfRaw := make([]byte, 32)
	if _, err := rand.Read(csrfRaw); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	token = hex.EncodeToString(tokenRaw)
	csrf = hex.EncodeToString(csrfRaw)
	s.mu.Lock()
	s.sessions[token] = &Session{
		Username:  username,
		Groups:    groups,
		CSRFToken: csrf,
		CreatedAt: time.Now(),
	}
	s.persistLocked()
	s.mu.Unlock()
	return token, csrf
}

func (s *SessionStore) Get(token string) *Session {
	if token == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[token]
	if !ok {
		return nil
	}
	if time.Since(sess.CreatedAt) > sessionTTL {
		delete(s.sessions, token)
		s.persistLocked()
		return nil
	}
	return sess
}

func (s *SessionStore) Delete(token string) {
	if token == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, token)
	s.persistLocked()
	s.mu.Unlock()
}

// DeleteAllForUser removes every session belonging to username (used after a
// password change to revoke possibly-stolen sessions).
func (s *SessionStore) DeleteAllForUser(username string, keep ...string) {
	keepSet := make(map[string]bool, len(keep))
	for _, k := range keep {
		keepSet[k] = true
	}
	s.mu.Lock()
	for token, sess := range s.sessions {
		if sess.Username == username && !keepSet[token] {
			delete(s.sessions, token)
		}
	}
	s.persistLocked()
	s.mu.Unlock()
}

func (s *SessionStore) Cleanup() {
	ticker := time.NewTicker(loginCleanupTick)
	defer ticker.Stop()
	for range ticker.C {
		s.mu.Lock()
		now := time.Now()
		changed := false
		for k, v := range s.sessions {
			if now.Sub(v.CreatedAt) > sessionTTL {
				delete(s.sessions, k)
				changed = true
			}
		}
		if changed {
			s.persistLocked()
		}
		s.mu.Unlock()
	}
}

// persistLocked writes the session map to disk. Failures are logged by the
// caller side; here we silently skip (memory stays authoritative).
func (s *SessionStore) persistLocked() {
	if s.file == "" {
		return
	}
	data, err := json.Marshal(s.sessions)
	if err != nil {
		return
	}
	_ = AtomicWrite(s.file, data, 0600)
}

func (s *SessionStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

// LoginLimiter throttles login attempts per IP and freezes usernames after
// repeated failures.
type LoginLimiter struct {
	mu       sync.Mutex
	ips      map[string]*rate.Limiter
	ipSeen   map[string]time.Time
	users    map[string]int
	frozen   map[string]time.Time
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{
		ips:    make(map[string]*rate.Limiter),
		ipSeen: make(map[string]time.Time),
		users:  make(map[string]int),
		frozen: make(map[string]time.Time),
	}
}

func (l *LoginLimiter) AllowIP(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.ips[ip]
	if !ok {
		lim = rate.NewLimiter(rate.Every(loginRateInterval), loginRateLimit)
		l.ips[ip] = lim
	}
	l.ipSeen[ip] = time.Now()
	l.gcLocked()
	return lim.Allow()
}

func (l *LoginLimiter) IsFrozen(username string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	until, ok := l.frozen[username]
	if !ok {
		return false
	}
	if time.Now().Before(until) {
		return true
	}
	delete(l.frozen, username)
	delete(l.users, username)
	return false
}

func (l *LoginLimiter) RecordFailure(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.users[username]++
	if l.users[username] >= userFreezeThreshold {
		l.frozen[username] = time.Now().Add(userFreezeDuration)
	}
}

func (l *LoginLimiter) RecordSuccess(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.users, username)
	delete(l.frozen, username)
}

func (l *LoginLimiter) gcLocked() {
	cutoff := time.Now().Add(-ipLimiterRetention)
	for ip, seen := range l.ipSeen {
		if seen.Before(cutoff) {
			delete(l.ipSeen, ip)
			delete(l.ips, ip)
		}
	}
}

// constantTimeEq compares two strings in constant time.
func constantTimeEq(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
