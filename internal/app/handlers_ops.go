package app

import (
	"encoding/json"
	"net/http"
	"os"
	"runtime"

	"config-editor/internal/version"
)

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	for label, path := range a.cfg.Roots {
		if _, err := os.Stat(path); err != nil {
			a.logf("health check: root %s unreadable: %v", label, err)
			http.Error(w, "degraded", http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("ok\n"))
}

func (a *App) handleVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"version":    version.Version,
		"commit":     version.Commit,
		"build_time": version.BuildTime,
		"go_version": runtime.Version(),
	})
}

func (a *App) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	w.Write([]byte(a.metrics.Render()))
}
