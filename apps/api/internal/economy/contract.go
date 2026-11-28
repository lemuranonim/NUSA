package economy

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"time"
)

// The aggregate dashboard and these smaller endpoints use the same services.
func (h *HTTP) contract(mux *http.ServeMux) {
	for path, field := range map[string]string{"wallet": "actors", "transactions": "ledger", "inventory": "inventory"} {
		field := field
		mux.HandleFunc("GET /v1/economy/"+path, func(w http.ResponseWriter, r *http.Request) {
			p, _, err := h.session(r)
			if err != nil {
				encode(w, 401, map[string]string{"error": "authentication_required"})
				return
			}
			v, err := h.Store.View(r.Context(), p, "", "")
			if err != nil {
				httpError(w, err)
				return
			}
			encode(w, 200, map[string]any{field: v[field]})
		})
	}
	mux.HandleFunc("GET /v1/economy/recipes", func(w http.ResponseWriter, r *http.Request) {
		encode(w, 200, map[string]any{"ruleset_version": h.Store.Rules.Version, "recipes": h.Store.Rules.Recipes})
	})
	mux.HandleFunc("GET /v1/economy/jobs", func(w http.ResponseWriter, r *http.Request) {
		tx, err := h.Store.Pool.Begin(r.Context())
		if err != nil {
			httpError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		v, err := list(r.Context(), tx, `SELECT a.id,a.name,a.region_id,b.employee_capacity-(SELECT count(*) FROM economy.employment_contracts c WHERE c.employer_id=a.id AND c.status='running') AS available_positions FROM economy.businesses b JOIN economy.actors a ON a.id=b.actor_id WHERE a.world_id=$1 AND b.npc AND b.status='active' ORDER BY a.name`, h.Store.World)
		if err != nil {
			httpError(w, err)
			return
		}
		encode(w, 200, map[string]any{"jobs": v, "wage_minor": h.Store.Rules.WorkWage, "duration_seconds": h.Store.Rules.WorkSeconds})
	})
	mux.HandleFunc("POST /v1/economy/jobs/{id}/accept", func(w http.ResponseWriter, r *http.Request) {
		h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
			return h.Store.StartWork(ctx, p, k, r.PathValue("id"), n)
		})(w, r)
	})
	mux.HandleFunc("POST /v1/economy/transfers", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var req TransferRequest
		if err := decodeRaw(b, &req); err != nil {
			return nil, err
		}
		if req.From == "" {
			req.From = p
		}
		return h.Store.Transfer(ctx, p, k, req)
	}))
	mux.HandleFunc("POST /v1/economy/production-jobs", h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
		var req ProductionRequest
		if err := decodeRaw(b, &req); err != nil {
			return nil, err
		}
		return h.Store.StartProduction(ctx, p, k, req, n)
	}))
	for path, kind := range map[string]string{"production-jobs": "production", "shipments": "shipment", "businesses": "business"} {
		kind := kind
		mux.HandleFunc("GET /v1/economy/"+path+"/{id}", func(w http.ResponseWriter, r *http.Request) { h.detail(w, r, kind) })
	}
	mux.HandleFunc("GET /v1/economy/businesses/{id}/financials", func(w http.ResponseWriter, r *http.Request) { h.detail(w, r, "financials") })
	bookHandler := func(w http.ResponseWriter, r *http.Request) {
		p, _, _ := h.session(r)
		v, err := h.Store.View(r.Context(), p, r.PathValue("region"), r.URL.Query().Get("commodity"))
		if err != nil {
			httpError(w, err)
			return
		}
		encode(w, 200, map[string]any{"orders": v["orders"], "region_id": r.PathValue("region")})
	}
	priceHandler := func(w http.ResponseWriter, r *http.Request) {
		tx, err := h.Store.Pool.Begin(r.Context())
		if err != nil {
			httpError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		v, err := list(r.Context(), tx, `SELECT DISTINCT ON(commodity) commodity,price_minor,volume,stale,tick_no FROM economy.market_price_history WHERE world_id=$1 AND region_id=$2 ORDER BY commodity,tick_no DESC`, h.Store.World, r.PathValue("region"))
		if err != nil {
			httpError(w, err)
			return
		}
		encode(w, 200, map[string]any{"prices": v})
	}
	// The blueprint has two intersecting URL shapes. Dispatch them explicitly
	// within one GET pattern rather than registering ambiguous ServeMux patterns.
	mux.HandleFunc("GET /v1/markets/{region}/{operation}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("region") == "orders" {
			r.SetPathValue("id", r.PathValue("operation"))
			h.detail(w, r, "order")
			return
		}
		switch r.PathValue("operation") {
		case "orderbook":
			bookHandler(w, r)
		case "prices":
			priceHandler(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("POST /v1/markets/{region}/orders", func(w http.ResponseWriter, r *http.Request) {
		h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
			var req struct {
				Actor     string `json:"actor_id"`
				Region    string `json:"region_id"`
				Commodity string `json:"commodity_code"`
				Side      string `json:"side"`
				Price     int64  `json:"limit_price_minor"`
				Quantity  int64  `json:"quantity"`
				IOC       bool   `json:"ioc"`
			}
			if err := decodeRaw(b, &req); err != nil {
				return nil, err
			}
			if req.Region != "" && req.Region != r.PathValue("region") {
				return nil, ErrInvalid
			}
			if req.Actor == "" {
				req.Actor = p
			}
			return h.Store.PlaceOrder(ctx, p, k, OrderRequest{req.Actor, r.PathValue("region"), req.Commodity, req.Side, req.Price, req.Quantity, req.IOC}, n)
		})(w, r)
	})
	mux.HandleFunc("DELETE /v1/markets/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		h.mutation(func(ctx context.Context, p, k string, b json.RawMessage, n time.Time) ([]byte, error) {
			return h.Store.CancelOrder(ctx, p, k, r.PathValue("id"))
		})(w, r)
	})
}
func (h *HTTP) detail(w http.ResponseWriter, r *http.Request, kind string) {
	p, _, err := h.session(r)
	if err != nil {
		encode(w, 401, map[string]string{"error": "authentication_required"})
		return
	}
	tx, err := h.Store.Pool.Begin(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	table, owner, columns := "production_jobs", "business_id", "t.id,t.business_id,t.recipe,t.batches,t.output_quantity,t.wage_minor,t.status,t.finish_at"
	switch kind {
	case "shipment":
		table, owner, columns = "shipments", "actor_id", "t.id,t.actor_id,t.route_id,t.commodity,t.quantity,t.cost_minor,t.route_version,t.status,t.arrives_at"
	case "business", "financials":
		table, owner, columns = "businesses", "actor_id", "t.actor_id AS id,t.recipe,t.facility_capacity,t.employee_capacity,t.npc,t.status"
	case "order":
		table, owner, columns = "market_orders", "actor_id", "t.id,t.actor_id,t.region_id,t.commodity,t.side,t.price_minor,t.remaining,t.quantity,t.status,t.sequence"
	}
	idColumn := "id"
	if table == "businesses" {
		idColumn = "actor_id"
	}
	raw, err := data(r.Context(), tx, "SELECT to_jsonb(result) FROM (SELECT "+columns+" FROM economy."+table+" t JOIN economy.actors a ON a.id=t."+owner+" WHERE a.world_id=$1 AND t."+idColumn+"=$2 AND (a.id=$3 OR a.owner_id=$3)) result", h.Store.World, r.PathValue("id"), p)
	if err != nil {
		httpError(w, err)
		return
	}
	if kind == "financials" {
		_ = tx.Rollback(r.Context())
		v, err := h.Store.View(r.Context(), p, "", "")
		if err != nil {
			httpError(w, err)
			return
		}
		var reports []map[string]any
		if b, ok := v["reports"].(json.RawMessage); ok {
			_ = json.Unmarshal(b, &reports)
		}
		for _, report := range reports {
			if report["actor_id"] == r.PathValue("id") {
				encode(w, 200, report)
				return
			}
		}
	}
	encode(w, 200, raw)
}
func (s *Store) Transfer(ctx context.Context, player, key string, req TransferRequest) ([]byte, error) {
	return s.Command(ctx, player, key, "transfer", req, func(tx pgx.Tx) (any, error) {
		if req.From == req.To || req.Amount < 1 || req.Amount > 1000000000 {
			return nil, ErrInvalid
		}
		if err := s.owned(ctx, tx, player, req.From); err != nil {
			return nil, err
		}
		to, err := s.actor(ctx, tx, req.To)
		if err != nil {
			return nil, err
		}
		if to.Kind != "player" && to.Kind != "business" {
			return nil, ErrForbidden
		}
		if err = s.transfer(ctx, tx, "transfer:"+player+":"+key, "PLAYER_TRANSFER", account(req.From), account(req.To), req.Amount); err != nil {
			return nil, err
		}
		return map[string]any{"transferred_minor": req.Amount}, nil
	})
}
