package economy

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"net/http"
	"net/url"
	"nusa/api/internal/platform/security"
	"strings"
	"time"
)

type HTTP struct {
	Store           *Store
	LocalOnboarding bool
	Now             func() time.Time
}

var ErrAuthentication = errors.New("authentication_required")

func (h *HTTP) AuthenticateRequest(r *http.Request, write bool) (string, string, error) {
	actor, token, err := h.session(r)
	if err != nil {
		return "", "", ErrAuthentication
	}
	if !write {
		return actor, "", nil
	}
	_, bearer := security.Identity(r.Context())
	if !h.allowedOrigin(r) || (!bearer && subtle.ConstantTimeCompare([]byte(csrf(token)), []byte(r.Header.Get("X-CSRF-Token"))) != 1) {
		return "", "", ErrForbidden
	}
	key := r.Header.Get("Idempotency-Key")
	if validateText(key, 100) != nil {
		return "", "", ErrInvalid
	}
	return actor, key, nil
}

func NewHTTP(s *Store, local bool) http.Handler {
	h := &HTTP{s, local, time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/economy", h.view)
	mux.HandleFunc("GET /v1/economy/metrics", h.metrics)
	h.contract(mux)
	mux.HandleFunc("POST /v1/economy/session", h.onboard)
	mux.HandleFunc("DELETE /v1/economy/session", h.mutation(func(ctx context.Context, player, key string, raw json.RawMessage, now time.Time) ([]byte, error) {
		return s.Command(ctx, player, key, "logout", nil, func(tx pgx.Tx) (any, error) {
			_, err := tx.Exec(ctx, "DELETE FROM economy.sessions WHERE actor_id=$1", player)
			return map[string]bool{"logged_out": true}, err
		})
	}))
	mux.HandleFunc("POST /v1/economy/businesses", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r BusinessRequest
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		return s.CreateBusiness(ctx, p, k, r)
	}))
	mux.HandleFunc("POST /v1/economy/capital", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r TransferRequest
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		return s.Capital(ctx, p, k, r)
	}))
	mux.HandleFunc("POST /v1/economy/orders", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r OrderRequest
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		if r.Actor == "" {
			r.Actor = p
		}
		return s.PlaceOrder(ctx, p, k, r, n)
	}))
	mux.HandleFunc("POST /v1/economy/orders/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
			return s.CancelOrder(ctx, p, k, r.PathValue("id"))
		})(w, r)
	})
	// Path-aware wrappers retain the same authentication/idempotency boundary.
	mux.HandleFunc("POST /v1/economy/production", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r ProductionRequest
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		return s.StartProduction(ctx, p, k, r, n)
	}))
	mux.HandleFunc("POST /v1/economy/work", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r struct {
			Employer string `json:"employer_id"`
		}
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		return s.StartWork(ctx, p, k, r.Employer, n)
	}))
	mux.HandleFunc("POST /v1/economy/shipments", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r ShipmentRequest
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		if r.Actor == "" {
			r.Actor = p
		}
		return s.CreateShipment(ctx, p, k, r, n)
	}))
	mux.HandleFunc("POST /v1/economy/public-projects", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var req struct {
			Route string `json:"route_id"`
		}
		if err := decodeRaw(b, &req); err != nil {
			return nil, err
		}
		return s.ProposeRoad(ctx, p, k, req.Route, n)
	}))
	mux.HandleFunc("GET /v1/economy/inspector", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Inspector(r.Context())
		if err != nil {
			httpError(w, err)
			return
		}
		encode(w, 200, v)
	})
	mux.HandleFunc("POST /v1/economy/cancel", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var r struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		}
		if err := decodeRaw(b, &r); err != nil {
			return nil, err
		}
		switch r.Kind {
		case "order":
			return s.CancelOrder(ctx, p, k, r.ID)
		case "production":
			return s.CancelProduction(ctx, p, k, r.ID, n)
		}
		return nil, ErrInvalid
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
func encode(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func httpError(w http.ResponseWriter, err error) {
	status, code := 503, "economy_unavailable"
	switch {
	case errors.Is(err, ErrInvalid):
		status, code = 400, "invalid_request"
	case errors.Is(err, ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, ErrFunds):
		status, code = 409, "insufficient_funds"
	case errors.Is(err, ErrEnergy):
		status, code = 409, "insufficient_energy"
	case errors.Is(err, ErrStock):
		status, code = 409, "insufficient_available_stock"
	case errors.Is(err, ErrCapacity):
		status, code = 409, "insufficient_capacity_or_labor"
	case errors.Is(err, ErrConflict):
		status, code = 409, "idempotency_or_state_conflict"
	case errors.Is(err, pgx.ErrNoRows):
		status, code = 404, "not_found"
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "22P02" {
		status, code = 400, "invalid_request"
	}
	encode(w, status, map[string]string{"error": code})
}
func decodeRaw(raw []byte, target any) error {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return ErrInvalid
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return ErrInvalid
	}
	return nil
}
func body(w http.ResponseWriter, r *http.Request) (json.RawMessage, error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return nil, ErrInvalid
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
	if err != nil {
		return nil, ErrInvalid
	}
	return b, nil
}
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func randomToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func csrf(token string) string { return tokenHash("nusa-economy-csrf:" + token) }
func sameOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	origin := u.Scheme + "://" + u.Host
	return origin == "http://localhost:3000" || origin == "http://127.0.0.1:3000"
}
func (h *HTTP) allowedOrigin(r *http.Request) bool {
	if h.Store.Security != nil {
		return h.Store.Security.Allowed(r)
	}
	return sameOrigin(r)
}
func (h *HTTP) secureCookie() bool { return h.Store.Security != nil && h.Store.Security.Production }
func (h *HTTP) activity(r *http.Request, actor string) error {
	hook := h.Store.Activity
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && h.Store.ReadActivity != nil {
		hook = h.Store.ReadActivity
	}
	if hook == nil {
		return nil
	}
	return hook(r.Context(), actor, h.Now().UTC())
}
func (h *HTTP) session(r *http.Request) (string, string, error) {
	if p, ok := security.Identity(r.Context()); ok {
		if p.Actor == "" {
			return "", "", ErrForbidden
		}
		if err := h.activity(r, p.Actor); err != nil {
			return "", "", err
		}
		return p.Actor, "", nil
	}
	if h.secureCookie() {
		return "", "", ErrForbidden
	}
	c, err := r.Cookie("nusa_economy")
	if err != nil {
		return "", "", ErrForbidden
	}
	if len(c.Value) != 64 {
		return "", "", ErrForbidden
	}
	var actor string
	err = h.Store.Pool.QueryRow(r.Context(), "SELECT a.id::text FROM economy.sessions s JOIN core.actors a ON a.id=s.actor_id JOIN game.characters c ON c.actor_id=a.id WHERE token_hash=$1 AND expires_at>$2 AND a.world_id=$3 AND a.status='active' AND c.status='active' AND c.identity_source='local'", tokenHash(c.Value), h.Now().UTC(), h.Store.World).Scan(&actor)
	if err != nil {
		return "", "", ErrForbidden
	}
	if err = h.activity(r, actor); err != nil {
		return "", "", err
	}
	return actor, c.Value, nil
}
func (h *HTTP) view(w http.ResponseWriter, r *http.Request) {
	player, token, _ := h.session(r)
	v, err := h.Store.View(r.Context(), player, r.URL.Query().Get("region_id"), r.URL.Query().Get("commodity"))
	if err != nil {
		httpError(w, err)
		return
	}
	v["local_onboarding"] = h.LocalOnboarding
	if _, bearer := security.Identity(r.Context()); bearer {
		v["identity_provider"] = "supabase"
	} else {
		v["identity_provider"] = "local"
	}
	v["server_time"] = h.Now().UTC()
	if player != "" && token != "" {
		v["player_id"] = player
		v["csrf_token"] = csrf(token)
		// Promote the v0.3 cookie to the shared API path while retaining the same
		// server-side session and expiry. Remove the narrower legacy cookie.
		var expires time.Time
		if err := h.Store.Pool.QueryRow(r.Context(), "SELECT expires_at FROM economy.sessions WHERE token_hash=$1", tokenHash(token)).Scan(&expires); err == nil {
			http.SetCookie(w, &http.Cookie{Name: "nusa_economy", Value: "", Path: "/v1/economy", MaxAge: -1, HttpOnly: true, Secure: h.secureCookie(), SameSite: http.SameSiteStrictMode})
			http.SetCookie(w, &http.Cookie{Name: "nusa_economy", Value: token, Path: "/v1", MaxAge: max(1, int(expires.Sub(h.Now()).Seconds())), HttpOnly: true, Secure: h.secureCookie(), SameSite: http.SameSiteStrictMode})
		}
	}
	if player != "" {
		v["player_id"] = player
	}
	encode(w, 200, v)
}

