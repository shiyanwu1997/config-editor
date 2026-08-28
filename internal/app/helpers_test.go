package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"config-editor/internal/config"
)

// newTestApp builds an App wired with a temp root and no git/audit side
// effects. Serves as the shared fixture for HTTP-level handler tests.
func newTestApp(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	cfg := &config.Config{
		Host:     "127.0.0.1",
		Port:     0,
		Username: "admin",
		Password: "admin123",
		Roots:    map[string]string{"demo": root},
		RootOrder: []string{"demo"},
		AuditLog: filepath.Join(t.TempDir(), "audit.log"),
		NoGit:    true,
		MaxBody:  10 * 1024 * 1024,
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	return a, root
}

// loginTestSession performs a form login and returns the session cookie and
// CSRF token pair for authenticated requests.
func loginTestSession(t *testing.T, h http.Handler) (sessionCookie, csrfToken string) {
	t.Helper()
	form := strings.NewReader("username=admin&password=admin123")
	req := httptest.NewRequest(http.MethodPost, "/login", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("login failed: status %d body %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session" {
			sessionCookie = c.Value
		}
		if c.Name == "csrf" {
			csrfToken = c.Value
		}
	}
	if sessionCookie == "" || csrfToken == "" {
		t.Fatal("login did not set session/csrf cookies")
	}
	return sessionCookie, csrfToken
}

// apiReq issues a request with auth cookie and CSRF header on writes.
func apiReq(t *testing.T, h http.Handler, method, path string, body interface{}, session, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: session})
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func writeFileT(t *testing.T, root, rel, content string) string {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return full
}

func readBodyJSON(t *testing.T, rec *httptest.ResponseRecorder, v interface{}) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("invalid JSON response %q: %v", rec.Body.String(), err)
	}
}

func mustStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, context string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: status = %d, want %d (body: %s)", context, rec.Code, want, rec.Body.String())
	}
}
