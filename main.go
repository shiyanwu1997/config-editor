package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed templates/*
var templateFS embed.FS

var store = &SessionStore{sessions: make(map[string]*Session)}

type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]*Session
}

type Session struct {
	Username  string
	Groups    []string // nil = admin (full access), e.g. ["ad"] or ["ts"]
	CreatedAt time.Time
}

func (s *SessionStore) Create(username string, groups []string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	token := make([]byte, 32)
	rand.Read(token)
	key := hex.EncodeToString(token)
	s.sessions[key] = &Session{Username: username, Groups: groups, CreatedAt: time.Now()}
	return key
}

func (s *SessionStore) Get(token string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[token]
	if !ok {
		return nil
	}
	if time.Since(sess.CreatedAt) > 24*time.Hour {
		delete(s.sessions, token)
		return nil
	}
	return sess
}

func (s *SessionStore) Delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

func (s *SessionStore) Cleanup() {
	for {
		time.Sleep(1 * time.Hour)
		s.mu.Lock()
		for k, v := range s.sessions {
			if time.Since(v.CreatedAt) > 24*time.Hour {
				delete(s.sessions, k)
			}
		}
		s.mu.Unlock()
	}
}

type TreeNode struct {
	Name     string
	Path     string
	IsDir    bool
	Children []*TreeNode
}

func buildTree(root string) ([]*TreeNode, error) {
	var projects []*TreeNode

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		node := &TreeNode{
			Name:  e.Name(),
			Path:  e.Name(),
			IsDir: true,
		}
		walkDir(filepath.Join(root, e.Name()), node, e.Name())
		projects = append(projects, node)
	}

	sort.Slice(projects, func(i, j int) bool { return projects[i].Name < projects[j].Name })
	return projects, nil
}

func walkDir(fullPath string, parent *TreeNode, relPath string) {
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return
	}

	var dirs, files []fs.DirEntry
	for _, e := range entries {
		// Skip VCS/metadata dirs but show dotfiles like .env
		if e.IsDir() && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, e)
		} else {
			files = append(files, e)
		}
	}

	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
	sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })

	for _, d := range dirs {
		childRel := relPath + "/" + d.Name()
		child := &TreeNode{Name: d.Name(), Path: childRel, IsDir: true}
		parent.Children = append(parent.Children, child)
		walkDir(filepath.Join(fullPath, d.Name()), child, childRel)
	}

	for _, f := range files {
		childRel := relPath + "/" + f.Name()
		parent.Children = append(parent.Children, &TreeNode{
			Name:  f.Name(),
			Path:  childRel,
			IsDir: false,
		})
	}
}

func treeHTML(nodes []*TreeNode) template.HTML {
	return buildTreeHTML(nodes, nil)
}

func buildTreeHTML(nodes []*TreeNode, prefix []bool) template.HTML {
	var b strings.Builder
	for i, n := range nodes {
		isLast := i == len(nodes)-1

		var lines strings.Builder
		for _, show := range prefix {
			if show {
				lines.WriteString("│  ")
			} else {
				lines.WriteString("   ")
			}
		}
		if isLast {
			lines.WriteString("└─ ")
		} else {
			lines.WriteString("├─ ")
		}

		if n.IsDir {
			if len(n.Children) > 0 {
				b.WriteString(fmt.Sprintf(
					`<div class="tree-row dir" data-path="%s" onclick="toggleDir(this)"><span class="tree-lines">%s</span><span class="tree-icon">▸</span>%s</div>`,
					template.HTMLEscapeString(n.Path), template.HTMLEscapeString(lines.String()), template.HTMLEscapeString(n.Name)))
				b.WriteString(`<div class="tree-children">`)
				newPrefix := append(prefix, !isLast)
				b.WriteString(string(buildTreeHTML(n.Children, newPrefix)))
				b.WriteString(`</div>`)
			} else {
				b.WriteString(fmt.Sprintf(
					`<div class="tree-row dir empty" data-path="%s"><span class="tree-lines">%s</span><span class="tree-icon">·</span>%s</div>`,
					template.HTMLEscapeString(n.Path), template.HTMLEscapeString(lines.String()), template.HTMLEscapeString(n.Name)))
			}
		} else {
			b.WriteString(fmt.Sprintf(
				`<div class="tree-row file" data-path="%s" onclick="loadFile(this,'%s')"><span class="tree-lines">%s</span><span class="tree-icon">📄</span>%s</div>`,
				template.HTMLEscapeString(n.Path), template.HTMLEscapeString(n.Path), template.HTMLEscapeString(lines.String()), template.HTMLEscapeString(n.Name)))
		}
	}
	return template.HTML(b.String())
}

// --- Config ---

type Config struct {
	Port     int
	Username string
	Password string
	AdPass   string
	TsPass   string
	RootDir  string
	Host     string
	AuditLog string
}

var cfg Config
var auditMu sync.Mutex

// findUser checks credentials and returns allowed groups (nil = admin/full access).
func findUser(username, password string) ([]string, bool) {
	if username == cfg.Username && password == cfg.Password {
		return nil, true // admin
	}
	if cfg.AdPass != "" && username == "ad" && password == cfg.AdPass {
		return []string{"ad"}, true
	}
	if cfg.TsPass != "" && username == "ts" && password == cfg.TsPass {
		return []string{"ts"}, true
	}
	return nil, false
}

func checkGroupAccess(sess *Session, relPath string) bool {
	if sess.Groups == nil {
		return true // admin
	}
	for _, g := range sess.Groups {
		if relPath == g || strings.HasPrefix(relPath, g+"/") {
			return true
		}
	}
	return false
}

func filterTree(nodes []*TreeNode, sess *Session) []*TreeNode {
	if sess.Groups == nil {
		return nodes
	}
	var filtered []*TreeNode
	for _, n := range nodes {
		if n.IsDir {
			for _, g := range sess.Groups {
				if n.Name == g {
					filtered = append(filtered, n)
					break
				}
			}
		}
	}
	return filtered
}

func writeAudit(entry map[string]interface{}) {
	if cfg.AuditLog == "" {
		return
	}
	entry["time"] = time.Now().Format(time.RFC3339)
	auditMu.Lock()
	defer auditMu.Unlock()
	f, err := os.OpenFile(cfg.AuditLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		log.Printf("Audit log error: %v", err)
		return
	}
	defer f.Close()
	line, _ := json.Marshal(entry)
	f.Write(append(line, '\n'))
}

// --- Auth middleware ---

func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" || strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}

		cookie, err := r.Cookie("session")
		if err != nil || store.Get(cookie.Value) == nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Handlers ---

var tmpl *template.Template

func loadTemplates() {
	var err error
	tmpl, err = template.New("").Funcs(template.FuncMap{
		"safeHTML": func(s string) template.HTML { return template.HTML(s) },
	}).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		log.Fatalf("Failed to parse templates: %v", err)
	}
}

func loginPage(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		tmpl.ExecuteTemplate(w, "login.html", map[string]interface{}{"Error": ""})
		return
	}

	if r.Method == "POST" {
		username := r.FormValue("username")
		password := r.FormValue("password")

		groups, ok := findUser(username, password)
		if ok {
			token := store.Create(username, groups)
			http.SetCookie(w, &http.Cookie{
				Name:     "session",
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				MaxAge:   86400,
			})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}

		tmpl.ExecuteTemplate(w, "login.html", map[string]interface{}{
			"Error": "Invalid username or password",
		})
		return
	}

	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
}

func logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err == nil {
		store.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   "session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

func indexPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	cookie, _ := r.Cookie("session")
	sess := store.Get(cookie.Value)

	treeNodes, err := buildTree(cfg.RootDir)
	if err != nil {
		http.Error(w, "Failed to read config directory: "+err.Error(), http.StatusInternalServerError)
		return
	}

	treeNodes = filterTree(treeNodes, sess)

	tmpl.ExecuteTemplate(w, "editor.html", map[string]interface{}{
		"Username": sess.Username,
		"TreeHTML": treeHTML(treeNodes),
	})
}

func apiTree(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie("session")
	sess := store.Get(cookie.Value)

	treeNodes, err := buildTree(cfg.RootDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	treeNodes = filterTree(treeNodes, sess)

	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(string(treeHTML(treeNodes))))
}

func apiFile(w http.ResponseWriter, r *http.Request) {
	relPath := r.URL.Query().Get("path")
	if relPath == "" {
		http.Error(w, "path parameter is required", http.StatusBadRequest)
		return
	}

	// Group access check
	sess := store.Get(getSessionToken(r))
	if sess == nil || !checkGroupAccess(sess, relPath) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	fullPath := filepath.Join(cfg.RootDir, filepath.Clean(relPath))

	// Path traversal protection
	absRoot, _ := filepath.Abs(cfg.RootDir)
	absPath, _ := filepath.Abs(fullPath)
	if !strings.HasPrefix(absPath, absRoot+string(filepath.Separator)) && absPath != absRoot {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}

	switch r.Method {
	case "GET":
		content, err := os.ReadFile(fullPath)
		if err != nil {
			http.Error(w, "failed to read file", http.StatusInternalServerError)
			return
		}
		writeAudit(map[string]interface{}{
			"user": sess.Username, "action": "read", "path": relPath,
		})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"content": string(content)})

	case "POST":
		var req struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		oldContent, _ := os.ReadFile(fullPath)
		oldLines := strings.Split(string(oldContent), "\n")
		newLines := strings.Split(req.Content, "\n")
		changed := 0
		for i := 0; i < len(oldLines) && i < len(newLines); i++ {
			if oldLines[i] != newLines[i] {
				changed++
			}
		}
		// Account for added/removed lines
		if len(oldLines) != len(newLines) {
			changed += abs(len(newLines) - len(oldLines))
		}

		if err := os.WriteFile(fullPath, []byte(req.Content), info.Mode()); err != nil {
			http.Error(w, "failed to write file: "+err.Error(), http.StatusInternalServerError)
			return
		}

		log.Printf("File saved: %s (by %s, %d lines changed)", relPath, sess.Username, changed)
		writeAudit(map[string]interface{}{
			"user": sess.Username, "action": "save", "path": relPath, "lines_changed": changed,
		})

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})

	case "DELETE":
		if err := os.Remove(fullPath); err != nil {
			http.Error(w, "failed to delete file: "+err.Error(), http.StatusInternalServerError)
			return
		}
		log.Printf("File deleted: %s (by %s)", relPath, sess.Username)
		writeAudit(map[string]interface{}{
			"user": sess.Username, "action": "delete", "path": relPath,
		})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func apiCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Source string `json:"source"`
		Dest   string `json:"dest"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Source == "" || req.Dest == "" {
		http.Error(w, "source and dest are required", http.StatusBadRequest)
		return
	}

	sess := store.Get(getSessionToken(r))
	if sess == nil || !checkGroupAccess(sess, req.Source) || !checkGroupAccess(sess, req.Dest) {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	srcFull := filepath.Join(cfg.RootDir, filepath.Clean(req.Source))
	dstFull := filepath.Join(cfg.RootDir, filepath.Clean(req.Dest))

	absRoot, _ := filepath.Abs(cfg.RootDir)
	for _, p := range []string{srcFull, dstFull} {
		absPath, _ := filepath.Abs(p)
		if !strings.HasPrefix(absPath, absRoot+string(filepath.Separator)) && absPath != absRoot {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
	}

	srcInfo, err := os.Stat(srcFull)
	if err != nil || srcInfo.IsDir() {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}

	if _, err := os.Stat(dstFull); err == nil {
		http.Error(w, "destination already exists", http.StatusConflict)
		return
	}

	content, err := os.ReadFile(srcFull)
	if err != nil {
		http.Error(w, "failed to read source", http.StatusInternalServerError)
		return
	}

	if err := os.MkdirAll(filepath.Dir(dstFull), 0755); err != nil {
		http.Error(w, "failed to create parent dir", http.StatusInternalServerError)
		return
	}

	if err := os.WriteFile(dstFull, content, srcInfo.Mode()); err != nil {
		http.Error(w, "failed to write copy: "+err.Error(), http.StatusInternalServerError)
		return
	}

	log.Printf("File copied: %s → %s (by %s)", req.Source, req.Dest, sess.Username)
	writeAudit(map[string]interface{}{
		"user": sess.Username, "action": "copy", "source": req.Source, "dest": req.Dest,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// --- Search / Replace ---

type SearchMatch struct {
	Line    int    `json:"line"`
	Content string `json:"content"`
}

type SearchResult struct {
	Path    string        `json:"path"`
	Matches []SearchMatch `json:"matches"`
}

func collectFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, rel)
		return nil
	})
	return files, err
}

func apiSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Query == "" {
		http.Error(w, "query is required", http.StatusBadRequest)
		return
	}

	sess := getSession(r)

	files, err := collectFiles(cfg.RootDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	files = filterFiles(files, sess)

	var results []SearchResult
	for _, rel := range files {
		fullPath := filepath.Join(cfg.RootDir, rel)
		content, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		lines := strings.Split(string(content), "\n")
		var matches []SearchMatch
		for i, line := range lines {
			if strings.Contains(line, req.Query) {
				matches = append(matches, SearchMatch{Line: i + 1, Content: line})
			}
		}
		if len(matches) > 0 {
			results = append(results, SearchResult{Path: rel, Matches: matches})
		}
	}

	writeAudit(map[string]interface{}{
		"user": sess.Username, "action": "search", "query": req.Query, "files_matched": len(results),
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"query":   req.Query,
		"results": results,
	})
}

func apiReplace(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query   string `json:"query"`
		Replace string `json:"replace"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Query == "" {
		http.Error(w, "query and replace are required", http.StatusBadRequest)
		return
	}

	sess := getSession(r)

	files, err := collectFiles(cfg.RootDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	files = filterFiles(files, sess)

	totalFiles := 0
	totalReplaced := 0

	for _, rel := range files {
		fullPath := filepath.Join(cfg.RootDir, rel)
		content, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		old := string(content)
		if !strings.Contains(old, req.Query) {
			continue
		}
		replaced := strings.ReplaceAll(old, req.Query, req.Replace)
		if replaced == old {
			continue
		}
		info, _ := os.Stat(fullPath)
		mode := os.FileMode(0644)
		if info != nil {
			mode = info.Mode()
		}
		if err := os.WriteFile(fullPath, []byte(replaced), mode); err != nil {
			log.Printf("Replace error %s: %v", rel, err)
			continue
		}
		totalFiles++
		totalReplaced += strings.Count(old, req.Query)
	}

	log.Printf("Replace: '%s' → '%s' in %d files (by %s)",
		req.Query, req.Replace, totalFiles, sess.Username)
	writeAudit(map[string]interface{}{
		"user": sess.Username, "action": "replace", "query": req.Query,
		"replace": req.Replace, "files_changed": totalFiles,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":       "ok",
		"filesChanged": totalFiles,
	})
}

func getSessionToken(r *http.Request) string {
	cookie, err := r.Cookie("session")
	if err != nil {
		return ""
	}
	return cookie.Value
}

func getUsername(r *http.Request) string {
	sess := store.Get(getSessionToken(r))
	if sess == nil {
		return "unknown"
	}
	return sess.Username
}

func getSession(r *http.Request) *Session {
	return store.Get(getSessionToken(r))
}

func filterFiles(files []string, sess *Session) []string {
	if sess.Groups == nil {
		return files
	}
	var out []string
	for _, f := range files {
		if checkGroupAccess(sess, f) {
			out = append(out, f)
		}
	}
	return out
}

func main() {
	flag.IntVar(&cfg.Port, "port", 8080, "server port")
	flag.StringVar(&cfg.Host, "host", "0.0.0.0", "server host")
	flag.StringVar(&cfg.Username, "user", "admin", "admin username (or CONFIG_EDITOR_USER env)")
	flag.StringVar(&cfg.Password, "pass", "admin123", "admin password (or CONFIG_EDITOR_PASS env)")
	flag.StringVar(&cfg.AdPass, "ad_pass", "", "password for 'ad' user (group-restricted)")
	flag.StringVar(&cfg.TsPass, "ts_pass", "", "password for 'ts' user (group-restricted)")
	flag.StringVar(&cfg.RootDir, "root", "/opt/config/afx", "root config directory")
	flag.StringVar(&cfg.AuditLog, "audit", "audit.log", "audit log file path (set empty to disable)")
	flag.Parse()

	if u := os.Getenv("CONFIG_EDITOR_USER"); u != "" {
		cfg.Username = u
	}
	if p := os.Getenv("CONFIG_EDITOR_PASS"); p != "" {
		cfg.Password = p
	}
	if p := os.Getenv("CONFIG_EDITOR_AD_PASS"); p != "" {
		cfg.AdPass = p
	}
	if p := os.Getenv("CONFIG_EDITOR_TS_PASS"); p != "" {
		cfg.TsPass = p
	}
	if d := os.Getenv("CONFIG_EDITOR_ROOT"); d != "" {
		cfg.RootDir = d
	}
	if a := os.Getenv("CONFIG_EDITOR_AUDIT"); a != "" {
		cfg.AuditLog = a
	}

	if info, err := os.Stat(cfg.RootDir); err != nil || !info.IsDir() {
		log.Fatalf("Root directory does not exist or is not a directory: %s", cfg.RootDir)
	}

	loadTemplates()
	go store.Cleanup()

	mux := http.NewServeMux()
	mux.HandleFunc("/login", loginPage)
	mux.HandleFunc("/logout", logout)
	mux.HandleFunc("/", indexPage)
	mux.HandleFunc("/api/tree", apiTree)
	mux.HandleFunc("/api/file", apiFile)
	mux.HandleFunc("/api/search", apiSearch)
	mux.HandleFunc("/api/replace", apiReplace)
	mux.HandleFunc("/api/copy", apiCopy)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	log.Printf("Config Editor starting on http://%s", addr)
	log.Printf("Root directory: %s", cfg.RootDir)
	log.Printf("Users: admin / ad=%v / ts=%v", cfg.AdPass != "", cfg.TsPass != "")
	if cfg.AuditLog != "" {
		log.Printf("Audit log: %s", cfg.AuditLog)
	}

	if err := http.ListenAndServe(addr, authMiddleware(mux)); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
