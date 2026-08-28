package app

import (
	"testing"
	"time"
)

func TestSessionStore_CreateGetDelete(t *testing.T) {
	s := NewSessionStore()
	token, csrf := s.Create("alice", nil)
	if token == "" || csrf == "" {
		t.Fatal("empty token or csrf")
	}
	sess := s.Get(token)
	if sess == nil {
		t.Fatal("session not found")
	}
	if sess.Username != "alice" {
		t.Errorf("username = %q", sess.Username)
	}
	if sess.CSRFToken != csrf {
		t.Errorf("csrf mismatch")
	}
	s.Delete(token)
	if s.Get(token) != nil {
		t.Error("session still present after delete")
	}
}

func TestSessionStore_Expiry(t *testing.T) {
	s := NewSessionStore()
	// Manually expire a session.
	token, _ := s.Create("bob", nil)
	s.mu.Lock()
	s.sessions[token].CreatedAt = time.Now().Add(-25 * time.Hour)
	s.mu.Unlock()
	if s.Get(token) != nil {
		t.Error("expired session returned non-nil")
	}
}

func TestLoginLimiter_IPThrottle(t *testing.T) {
	l := NewLoginLimiter()
	// First N attempts allowed.
	allowed := 0
	for i := 0; i < loginRateLimit; i++ {
		if l.AllowIP("1.2.3.4") {
			allowed++
		}
	}
	if allowed != loginRateLimit {
		t.Errorf("expected %d allowed in burst, got %d", loginRateLimit, allowed)
	}
	// Next call should be denied.
	if l.AllowIP("1.2.3.4") {
		t.Error("expected next call to be throttled")
	}
	// Different IP still allowed.
	if !l.AllowIP("5.6.7.8") {
		t.Error("different IP should not be throttled")
	}
}

func TestLoginLimiter_UserFreeze(t *testing.T) {
	l := NewLoginLimiter()
	for i := 0; i < userFreezeThreshold; i++ {
		l.RecordFailure("alice")
	}
	if !l.IsFrozen("alice") {
		t.Error("alice should be frozen")
	}
	if l.IsFrozen("bob") {
		t.Error("bob should not be frozen")
	}
	l.RecordSuccess("alice")
	if l.IsFrozen("alice") {
		t.Error("alice should be unfrozen after success")
	}
}

func TestConstantTimeEq(t *testing.T) {
	if !constantTimeEq("abc", "abc") {
		t.Error("equal strings should match")
	}
	if constantTimeEq("abc", "abd") {
		t.Error("different strings should not match")
	}
	if constantTimeEq("", "") {
		// Empty == empty is technically true.
	}
	if constantTimeEq("abc", "abcd") {
		t.Error("different length should not match")
	}
}
