package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type recoveryAccountLookup func(context.Context, string) (bool, error)
type recoveryCheckLimit func(context.Context, string, int) (bool, error)

func (a *App) recoveryCheckHandler() http.Handler {
	lookup := func(ctx context.Context, email string) (bool, error) {
		var registered bool
		err := a.Repo.Pool.QueryRow(ctx, "SELECT core.auth_email_registered($1)", email).Scan(&registered)
		return registered, err
	}
	limit := func(ctx context.Context, key string, maximum int) (bool, error) {
		sum := sha256.Sum256([]byte("recovery-check:" + key))
		var count int
		err := a.Repo.Pool.QueryRow(ctx, "INSERT INTO ops.request_limits(bucket,window_at,count) VALUES($1,$2,1) ON CONFLICT(bucket,window_at) DO UPDATE SET count=ops.request_limits.count+1 RETURNING count", hex.EncodeToString(sum[:]), time.Now().UTC().Truncate(time.Minute)).Scan(&count)
		return count <= maximum, err
	}
	return newRecoveryCheckHandler(lookup, limit)
}

// This endpoint deliberately reveals registration only for the requested email.
// It cannot list identities, returns no user fields and never sends email. The
// database function is installed separately with a narrowly reviewed grant.
func newRecoveryCheckHandler(lookup recoveryAccountLookup, limit recoveryCheckLimit) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		var req struct {
			Email string `json:"email"`
		}
		if decodeJSON(w, r, &req) != nil {
			apiError(w, 400, "invalid_request")
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		address, err := mail.ParseAddress(email)
		if err != nil || len(email) > 254 || address.Address != email || !strings.Contains(strings.SplitN(email, "@", 2)[1], ".") {
			apiError(w, 400, "invalid_email")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		// Shared PostgreSQL buckets survive instance restarts. No raw email is
		// stored in a bucket. Middleware also enforces origin and 120 writes/min.
		for _, bucket := range []struct {
			key string
			max int
		}{{"global", 30}, {email, 3}} {
			allowed, err := limit(ctx, bucket.key, bucket.max)
			if err != nil {
				apiError(w, 503, "recovery_check_unavailable")
				return
			}
			if !allowed {
				w.Header().Set("Retry-After", "60")
				apiError(w, 429, "rate_limited")
				return
			}
		}
		registered, err := lookup(ctx, email)
		if err != nil {
			// Missing function/permission/provider data must never be treated as
			// an unknown account or silently bypass the registration check.
			apiError(w, 503, "recovery_check_unavailable")
			return
		}
		if !registered {
			apiError(w, 404, "account_not_registered")
			return
		}
		writeJSON(w, 200, map[string]bool{"registered": true})
	})
}
