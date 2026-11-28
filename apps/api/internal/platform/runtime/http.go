package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"nusa/api/internal/character"
	"nusa/api/internal/core"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"nusa/api/internal/life"
	"nusa/api/internal/ops"
	"nusa/api/internal/platform/security"
	"nusa/api/internal/social"
	worldHTTP "nusa/api/internal/world/httpapi"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func apiError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"error": code})
}
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	eco := economy.NewHTTP(a.Economy, a.Config.Mode != "production")
	for _, p := range []string{"/v1/economy", "/v1/economy/", "/v1/markets/"} {
		mux.Handle(p, eco)
	}
	for p, h := range map[string]http.Handler{"governance": governance.NewHTTP(a.Governance), "social": social.NewHTTP(a.Social), "life": life.NewHTTP(a.Life)} {
		mux.Handle("/v1/"+p, h)
		mux.Handle("/v1/"+p+"/", h)
	}
	mux.HandleFunc("GET /v1/auth/config", func(w http.ResponseWriter, r *http.Request) {
		configured := a.Config.SupabaseURL != "" && a.Config.PublishableKey != ""
		writeJSON(w, 200, map[string]any{"provider": "supabase", "configured": configured, "url": a.Config.SupabaseURL, "publishable_key": a.Config.PublishableKey, "local_onboarding": a.Config.Mode != "production", "realtime_enabled": configured && a.Config.RealtimeEnabled})
	})
	mux.Handle("POST /v1/auth/recovery-check", a.recoveryCheckHandler())
	mux.HandleFunc("GET /v1/architecture", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"version": "0.6.0-alpha", "actor_authority": "core.actors", "character_authority": "game.characters", "residency_authority": "social.residencies", "identity": "supabase_jwt", "runtime": "modular_monolith", "worker_mode": "durable_jobs", "realtime": a.Config.RealtimeEnabled, "local_alpha": a.Config.Mode != "production"})
	})
	mux.HandleFunc("GET /v1/characters/me", a.characterView)
	mux.HandleFunc("POST /v1/characters", a.createCharacter)
	mux.HandleFunc("POST /v1/characters/link-local", a.linkCharacter)
	mux.HandleFunc("GET /v1/dashboard", a.dashboard)
	mux.HandleFunc("GET /v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/v1/social/notifications"
		social.NewHTTP(a.Social).ServeHTTP(w, r2)
	})
	mux.HandleFunc("/v1/communications/", func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.Replace(r.URL.Path, "/v1/communications/", "/v1/social/spaces/", 1)
		social.NewHTTP(a.Social).ServeHTTP(w, r2)
	})
	mux.HandleFunc("GET /v1/admin/operations", a.operations)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { apiError(w, 410, "legacy_api_retired") })
	world := worldHTTP.New(a.Simulation)
	mux.Handle("/", world)
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok", "version": "0.6.0-alpha"})
	})
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Repo.Pool.Ping(r.Context()); err != nil {
			apiError(w, 503, "database_unavailable")
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ready"})
	})
	return a.middleware(mux)
}
func (a *App) characterView(w http.ResponseWriter, r *http.Request) {
	p, ok := security.Identity(r.Context())
	if !ok {
		apiError(w, 401, "authentication_required")
		return
	}
	v, err := a.Character.View(r.Context(), p)
	if err != nil {
		if errors.Is(err, character.ErrMissing) {
			apiError(w, 404, "character_not_created")
		} else {
			apiError(w, 503, "character_unavailable")
		}
		return
	}
	writeJSON(w, 200, v)
}
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return economy.ErrInvalid
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return economy.ErrInvalid
	}
	return nil
}
func (a *App) createCharacter(w http.ResponseWriter, r *http.Request) {
	p, ok := security.Identity(r.Context())
	if !ok {
		apiError(w, 401, "authentication_required")
		return
	}
	var req character.Request
	if decodeJSON(w, r, &req) != nil {
		apiError(w, 400, "invalid_request")
		return
	}
	raw, err := a.Character.Create(r.Context(), p, r.Header.Get("Idempotency-Key"), req, time.Now().UTC())
	if err != nil {
		status, code := 409, "character_conflict"
		switch {
		case errors.Is(err, character.ErrName):
			code = "character_name_unavailable"
		case errors.Is(err, economy.ErrInvalid):
			status, code = 400, "invalid_request"
		case errors.Is(err, economy.ErrForbidden):
			status, code = 403, "forbidden"
		case !errors.Is(err, economy.ErrConflict):
			status, code = 503, "character_unavailable"
		}
		apiError(w, status, code)
		return
	}
	writeJSON(w, 201, json.RawMessage(raw))
}
func (a *App) linkCharacter(w http.ResponseWriter, r *http.Request) {
	p, ok := security.Identity(r.Context())
	if !ok {
		apiError(w, 401, "authentication_required")
		return
	}
	if a.Config.Mode == "production" {
		apiError(w, 403, "local_link_disabled")
		return
	}
	c, err := r.Cookie("nusa_economy")
	if err != nil || len(c.Value) != 64 {
		apiError(w, 403, "local_session_required")
		return
	}
	sum := sha256.Sum256([]byte(c.Value))
	raw, err := a.Economy.IdentityCommand(r.Context(), p.Subject, r.Header.Get("Idempotency-Key"), "character.link", struct{}{}, func(tx pgx.Tx) (any, error) {
		var actor string
		err := tx.QueryRow(r.Context(), "SELECT s.actor_id::text FROM economy.sessions s JOIN game.characters c ON c.actor_id=s.actor_id JOIN core.actors a ON a.id=c.actor_id WHERE token_hash=$1 AND expires_at>$2 AND c.world_id=$3 AND c.identity_source='local' AND c.status='active' AND a.status='active'", hex.EncodeToString(sum[:]), time.Now().UTC(), a.World).Scan(&actor)
		if err != nil {
			return nil, economy.ErrForbidden
		}
		if _, err = tx.Exec(r.Context(), "INSERT INTO core.auth_identities(id,issuer) VALUES($1,$2) ON CONFLICT DO NOTHING", p.Subject, p.Issuer); err != nil {
			return nil, err
		}
		var issuer string
		if err = tx.QueryRow(r.Context(), "SELECT issuer FROM core.auth_identities WHERE id=$1", p.Subject).Scan(&issuer); err != nil {
			return nil, err
		}
		if issuer != p.Issuer {
			return nil, economy.ErrForbidden
		}
		if _, err = tx.Exec(r.Context(), "UPDATE game.characters SET auth_user_id=$2,identity_source='supabase' WHERE actor_id=$1", actor, p.Subject); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(r.Context(), "DELETE FROM economy.sessions WHERE actor_id=$1", actor); err != nil {
			return nil, err
		}
		return map[string]string{"character_id": actor, "actor_id": actor}, nil
	})
	if err != nil {
		apiError(w, 409, "character_link_unavailable")
		return
	}
	writeJSON(w, 200, json.RawMessage(raw))
}
func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	auth := &economy.HTTP{Store: a.Economy, Now: time.Now}
	actor, _, err := auth.AuthenticateRequest(r, false)
	if err != nil {
		apiError(w, 401, "authentication_required")
		return
	}
	life, err := a.Life.Dashboard(r.Context(), actor, time.Now().UTC())
	if err != nil {
		apiError(w, 503, "dashboard_unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"character": life["profile"], "reputation": life["reputation"], "features": map[string]bool{"economy": true, "governance": true, "community": true}, "world_id": a.World})
}
func (a *App) operations(w http.ResponseWriter, r *http.Request) {
	p, ok := security.Identity(r.Context())
	if !ok {
		apiError(w, 401, "authentication_required")
		return
	}
	var permitted bool
	err := a.Repo.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM core.operator_grants WHERE auth_user_id=$1 AND world_id=$2 AND permission='operations.read')", p.Subject, a.World).Scan(&permitted)
	if err != nil || !permitted {
		apiError(w, 403, "operator_permission_required")
		return
	}
	status, err := ops.ReadStatus(r.Context(), a.Repo.Pool, a.World, time.Now().UTC())
	if err != nil {
		apiError(w, 503, "operations_unavailable")
		return
	}
	writeJSON(w, 200, status)
}
func (a *App) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := RandomID()
		r = r.WithContext(security.WithTrace(r.Context(), requestID))
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if a.Config.Mode == "production" {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		origin := r.Header.Get("Origin")
		if a.Economy.Security.Origins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
		}
		if r.Method == "OPTIONS" {
			if !a.Economy.Security.Origins[origin] {
				apiError(w, 403, "invalid_origin")
				return
			}
			w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,Idempotency-Key,X-CSRF-Token,Accept-Language")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,DELETE,OPTIONS")
			w.WriteHeader(204)
			return
		}
		record := httptest.NewRecorder()
		fail := func(status int, code string) { apiError(record, status, code) }
		execute := true
		// Limit anonymous handshakes before contacting the Auth provider. RemoteAddr
		// is deliberately authoritative; forwarding headers are not blindly trusted.
		if r.Method != "GET" && r.Method != "HEAD" {
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			hash := sha256.Sum256([]byte(ip))
			var count int
			err := a.Repo.Pool.QueryRow(r.Context(), "INSERT INTO ops.request_limits VALUES($1,$2,1) ON CONFLICT(bucket,window_at) DO UPDATE SET count=ops.request_limits.count+1 RETURNING count", hex.EncodeToString(hash[:]), time.Now().UTC().Truncate(time.Minute)).Scan(&count)
			if err != nil {
				fail(503, "rate_limit_unavailable")
				execute = false
			} else if count > 120 {
				fail(429, "rate_limited")
				execute = false
			}
		}
		if header := r.Header.Get("Authorization"); execute && header != "" {
			parts := strings.SplitN(header, " ", 2)
			if len(parts) != 2 || parts[0] != "Bearer" {
				fail(401, "invalid_access_token")
				execute = false
			} else {
				p, err := a.Verifier.Verify(r.Context(), parts[1])
				if err != nil {
					if errors.Is(err, security.ErrAuthUnavailable) {
						fail(503, "authentication_unavailable")
					} else {
						fail(401, "invalid_access_token")
					}
					execute = false
				} else {
					actor, resolveErr := core.Resolve(r.Context(), a.Repo.Pool, a.World, p.Subject)
					err = resolveErr
					if err != nil && !errors.Is(err, pgx.ErrNoRows) {
						fail(503, "identity_unavailable")
						execute = false
					} else {
						p.Actor = actor.ID
						r = r.WithContext(security.WithPrincipal(r.Context(), p))
					}
				}
			}
		}
		if execute && r.Method != "GET" && r.Method != "HEAD" && !a.Economy.Security.Allowed(r) {
			fail(403, "invalid_origin")
			execute = false
		}
		if execute && strings.HasSuffix(r.URL.Path, "/stream") {
			next.ServeHTTP(w, r)
			return
		}
		if execute {
			next.ServeHTTP(record, r)
		}
		for k, vals := range record.Header() {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		var value any
		if !strings.HasPrefix(record.Header().Get("Content-Type"), "application/json") || json.Unmarshal(record.Body.Bytes(), &value) != nil {
			w.WriteHeader(record.Code)
			_, _ = w.Write(record.Body.Bytes())
			return
		}
		meta := map[string]any{"request_id": requestID, "api_version": "v1"}
		var tick, version int64
		if !strings.HasPrefix(r.URL.Path, "/health/") && r.URL.Path != "/v1/health" {
			if a.Repo.Pool.QueryRow(r.Context(), "SELECT last_tick_no,state_version FROM world.worlds WHERE id=$1", a.World).Scan(&tick, &version) == nil {
				meta["world_tick"] = tick
				meta["state_version"] = version
			}
		}
		if record.Code >= 400 {
			code := "internal_error"
			if obj, ok := value.(map[string]any); ok {
				if s, ok := obj["error"].(string); ok {
					code = s
				}
			}
			writeJSON(w, record.Code, map[string]any{"error": map[string]any{"code": strings.ToUpper(code), "message_key": "errors." + code, "params": map[string]any{}, "retryable": record.Code == 429 || record.Code >= 500, "request_id": requestID}})
			return
		}
		writeJSON(w, record.Code, map[string]any{"data": value, "meta": meta})
	})
}
