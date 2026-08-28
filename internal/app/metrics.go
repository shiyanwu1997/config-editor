package app

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

type Metrics struct {
	mu               sync.Mutex
	requestCounters  map[string]*atomic.Int64
	opsCounters      map[string]*atomic.Int64
	auditWrites      atomic.Int64
	gitCommits       atomic.Int64
	gitFailures      atomic.Int64
	loginsSuccess    atomic.Int64
	loginsFailure    atomic.Int64
	csrfRejected     atomic.Int64
	rateLimitHits    atomic.Int64
	bodyLimitHits    atomic.Int64
}

func NewMetrics() *Metrics {
	return &Metrics{
		requestCounters: make(map[string]*atomic.Int64),
		opsCounters:     make(map[string]*atomic.Int64),
	}
}

func (m *Metrics) Request(route string) {
	m.mu.Lock()
	c, ok := m.requestCounters[route]
	if !ok {
		c = &atomic.Int64{}
		m.requestCounters[route] = c
	}
	m.mu.Unlock()
	c.Add(1)
}

func (m *Metrics) Op(name string) {
	m.mu.Lock()
	c, ok := m.opsCounters[name]
	if !ok {
		c = &atomic.Int64{}
		m.opsCounters[name] = c
	}
	m.mu.Unlock()
	c.Add(1)
}

func (m *Metrics) Render() string {
	var b strings.Builder
	b.WriteString("# HELP config_editor_requests_total Total HTTP requests per route.\n")
	b.WriteString("# TYPE config_editor_requests_total counter\n")
	m.mu.Lock()
	for route, c := range m.requestCounters {
		fmt.Fprintf(&b, "config_editor_requests_total{route=%q} %d\n", route, c.Load())
	}
	b.WriteString("# HELP config_editor_ops_total Total file operations per kind.\n")
	b.WriteString("# TYPE config_editor_ops_total counter\n")
	for op, c := range m.opsCounters {
		fmt.Fprintf(&b, "config_editor_ops_total{op=%q} %d\n", op, c.Load())
	}
	m.mu.Unlock()

	fmt.Fprintf(&b, "# HELP config_editor_audit_writes_total Total audit entries written.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_audit_writes_total counter\n")
	fmt.Fprintf(&b, "config_editor_audit_writes_total %d\n", m.auditWrites.Load())

	fmt.Fprintf(&b, "# HELP config_editor_git_commits_total Total successful git auto-commits.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_git_commits_total counter\n")
	fmt.Fprintf(&b, "config_editor_git_commits_total %d\n", m.gitCommits.Load())

	fmt.Fprintf(&b, "# HELP config_editor_git_failures_total Total failed git auto-commits.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_git_failures_total counter\n")
	fmt.Fprintf(&b, "config_editor_git_failures_total %d\n", m.gitFailures.Load())

	fmt.Fprintf(&b, "# HELP config_editor_logins_total Total login attempts by outcome.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_logins_total counter\n")
	fmt.Fprintf(&b, "config_editor_logins_total{outcome=\"success\"} %d\n", m.loginsSuccess.Load())
	fmt.Fprintf(&b, "config_editor_logins_total{outcome=\"failure\"} %d\n", m.loginsFailure.Load())

	fmt.Fprintf(&b, "# HELP config_editor_csrf_rejected_total Total CSRF-rejected requests.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_csrf_rejected_total counter\n")
	fmt.Fprintf(&b, "config_editor_csrf_rejected_total %d\n", m.csrfRejected.Load())

	fmt.Fprintf(&b, "# HELP config_editor_ratelimit_hits_total Total requests blocked by rate limiter.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_ratelimit_hits_total counter\n")
	fmt.Fprintf(&b, "config_editor_ratelimit_hits_total %d\n", m.rateLimitHits.Load())

	fmt.Fprintf(&b, "# HELP config_editor_bodylimit_hits_total Total requests rejected for exceeding body limit.\n")
	fmt.Fprintf(&b, "# TYPE config_editor_bodylimit_hits_total counter\n")
	fmt.Fprintf(&b, "config_editor_bodylimit_hits_total %d\n", m.bodyLimitHits.Load())

	return b.String()
}
