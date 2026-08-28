package app

import (
	"net/http"
	"strings"
)

const sessionCookieName = "session"

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.renderLogin(w, "")
	case http.MethodPost:
		a.handleLoginPost(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) renderLogin(w http.ResponseWriter, errMsg string) {
	a.tmpl.ExecuteTemplate(w, "login.html", map[string]interface{}{"Error": errMsg})
}

func (a *App) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderLogin(w, "Invalid form")
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	ip := clientIP(r)
	if !a.limits.AllowIP(ip) {
		a.metrics.rateLimitHits.Add(1)
		http.Error(w, "too many attempts, try again later", http.StatusTooManyRequests)
		return
	}
	if a.limits.IsFrozen(username) {
		a.metrics.rateLimitHits.Add(1)
		a.renderLogin(w, "this account is temporarily locked, try again later")
		return
	}

	groups, ok := a.verifyPassword(username, password)
	if !ok {
		a.metrics.loginsFailure.Add(1)
		a.limits.RecordFailure(username)
		a.audit.Write(AuditEntry{
			User:   username,
			Action: "login_failed",
			IP:     ip,
			Outcome: "denied",
		})
		a.metrics.auditWrites.Add(1)
		a.renderLogin(w, "Invalid username or password")
		return
	}

	token, csrf := a.sessions.Create(username, groups)
	a.metrics.loginsSuccess.Add(1)
	a.limits.RecordSuccess(username)
	a.audit.Write(AuditEntry{
		User:    username,
		Action:  "login",
		IP:      ip,
		Outcome: "ok",
	})
	a.metrics.auditWrites.Add(1)

	secure := isHTTPS(r)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   86400,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookie,
		Value:    csrf,
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   86400,
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		a.sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name: csrfCookie, Value: "", Path: "/", MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	sess := sessionFromCtx(r)
	if sess == nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	nodes, err := a.tree.Build()
	if err != nil {
		http.Error(w, "failed to read config directory", http.StatusInternalServerError)
		return
	}
	nodes = FilterTree(nodes, sess)
	a.tmpl.ExecuteTemplate(w, "editor.html", map[string]interface{}{
		"Username": sess.Username,
		"IsAdmin":  sess.Groups == nil,
		"TreeHTML": RenderTreeHTML(nodes),
	})
}
