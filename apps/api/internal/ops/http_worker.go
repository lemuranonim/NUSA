package ops

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"sync"
	"time"
)

// NewHTTPWorker serves a separate, IAM-private Cloud Run worker. It must never
// be mounted on the player API or exposed through the frontend proxy. Cloud Run
// IAM authenticates Scheduler; this handler does not accept player commands.
// Work completes before the response so request-based CPU stays allocated.
func NewHTTPWorker(run func(context.Context) error, ready func(context.Context) error, logger *slog.Logger) http.Handler {
	var running sync.Mutex
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, status int, state string, elapsed int64) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": state, "duration_ms": elapsed})
	}
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if ready(ctx) != nil {
			write(w, http.StatusServiceUnavailable, "unavailable", 0)
			return
		}
		write(w, http.StatusOK, "ready", 0)
	})
	mux.HandleFunc("POST /run", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			write(w, http.StatusForbidden, "browser_origin_forbidden", 0)
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			write(w, http.StatusUnsupportedMediaType, "json_required", 0)
			return
		}
		// Only the fixed all-jobs invocation is supported. No command parameters,
		// identities, clock overrides, job selectors or credentials are accepted.
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		decoder := json.NewDecoder(r.Body)
		var params map[string]json.RawMessage
		if decoder.Decode(&params) != nil || params == nil || len(params) != 0 {
			write(w, http.StatusBadRequest, "empty_object_required", 0)
			return
		}
		var trailing any
		if decoder.Decode(&trailing) != io.EOF {
			write(w, http.StatusBadRequest, "empty_object_required", 0)
			return
		}
		if !running.TryLock() {
			w.Header().Set("Retry-After", "30")
			write(w, http.StatusConflict, "worker_already_running", 0)
			return
		}
		defer running.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 110*time.Second)
		defer cancel()
		start := time.Now()
		err = run(ctx)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			if logger != nil {
				logger.Error("scheduled_worker_failed", "code", "handler_failed", "duration_ms", elapsed)
			}
			// Driver/provider errors can contain connection details. Keep both the
			// response and logs bounded; inspect durable job records for recovery.
			write(w, http.StatusServiceUnavailable, "worker_failed", elapsed)
			return
		}
		if logger != nil {
			logger.Info("scheduled_worker_completed", "duration_ms", elapsed)
		}
		write(w, http.StatusOK, "completed", elapsed)
	})
	return mux
}
