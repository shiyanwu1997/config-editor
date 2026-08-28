package config

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultMaxBodyBytes = 10 * 1024 * 1024
	defaultSessionTTL   = 24 * 60 * 60
)

type Config struct {
	Host      string
	Port      int
	Username  string
	Password  string
	AdPass    string
	TsPass    string
	Roots     map[string]string
	RootOrder []string
	AuditLog  string
	TLSCert   string
	TLSKey    string
	NoGit     bool
	MaxBody   int64
	DataDir   string
}

func Load() (*Config, error) {
	c := &Config{Roots: make(map[string]string)}

	flag.StringVar(&c.Host, "host", getenvStr("CONFIG_EDITOR_HOST", "127.0.0.1"), "bind host (CONFIG_EDITOR_HOST)")
	flag.IntVar(&c.Port, "port", getenvInt("CONFIG_EDITOR_PORT", 8080), "bind port (CONFIG_EDITOR_PORT)")
	flag.StringVar(&c.Username, "user", getenvStr("CONFIG_EDITOR_USER", "admin"), "admin username (CONFIG_EDITOR_USER)")
	flag.StringVar(&c.Password, "pass", getenvStr("CONFIG_EDITOR_PASS", "admin123"), "admin password (CONFIG_EDITOR_PASS)")
	flag.StringVar(&c.AdPass, "ad_pass", getenvStr("CONFIG_EDITOR_AD_PASS", ""), "password for 'ad' user (CONFIG_EDITOR_AD_PASS)")
	flag.StringVar(&c.TsPass, "ts_pass", getenvStr("CONFIG_EDITOR_TS_PASS", ""), "password for 'ts' user (CONFIG_EDITOR_TS_PASS)")
	flag.StringVar(&c.AuditLog, "audit", getenvStr("CONFIG_EDITOR_AUDIT", "audit.log"), "audit log file path, empty disables (CONFIG_EDITOR_AUDIT)")
	flag.StringVar(&c.TLSCert, "tls-cert", getenvStr("CONFIG_EDITOR_TLS_CERT", ""), "TLS cert file (CONFIG_EDITOR_TLS_CERT)")
	flag.StringVar(&c.TLSKey, "tls-key", getenvStr("CONFIG_EDITOR_TLS_KEY", ""), "TLS key file (CONFIG_EDITOR_TLS_KEY)")
	flag.BoolVar(&c.NoGit, "no-git", getenvBool("CONFIG_EDITOR_NO_GIT", false), "disable automatic git backup even if root is a repo (CONFIG_EDITOR_NO_GIT)")
	flag.Int64Var(&c.MaxBody, "max-body", getenvInt64("CONFIG_EDITOR_MAX_BODY", defaultMaxBodyBytes), "max request body size in bytes (CONFIG_EDITOR_MAX_BODY)")
	flag.StringVar(&c.DataDir, "data-dir", getenvStr("CONFIG_EDITOR_DATA_DIR", "./data"), "directory for users/sessions/prefs state (CONFIG_EDITOR_DATA_DIR)")
	flag.Parse()

	for _, arg := range flag.Args() {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) == 2 {
			c.Roots[parts[0]] = parts[1]
			c.RootOrder = append(c.RootOrder, parts[0])
		} else {
			label := filepath.Base(arg)
			c.Roots[label] = arg
			c.RootOrder = append(c.RootOrder, label)
		}
	}

	if len(c.Roots) == 0 {
		defaultRoot := os.Getenv("CONFIG_EDITOR_ROOT")
		if defaultRoot == "" {
			defaultRoot = "/opt/config/afx"
		}
		label := filepath.Base(defaultRoot)
		c.Roots[label] = defaultRoot
		c.RootOrder = append(c.RootOrder, label)
	}

	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, errors.New("tls-cert and tls-key must be provided together")
	}

	for label, path := range c.Roots {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("root %s: %w", label, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("root %s: not a directory (%s)", label, path)
		}
	}

	return c, nil
}

func (c *Config) LogSummary() {
	log.Printf("bind: %s:%d (tls=%v)", c.Host, c.Port, c.TLSCert != "")
	log.Printf("roots in order: %v", c.RootOrder)
	for _, label := range c.RootOrder {
		log.Printf("  %s -> %s", label, c.Roots[label])
	}
	log.Printf("users: admin=on ad=%v ts=%v", c.AdPass != "", c.TsPass != "")
	if c.AuditLog != "" {
		log.Printf("audit log: %s", c.AuditLog)
	} else {
		log.Printf("audit log: disabled")
	}
	log.Printf("git auto-backup: %v", !c.NoGit)
}

func getenvStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n
		}
	}
	return def
}

func getenvInt64(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		var n int64
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	return def
}
