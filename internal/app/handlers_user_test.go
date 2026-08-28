package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"config-editor/internal/config"
)

func TestUserPasswordChange(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.Routes()
	sess, csrf := loginTestSession(t, h)

	// Wrong old password.
	rec := apiReq(t, h, http.MethodPost, "/api/user/password",
		map[string]string{"old": "wrong", "new": "newpass123"}, sess, csrf)
	mustStatus(t, rec, http.StatusUnauthorized, "wrong old password")

	// Too-short new password.
	rec = apiReq(t, h, http.MethodPost, "/api/user/password",
		map[string]string{"old": "admin123", "new": "short"}, sess, csrf)
	mustStatus(t, rec, http.StatusBadRequest, "short password")

	// Successful change.
	rec = apiReq(t, h, http.MethodPost, "/api/user/password",
		map[string]string{"old": "admin123", "new": "newpass123"}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "change password")

	// Current session survives.
	rec = apiReq(t, h, http.MethodGet, "/api/tree", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "current session still valid")

	// New password logs in; old one is rejected.
	form := strings.NewReader("username=admin&password=newpass123")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusFound {
		t.Fatalf("login with new password failed: %d", rec2.Code)
	}
	form = strings.NewReader("username=admin&password=admin123")
	req = httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req)
	if rec3.Code == http.StatusFound && !strings.Contains(rec3.Body.String(), "Invalid") {
		// renderLogin re-renders with 200 on failure; a 302 means success.
		t.Fatalf("old password still accepted: %d", rec3.Code)
	}
}

func TestUserPasswordChangeRevokesOtherSessions(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.Routes()
	sess1, csrf1 := loginTestSession(t, h)
	sess2, _ := loginTestSession(t, h)

	rec := apiReq(t, h, http.MethodPost, "/api/user/password",
		map[string]string{"old": "admin123", "new": "newpass123"}, sess1, csrf1)
	mustStatus(t, rec, http.StatusOK, "change from session1")

	// session2 must now be rejected (revoked), session1 still valid.
	rec = apiReq(t, h, http.MethodGet, "/api/tree", nil, sess2, csrf1)
	mustStatus(t, rec, http.StatusUnauthorized, "other session revoked")
	rec = apiReq(t, h, http.MethodGet, "/api/tree", nil, sess1, csrf1)
	mustStatus(t, rec, http.StatusOK, "current session kept")
}

func TestUserPrefsSync(t *testing.T) {
	// Prefs persistence needs a real DataDir.
	root := t.TempDir()
	dataDir := t.TempDir()
	cfg := &config.Config{
		Username: "admin", Password: "admin123",
		Roots: map[string]string{"demo": root}, RootOrder: []string{"demo"},
		AuditLog: filepath.Join(t.TempDir(), "audit.log"),
		NoGit:    true, MaxBody: 1 << 20, DataDir: dataDir,
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := a.Routes()
	sess, csrf := loginTestSession(t, h)

	rec := apiReq(t, h, http.MethodPut, "/api/user/prefs",
		UserPrefs{Favorites: []string{"demo/a.yaml", "demo/b.yaml"}}, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "put prefs")

	rec = apiReq(t, h, http.MethodGet, "/api/user/prefs", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "get prefs")
	var prefs UserPrefs
	readBodyJSON(t, rec, &prefs)
	if len(prefs.Favorites) != 2 || prefs.Favorites[0] != "demo/a.yaml" {
		t.Fatalf("prefs roundtrip failed: %+v", prefs)
	}
}

func TestSessionPersistenceAcrossRestart(t *testing.T) {
	dataDir := t.TempDir()
	root := t.TempDir()
	mkCfg := func() *config.Config {
		return &config.Config{
			Username: "admin", Password: "admin123",
			Roots: map[string]string{"demo": root}, RootOrder: []string{"demo"},
			AuditLog: filepath.Join(t.TempDir(), "audit.log"),
			NoGit:    true, MaxBody: 1 << 20,
			DataDir: dataDir,
		}
	}

	a1, err := New(mkCfg())
	if err != nil {
		t.Fatal(err)
	}
	h1 := a1.Routes()
	sess, csrf := loginTestSession(t, h1)

	// Simulate restart: brand-new App from the same data dir.
	a2, err := New(mkCfg())
	if err != nil {
		t.Fatal(err)
	}
	h2 := a2.Routes()
	rec := apiReq(t, h2, http.MethodGet, "/api/tree", nil, sess, csrf)
	mustStatus(t, rec, http.StatusOK, "session survives restart")
}

func TestUserStoreBcrypt(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadUserStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Seed("admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	if !s.Verify("admin", "admin123") {
		t.Fatal("verify with correct password failed")
	}
	if s.Verify("admin", "wrong") {
		t.Fatal("verify with wrong password succeeded")
	}
	// File must exist and not contain the plaintext password.
	data, err := os.ReadFile(filepath.Join(dir, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "admin123") {
		t.Fatal("plaintext password leaked into users.json")
	}
	// Seed again with different password must NOT overwrite.
	if err := s.Seed("admin", "other"); err != nil {
		t.Fatal(err)
	}
	if !s.Verify("admin", "admin123") {
		t.Fatal("re-seed overwrote existing hash")
	}
}
