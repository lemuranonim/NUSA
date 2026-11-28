package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"net/http"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"strconv"
	"strings"
	"time"
)

type HTTP struct {
	Service *Service
	Now     func() time.Time
}

func NewHTTP(s *Service) http.Handler { return &HTTP{s, time.Now} }
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, err error) {
	status, code := 503, "social_unavailable"
	switch {
	case errors.Is(err, economy.ErrAuthentication):
		status, code = 401, "authentication_required"
	case errors.Is(err, ErrForbidden) || errors.Is(err, economy.ErrForbidden) || errors.Is(err, governance.ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, ErrInvalid) || errors.Is(err, economy.ErrInvalid) || errors.Is(err, governance.ErrInvalid):
		status, code = 400, "invalid_request"
	case errors.Is(err, ErrState) || errors.Is(err, economy.ErrConflict):
		status, code = 409, "state_conflict"
	case errors.Is(err, ErrRate):
		status, code = 429, "rate_limited"
	case errors.Is(err, economy.ErrFunds):
		status, code = 409, "insufficient_funds"
	case errors.Is(err, economy.ErrEnergy):
		status, code = 409, "insufficient_energy"
	case errors.Is(err, economy.ErrStock):
		status, code = 409, "insufficient_available_stock"
	case errors.Is(err, pgx.ErrNoRows):
		status, code = 404, "not_found"
	}
	var p *pgconn.PgError
	if errors.As(err, &p) {
		if p.Code == "22P02" {
			status, code = 400, "invalid_request"
		}
		if p.Code == "23505" {
			status, code = 409, "already_recorded"
		}
	}
	respond(w, status, map[string]string{"error": code})
}
func decode(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return ErrInvalid
	}
	if d.Decode(new(any)) != io.EOF {
		return ErrInvalid
	}
	return nil
}
func (h *HTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	identity := &economy.HTTP{Store: h.Service.Economy, Now: h.Now}
	actor, key, err := identity.AuthenticateRequest(r, r.Method != "GET")
	if err != nil {
		failure(w, err)
		return
	}
	if err = h.Service.player(r.Context(), h.Service.Economy.Pool, actor); err != nil {
		failure(w, err)
		return
	}
	mux := http.NewServeMux()
	s := h.Service
	mux.HandleFunc("GET /v1/social", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.View(r.Context(), actor, h.Now())
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, v)
	})
	for path, field := range map[string]string{"/me/relationships": "relationships", "/organizations": "organizations", "/events": "events", "/neighborhoods/me": "profile", "/notifications": "notifications"} {
		mux.HandleFunc("GET /v1/social"+path, func(w http.ResponseWriter, r *http.Request) {
			v, err := s.View(r.Context(), actor, h.Now())
			if err != nil {
				failure(w, err)
				return
			}
			respond(w, 200, v[field])
		})
	}
	mux.HandleFunc("GET /v1/social/me/reputation", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.View(r.Context(), actor, h.Now())
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, map[string]any{"scores": v["reputation"], "sources": v["reputation_sources"]})
	})
	mux.HandleFunc("GET /v1/social/profiles/{id}", func(w http.ResponseWriter, r *http.Request) {
		tx, err := s.Economy.Pool.Begin(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		target := r.PathValue("id")
		bad, err := s.blocked(r.Context(), tx, actor, target)
		if err != nil {
			failure(w, err)
			return
		}
		if bad {
			failure(w, ErrForbidden)
			return
		}
		raw, err := data(r.Context(), tx, "SELECT a.id,a.name,p.bio,r.region_id,w.name region_name,COALESCE((SELECT jsonb_agg(jsonb_build_object('dimension',dimension,'score',score)) FROM social.reputation_scores WHERE actor_id=a.id),'[]') reputation FROM social.profiles p JOIN economy.actors a ON a.id=p.actor_id JOIN social.residencies r ON r.actor_id=a.id AND r.ended_at IS NULL JOIN world.regions w ON w.id=r.region_id WHERE p.world_id=$1 AND a.id=$2", s.World, target)
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, raw)
	})
	mux.HandleFunc("GET /v1/social/neighborhoods/{id}", func(w http.ResponseWriter, r *http.Request) {
		tx, err := s.Economy.Pool.Begin(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		sid := id(r.PathValue("id") + ":feed")
		if _, err = s.CanRead(r.Context(), tx, actor, sid); err != nil {
			failure(w, err)
			return
		}
		raw, err := data(r.Context(), tx, "SELECT n.id,n.name,n.unit_type,n.region_id,(SELECT count(*) FROM social.residencies h WHERE h.neighborhood_id=n.id AND h.ended_at IS NULL) resident_players FROM social.neighborhoods n WHERE n.world_id=$1 AND n.id=$2", s.World, r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, raw)
	})
	for _, suffix := range []string{"", "/treasury"} {
		mux.HandleFunc("GET /v1/social/organizations/{id}"+suffix, func(w http.ResponseWriter, r *http.Request) {
			v, err := s.OrganizationView(r.Context(), actor, r.PathValue("id"), h.Now())
			if err != nil {
				failure(w, err)
				return
			}
			if suffix != "" && v["member"] != true {
				failure(w, ErrForbidden)
				return
			}
			respond(w, 200, v)
		})
	}
	mux.HandleFunc("GET /v1/social/events/{id}/progress", func(w http.ResponseWriter, r *http.Request) {
		tx, err := s.Economy.Pool.Begin(r.Context())
		if err != nil {
			failure(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		e, err := s.event(r.Context(), tx, r.PathValue("id"))
		if err == nil {
			err = s.eventAccess(r.Context(), tx, actor, e)
		}
		if err != nil {
			failure(w, err)
			return
		}
		raw, err := data(r.Context(), tx, "SELECT c.id,a.name,c.kind,c.quantity,c.commodity,c.status,c.created_at FROM social.contributions c JOIN economy.actors a ON a.id=c.actor_id WHERE c.event_id=$1 ORDER BY c.created_at", e.ID)
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, map[string]any{"event_id": e.ID, "status": e.Status, "contributions": raw})
	})
	readMessages := func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		if after < 0 {
			failure(w, ErrInvalid)
			return
		}
		raw, err := s.Messages(r.Context(), actor, r.PathValue("id"), after)
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, raw)
	}
	mux.HandleFunc("GET /v1/social/feeds/{id}", readMessages)
	mux.HandleFunc("GET /v1/social/spaces/{id}/messages", readMessages)
	mux.HandleFunc("GET /v1/social/spaces/{id}/stream", func(w http.ResponseWriter, r *http.Request) { h.stream(w, r, actor, r.PathValue("id")) })
	type mutation func(context.Context, string, string, []byte, time.Time, *http.Request) ([]byte, error)
	action := func(path string, fn mutation) {
		mux.HandleFunc("POST /v1/social"+path, func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				failure(w, ErrInvalid)
				return
			}
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
			if err != nil {
				failure(w, ErrInvalid)
				return
			}
			if len(b) == 0 {
				b = []byte("{}")
			}
			raw, err := fn(r.Context(), actor, key, b, h.Now().UTC(), r)
			if err != nil {
				failure(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			_, _ = w.Write(raw)
		})
	}
	action("/profile", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Bio   string `json:"bio"`
			Allow bool   `json:"allow_dm"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		if len([]rune(p.Bio)) > 500 {
			return nil, ErrInvalid
		}
		return s.command(c, a, k, "profile.update", p, func(tx pgx.Tx) (any, error) {
			_, err := tx.Exec(c, "UPDATE social.profiles SET bio=$2,allow_dm=$3 WHERE actor_id=$1", a, p.Bio, p.Allow)
			return map[string]bool{"updated": err == nil}, err
		})
	})
	action("/residency", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Region string `json:"region_id"`
			Unit   string `json:"neighborhood_id"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Move(c, a, k, p.Region, p.Unit, n)
	})
	for _, kind := range []string{"follows", "blocks"} {
		action("/"+kind, func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
			var p struct {
				Target string `json:"target_id"`
				Active *bool  `json:"active"`
			}
			if err := decode(b, &p); err != nil {
				return nil, err
			}
			if p.Active == nil {
				return nil, ErrInvalid
			}
			if kind == "blocks" {
				return s.Block(c, a, k, p.Target, *p.Active, n)
			}
			return s.Follow(c, a, k, p.Target, *p.Active, n)
		})
	}
	action("/friend-requests", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Target string `json:"target_id"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.FriendRequest(c, a, k, p.Target, n)
	})
	action("/friend-requests/{id}/accept", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.AcceptFriend(c, a, k, r.PathValue("id"), n)
	})
	action("/conversations", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Target string `json:"target_id"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.OpenDM(c, a, k, p.Target, n)
	})
	action("/organizations", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p OrganizationRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.CreateOrganization(c, a, k, p, n)
	})
	action("/organizations/{id}/join", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.Join(c, a, k, r.PathValue("id"), n)
	})
	for _, op := range []string{"approve", "remove"} {
		action("/organizations/{id}/members/{member}/"+op, func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
			return s.Membership(c, a, k, r.PathValue("id"), r.PathValue("member"), op, n)
		})
	}
	action("/organizations/{id}/leave", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.Membership(c, a, k, r.PathValue("id"), a, "leave", n)
	})
	action("/organizations/{id}/contributions", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Source    string `json:"source_actor_id"`
			Commodity string `json:"commodity"`
			Quantity  int64  `json:"quantity"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Deposit(c, a, k, r.PathValue("id"), p.Source, p.Commodity, p.Quantity, n)
	})
	action("/organizations/{id}/decisions", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p DecisionRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Decision(c, a, k, r.PathValue("id"), p, n)
	})
	action("/decisions/{id}/votes", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Approve *bool `json:"approve"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		if p.Approve == nil {
			return nil, ErrInvalid
		}
		return s.VoteDecision(c, a, k, r.PathValue("id"), *p.Approve, n)
	})
	action("/decisions/{id}/execute", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.Execute(c, a, k, r.PathValue("id"), n)
	})
	action("/decisions/{id}/cancel", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.CancelMandate(c, a, k, r.PathValue("id"), n)
	})
	action("/organizations/{id}/orders/{order}/cancel", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.CancelOrder(c, a, k, r.PathValue("id"), r.PathValue("order"), n)
	})
	action("/events", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p EventRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.CreateEvent(c, a, k, p, n)
	})
	action("/events/{id}/register", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.Register(c, a, k, r.PathValue("id"), n)
	})
	action("/events/{id}/contribute", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p ContributionRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Contribute(c, a, k, r.PathValue("id"), p, n)
	})
	action("/events/{id}/cancel", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.CancelEvent(c, a, k, r.PathValue("id"), n)
	})
	action("/spaces/{id}/messages", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Body   string `json:"body"`
			Locale string `json:"locale"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Send(c, a, k, r.PathValue("id"), p.Body, p.Locale, n)
	})
	action("/messages/{id}/translations", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Body   string `json:"body"`
			Locale string `json:"locale"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Translate(c, a, k, r.PathValue("id"), p.Locale, p.Body, n)
	})
	action("/reports", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Message string `json:"message_id"`
			Reason  string `json:"reason"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Report(c, a, k, p.Message, p.Reason, n)
	})
	action("/reports/{id}/review", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Action string `json:"action"`
			Reason string `json:"reason"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Review(c, a, k, r.PathValue("id"), p.Action, p.Reason, n)
	})
	action("/notifications/read", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.command(c, a, k, "notifications.read", nil, func(tx pgx.Tx) (any, error) {
			_, err := tx.Exec(c, "UPDATE social.notifications SET read_at=$2 WHERE actor_id=$1 AND read_at IS NULL", a, n)
			return map[string]bool{"read": err == nil}, err
		})
	})
	mux.ServeHTTP(w, r)
}
func (h *HTTP) stream(w http.ResponseWriter, r *http.Request, actor, sid string) {
	raw, err := h.Service.Messages(r.Context(), actor, sid, 0)
	if err != nil {
		failure(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		failure(w, ErrState)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprint(w, "retry: 1000\n\n")
	flusher.Flush()
	last := int64(0)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	for {
		var messages []struct {
			Sequence int64 `json:"sequence"`
		}
		if err = json.Unmarshal(raw, &messages); err != nil {
			return
		}
		for _, m := range messages {
			last = max(last, m.Sequence)
		}
		_, _ = fmt.Fprintf(w, "event: messages\ndata: {\"sequence\":%d}\n\n", last)
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			return
		case <-ticker.C:
		}
		identity := &economy.HTTP{Store: h.Service.Economy, Now: h.Now}
		current, _, authErr := identity.AuthenticateRequest(r, false)
		if authErr != nil || current != actor {
			_, _ = fmt.Fprint(w, "event: access.revoked\ndata: {}\n\n")
			flusher.Flush()
			return
		}
		raw, err = h.Service.Messages(r.Context(), actor, sid, last)
		if err != nil {
			_, _ = fmt.Fprint(w, "event: access.revoked\ndata: {}\n\n")
			flusher.Flush()
			return
		}
	}
}