type mutation func(context.Context, string, string, json.RawMessage, time.Time) ([]byte, error)

func (h *HTTP) mutation(fn mutation) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.allowedOrigin(r) {
			httpError(w, ErrForbidden)
			return
		}
		player, token, err := h.session(r)
		if err != nil {
			encode(w, 401, map[string]string{"error": "authentication_required"})
			return
		}
		want := csrf(token)
		_, bearer := security.Identity(r.Context())
		if !bearer && subtle.ConstantTimeCompare([]byte(want), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			httpError(w, ErrForbidden)
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if validateText(key, 100) != nil {
			httpError(w, ErrInvalid)
			return
		}
		b, err := body(w, r)
		if err != nil {
			httpError(w, err)
			return
		}
		result, err := fn(r.Context(), player, key, b, h.Now().UTC())
		if err != nil {
			httpError(w, err)
			return
		}
		encode(w, 200, json.RawMessage(result))
	}
}
func (h *HTTP) onboard(w http.ResponseWriter, r *http.Request) {
	if !h.LocalOnboarding || !h.allowedOrigin(r) {
		httpError(w, ErrForbidden)
		return
	}
	if p, _, err := h.session(r); err == nil {
		encode(w, 200, map[string]string{"id": p})
		return
	}
	raw, err := body(w, r)
	if err != nil {
		httpError(w, err)
		return
	}
	var req struct {
		Name   string `json:"name"`
		Region string `json:"region_id"`
	}
	if decodeRaw(raw, &req) != nil || validateText(req.Name, 50) != nil {
		httpError(w, ErrInvalid)
		return
	}
	// The 256-bit onboarding key is a one-time local recovery capability. It is
	// never exposed in public data, journal keys or actor identifiers.
	key := r.Header.Get("Idempotency-Key")
	if len(key) != 64 {
		httpError(w, ErrInvalid)
		return
	}
	if _, err = hex.DecodeString(key); err != nil {
		httpError(w, ErrInvalid)
		return
	}
	secret := randomToken()
	actorID := id(h.Store.World + ":local-player:" + tokenHash(key))
	fingerprint := hash(req)
	err = h.Store.transaction(r.Context(), func(tx pgx.Tx) error {
		var existing string
		err := tx.QueryRow(r.Context(), "SELECT fingerprint FROM economy.commands WHERE actor_id=$1 AND command_key=$2", reserve(h.Store.World), tokenHash(key)).Scan(&existing)
		if err == nil {
			if existing != fingerprint {
				return ErrConflict
			}
		} else {
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err = h.Store.leaf(r.Context(), tx, req.Region); err != nil {
				return err
			}
			var count int64
			if err = tx.QueryRow(r.Context(), "SELECT count(*) FROM economy.actors WHERE world_id=$1 AND kind='player'", h.Store.World).Scan(&count); err != nil {
				return err
			}
			if count >= 100 {
				return ErrCapacity
			}
			if err = h.Store.createActor(r.Context(), tx, Actor{ID: actorID, Kind: "player", Name: req.Name, Region: req.Region}); err != nil {
				return err
			}
			if err = h.Store.transfer(r.Context(), tx, "starter:"+actorID, "STARTER_RESERVE_TRANSFER", account(reserve(h.Store.World)), account(actorID), h.Store.Rules.Starter); err != nil {
				return err
			}
			if _, err = tx.Exec(r.Context(), "INSERT INTO economy.commands VALUES($1,$2,$3,$4)", reserve(h.Store.World), tokenHash(key), fingerprint, []byte(`{}`)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(r.Context(), "INSERT INTO economy.sessions VALUES($1,$2,$3)", tokenHash(secret), actorID, h.Now().UTC().Add(30*24*time.Hour))
		return err
	})
	if err != nil {
		httpError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "nusa_economy", Value: secret, Path: "/v1", HttpOnly: true, Secure: h.secureCookie(), SameSite: http.SameSiteStrictMode, MaxAge: 30 * 86400})
	encode(w, 201, map[string]string{"id": actorID})
}
