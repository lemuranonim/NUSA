package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"nusa/api/internal/world/application"
	"nusa/api/internal/world/domain"
)

type Handler struct {
	Service *application.Service
	Now     func() time.Time
}

func New(service *application.Service) http.Handler {
	h := &Handler{service, time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]string{"status": "ok", "module": "unified-nusa", "version": "0.6.0-alpha"})
	})
	mux.HandleFunc("GET /v1/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := service.Repo.Pool.Ping(r.Context()); err != nil {
			respond(w, 503, map[string]string{"error": "database_unavailable"})
			return
		}
		respond(w, 200, map[string]string{"status": "ready", "storage": "postgresql_relational"})
	})
	mux.HandleFunc("GET /v1/worlds/current", h.world)
	mux.HandleFunc("GET /v1/worlds/current/ticks", h.ticks)
	mux.HandleFunc("GET /v1/regions", h.regions)
	mux.HandleFunc("GET /v1/regions/{id}", h.region)
	mux.HandleFunc("GET /v1/regions/{id}/overview", h.region)
	mux.HandleFunc("GET /v1/regions/{id}/resources", h.resources)
	mux.HandleFunc("GET /v1/regions/{id}/history", h.history)
	mux.HandleFunc("GET /metrics", h.metrics)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func errorResponse(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		respond(w, 404, map[string]string{"error": "not_found"})
		return
	}
	respond(w, 503, map[string]string{"error": "world_unavailable"})
}
func (s *Handler) state(w http.ResponseWriter, r *http.Request) (domain.Snapshot, bool) {
	state, err := s.Service.Repo.Current(r.Context(), s.Service.Code)
	if err != nil {
		errorResponse(w, err)
		return state, false
	}
	return state, true
}
func clock(world domain.World, now time.Time) map[string]any {
	next := world.EpochAt.Add(time.Duration(world.LastTick+1) * time.Duration(world.TickSeconds) * time.Second)
	return map[string]any{"id": world.ID, "code": world.Code, "name": world.Name, "seed": world.Seed, "seed_version": world.SeedVersion, "ruleset_version": world.RulesetVersion, "epoch_at": world.EpochAt, "tick_seconds": world.TickSeconds, "last_tick_no": world.LastTick, "state_version": world.Version, "status": world.Status, "next_tick_at": next, "server_time": now.UTC(), "due_tick_no": world.DueTicks(now), "storage": "postgresql_relational", "simulation_scope": "foundation_environment_only"}
}
func (s *Handler) world(w http.ResponseWriter, r *http.Request) {
	state, ok := s.state(w, r)
	if !ok {
		return
	}
	var population int64
	leaves := 0
	for _, st := range state.States {
		population += st.Population
	}
	for _, region := range state.Regions {
		if domain.Leaf(region.Type) {
			leaves++
		}
	}
	hash, _ := state.Hash()
	var enabled bool
	if err := s.Service.Repo.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM economy.states WHERE world_id=$1)", state.World.ID).Scan(&enabled); err != nil {
		errorResponse(w, err)
		return
	}
	phase := "P0"
	worldView := clock(state.World, s.Now())
	if enabled {
		phase = "ECONOMY_ALPHA"
		worldView["simulation_scope"] = "world_and_economy_alpha"
	}
	var governed bool
	if err := s.Service.Repo.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM governance.states WHERE world_id=$1)", state.World.ID).Scan(&governed); err != nil {
		errorResponse(w, err)
		return
	}
	if governed {
		phase = "GOVERNANCE_ALPHA"
		worldView["simulation_scope"] = "world_economy_and_governance_alpha"
	}
	var social bool
	if err := s.Service.Repo.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM social.states WHERE world_id=$1)", state.World.ID).Scan(&social); err != nil {
		errorResponse(w, err)
		return
	}
	if social {
		phase = "SOCIAL_ALPHA"
		worldView["simulation_scope"] = "world_economy_governance_and_social_alpha"
	}
	var life bool
	if err := s.Service.Repo.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM life.states WHERE world_id=$1)", state.World.ID).Scan(&life); err != nil {
		errorResponse(w, err)
		return
	}
	if life {
		phase = "NUSA_ALPHA"
		worldView["simulation_scope"] = "unified_world_life_economy_governance_social"
	}
	respond(w, 200, map[string]any{"world": worldView, "npc_total": population, "region_count": len(state.Regions), "settlement_count": leaves, "state_hash": hash, "phase": phase, "economy_enabled": enabled, "governance_enabled": governed, "social_enabled": social, "life_enabled": life})
}
func regionView(state domain.Snapshot, reg domain.Region) map[string]any {
	var status domain.RegionState
	for _, st := range state.States {
		if st.RegionID == reg.ID {
			status = st
			break
		}
	}
	cohorts := []domain.Cohort{}
	resources := []domain.Resource{}
	stocks := []domain.Stock{}
	var working, employed int64
	for _, c := range state.Cohorts {
		if c.RegionID == reg.ID {
			cohorts = append(cohorts, c)
			working += c.WorkingAge
			employed += c.Employed
		}
	}
	for _, res := range state.Resources {
		if res.RegionID == reg.ID {
			resources = append(resources, res)
		}
	}
	for _, stock := range state.Stocks {
		if stock.RegionID == reg.ID {
			stocks = append(stocks, stock)
		}
	}
	rate := int64(0)
	if working > 0 {
		rate = employed * 10000 / working
	}
	return map[string]any{"region": reg, "state": status, "population": map[string]any{"npc_total": status.Population, "working_age_count": working, "employed_count": employed, "employment_rate_bp": rate}, "cohorts": cohorts, "resources": resources, "stocks": stocks, "world_tick": state.World.LastTick, "ruleset_version": state.World.RulesetVersion, "state_version": status.Version}
}
func (s *Handler) regions(w http.ResponseWriter, r *http.Request) {
	state, ok := s.state(w, r)
	if !ok {
		return
	}
	parent, typ := r.URL.Query().Get("parent_id"), r.URL.Query().Get("type")
	out := []map[string]any{}
	for _, reg := range state.Regions {
		if parent != "" && reg.ParentID != parent {
			continue
		}
		if typ != "" && reg.Type != typ {
			continue
		}
		out = append(out, regionView(state, reg))
	}
	respond(w, 200, map[string]any{"regions": out, "world_id": state.World.ID, "state_version": state.World.Version})
}
func resolve(state domain.Snapshot, key string) (domain.Region, bool) {
	for _, reg := range state.Regions {
		if reg.ID == key || reg.Code == strings.ToUpper(key) {
			return reg, true
		}
	}
	return domain.Region{}, false
}
func (s *Handler) region(w http.ResponseWriter, r *http.Request) {
	state, ok := s.state(w, r)
	if !ok {
		return
	}
	reg, ok := resolve(state, r.PathValue("id"))
	if !ok {
		respond(w, 404, map[string]string{"error": "region_not_found"})
		return
	}
	respond(w, 200, regionView(state, reg))
}
func (s *Handler) resources(w http.ResponseWriter, r *http.Request) {
	state, ok := s.state(w, r)
	if !ok {
		return
	}
	reg, ok := resolve(state, r.PathValue("id"))
	if !ok {
		respond(w, 404, map[string]string{"error": "region_not_found"})
		return
	}
	respond(w, 200, map[string]any{"region_id": reg.ID, "resources": regionView(state, reg)["resources"], "state_version": state.World.Version})
}
func (s *Handler) history(w http.ResponseWriter, r *http.Request) {
	state, ok := s.state(w, r)
	if !ok {
		return
	}
	reg, ok := resolve(state, r.PathValue("id"))
	if !ok {
		respond(w, 404, map[string]string{"error": "region_not_found"})
		return
	}
	history, err := s.Service.Repo.History(r.Context(), reg.ID)
	if err != nil {
		errorResponse(w, err)
		return
	}
	respond(w, 200, map[string]any{"region_id": reg.ID, "history": history})
}
func (s *Handler) ticks(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ticks, err := s.Service.Repo.Ticks(r.Context(), s.Service.Code, limit)
	if err != nil {
		errorResponse(w, err)
		return
	}
	respond(w, 200, map[string]any{"ticks": ticks})
}
func (s *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	state, ok := s.state(w, r)
	if !ok {
		return
	}
	pending, err := s.Service.Repo.PendingOutbox(r.Context(), s.Service.Code)
	if err != nil {
		errorResponse(w, err)
		return
	}
	lag := max(int64(0), int64(s.Now().Sub(state.World.EpochAt.Add(time.Duration(state.World.LastTick+1)*time.Duration(state.World.TickSeconds)*time.Second))/time.Second))
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	m := &s.Service.Metrics
	fmt.Fprintf(w, "# TYPE world_last_committed_tick gauge\nworld_last_committed_tick %d\n# TYPE world_tick_committed_total counter\nworld_tick_committed_total %d\n# TYPE world_tick_failed_total counter\nworld_tick_failed_total %d\n# TYPE world_tick_duration_ms gauge\nworld_tick_duration_ms %d\n# TYPE world_tick_lag_seconds gauge\nworld_tick_lag_seconds %d\n# TYPE outbox_pending_total gauge\noutbox_pending_total %d\n", state.World.LastTick, m.Committed.Load(), m.Failed.Load(), m.DurationMS.Load(), lag, pending)
}
