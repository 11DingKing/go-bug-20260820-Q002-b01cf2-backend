package http

import (
	"net/http"
	"os"
	"path/filepath"
)

func handleHealthz(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
		})
	}
}

func handleReadyz(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		failures := []string{}
		if deps.DB != nil {
			if err := deps.DB.PingContext(ctx); err != nil {
				failures = append(failures, "database_ping: "+err.Error())
			}
		} else {
			failures = append(failures, "database_not_configured")
		}
		if deps.DataDir != "" {
			if _, err := os.Stat(deps.DataDir); err != nil {
				failures = append(failures, "data_dir_inaccessible: "+err.Error())
			} else {
				testFile := filepath.Join(deps.DataDir, ".readyz_check")
				if err := os.WriteFile(testFile, []byte("ok"), 0o644); err != nil {
					failures = append(failures, "data_dir_not_writable: "+err.Error())
				} else {
					_ = os.Remove(testFile)
				}
			}
		}
		if deps.ReadyChecker != nil {
			if err := deps.ReadyChecker.Ready(ctx); err != nil {
				failures = append(failures, "dependency_check: "+err.Error())
			}
		}
		if len(failures) > 0 {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status":   "not_ready",
				"failures": failures,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ready",
		})
	}
}
