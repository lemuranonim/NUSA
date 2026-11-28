package governance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"net/http"
	"nusa/api/internal/economy"
	"strings"
	"time"
)

type HTTP struct {
	Service *Service
	Now     func() time.Time
}

func NewHTTP(s *Service) http.Handler { return &HTTP{s, time.Now} }
func response(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, err error) {
	status, code := 503, "governance_unavailable"
	switch {
	case errors.Is(err, economy.ErrAuthentication):
		status, code = 401, "authentication_required"
	case errors.Is(err, ErrForbidden) || errors.Is(err, economy.ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, ErrPrivate):
		status, code = 403, "private_ballot_data"
	case errors.Is(err, ErrInvalid) || errors.Is(err, economy.ErrInvalid):
		status, code = 400, "invalid_request"
	case errors.Is(err, ErrIneligible):
		status, code = 403, "not_eligible"
	case errors.Is(err, economy.ErrEnergy):
		status, code = 409, "insufficient_energy"
	case errors.Is(err, ErrFunds) || errors.Is(err, economy.ErrFunds):
		status, code = 409, "insufficient_public_budget"
	case errors.Is(err, ErrState) || errors.Is(err, economy.ErrConflict):
		status, code = 409, "state_conflict"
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
	response(w, status, map[string]string{"error": code})
}
func decode(raw []byte, dest any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dest); err != nil {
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
	if r.Method == "GET" {
		h.read(w, r, actor)
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		failure(w, ErrInvalid)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
	if err != nil {
		failure(w, ErrInvalid)
		return
	}
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	s, n, ctx := h.Service, h.Now().UTC(), r.Context()
	// Published contract aliases share the exact authentication and command boundary.
	if strings.HasSuffix(r.URL.Path, "/decisions") {
		r.URL.Path = strings.TrimSuffix(r.URL.Path, "/decisions") + "/votes"
	}
	if strings.HasSuffix(r.URL.Path, "/ballots") {
		r.URL.Path = strings.TrimSuffix(r.URL.Path, "/ballots") + "/votes"
	}
	var result []byte
	mux := http.NewServeMux()
	action := func(pattern string, fn func(context.Context, string, string, []byte, time.Time, *http.Request) ([]byte, error)) {
		mux.HandleFunc("POST /v1/governance"+pattern, func(w http.ResponseWriter, r *http.Request) {
			result, err = fn(ctx, actor, key, raw, n, r)
			if err != nil {
				failure(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			_, _ = w.Write(result)
		})
	}
	action("/proposals", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p ProposalRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Propose(c, a, k, p, n)
	})
	action("/proposals/{id}/votes", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Approve bool `json:"approve"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Decide(c, a, k, r.PathValue("id"), p.Approve, n)
	})
	action("/proposals/{id}/comments", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Body string `json:"body"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Comment(c, a, k, r.PathValue("id"), p.Body, n)
	})
	action("/council/apply", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Region string `json:"region_id"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.JoinCouncil(c, a, k, p.Region, n)
	})
	action("/budgets", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p BudgetRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.DraftBudget(c, a, k, p, n)
	})
	action("/budgets/{id}/submit", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.SubmitBudget(c, a, k, r.PathValue("id"), n)
	})
	action("/projects/{id}/authorize", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.AuthorizeProject(c, a, k, r.PathValue("id"), n)
	})
	action("/projects/{id}/bids", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p BidRequest
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Bid(c, a, k, r.PathValue("id"), p, n)
	})
	action("/projects/{id}/verify", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.VerifyProject(c, a, k, r.PathValue("id"), n)
	})
	action("/projects/{id}/complete", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.CompleteProject(c, a, k, r.PathValue("id"), n)
	})
	action("/contracts/{id}/pay", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.PayContract(c, a, k, r.PathValue("id"), n)
	})
	action("/policies/{id}/enact", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.EnactPolicy(c, a, k, r.PathValue("id"), n)
	})
	action("/public-work/{id}/accept", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		return s.AcceptPublicWork(c, a, k, r.PathValue("id"), n)
	})
	action("/elections/{id}/candidates", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p Manifesto
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Nominate(c, a, k, r.PathValue("id"), p, n)
	})
	action("/elections/{id}/votes", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Candidate string `json:"candidate_id"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Vote(c, a, k, r.PathValue("id"), p.Candidate, n)
	})
	action("/offices/{id}/suspend", func(c context.Context, a, k string, b []byte, n time.Time, r *http.Request) ([]byte, error) {
		var p struct {
			Reason string `json:"reason"`
		}
		if err := decode(b, &p); err != nil {
			return nil, err
		}
		return s.Suspend(c, a, k, r.PathValue("id"), p.Reason, n)
	})
	mux.ServeHTTP(w, r)
}
