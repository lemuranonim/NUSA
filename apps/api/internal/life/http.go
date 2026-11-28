package life

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, err error) {
	status, code := 503, "life_unavailable"
	switch {
	case errors.Is(err, economy.ErrAuthentication):
		status, code = 401, "authentication_required"
	case errors.Is(err, economy.ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, economy.ErrInvalid):
		status, code = 400, "invalid_request"
	case errors.Is(err, economy.ErrConflict):
		status, code = 409, "state_conflict"
	case errors.Is(err, economy.ErrCapacity):
		status, code = 409, "activity_unavailable"
	case errors.Is(err, economy.ErrFunds):
		status, code = 409, "insufficient_funds"
	case errors.Is(err, ErrEnergy):
		status, code = 409, "insufficient_energy"
	case errors.Is(err, economy.ErrStock):
		status, code = 409, "insufficient_available_stock"
	case errors.Is(err, ErrCropNotReady):
		status, code = 409, "crop_not_ready"
	case errors.Is(err, pgx.ErrNoRows):
		status, code = 404, "not_found"
	}
	respond(w, status, map[string]string{"error": code})
}
func (h *HTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	auth := &economy.HTTP{Store: h.Service.Economy, Now: h.Now}
	a, key, err := auth.AuthenticateRequest(r, r.Method != "GET")
	if err != nil {
		problem(w, err)
		return
	}
	if r.URL.Path == "/v1/life/farm" || strings.HasPrefix(r.URL.Path, "/v1/life/farm/") {
		h.farmHTTP(w, r, a, key)
		return
	}
	token := ""
	if c, e := r.Cookie("nusa_session"); e == nil {
		token = c.Value
	}
	if r.Method == "GET" && r.URL.Path == "/v1/life" {
		v, err := h.Service.View(r.Context(), a, h.Now())
		if err != nil {
			problem(w, err)
			return
		}
		if p := h.Service.Legacy.Player(token, h.Now()); p != nil {
			var linked bool
			err = h.Service.Economy.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM life.legacy_links WHERE actor_id=$1 OR (world_id=$2 AND legacy_id=$3))", a, h.Service.World, p.ID).Scan(&linked)
			if err != nil {
				problem(w, err)
				return
			}
			if !linked {
				v["legacy_available"] = map[string]any{"name": p.Name, "xp": max(0, p.XP)}
			}
		}
		respond(w, 200, v)
		return
	}
	if r.Method != "POST" || (r.URL.Path != "/v1/life/activities" && r.URL.Path != "/v1/life/legacy") {
		respond(w, 404, map[string]string{"error": "not_found"})
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		problem(w, economy.ErrInvalid)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
	if err != nil {
		problem(w, economy.ErrInvalid)
		return
	}
	var req struct {
		Kind  string `json:"kind"`
		Skill string `json:"skill"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		problem(w, economy.ErrInvalid)
		return
	}
	var result []byte
	if r.URL.Path == "/v1/life/legacy" {
		if req.Kind != "" || req.Skill != "" {
			problem(w, economy.ErrInvalid)
			return
		}
		result, err = h.Service.Import(r.Context(), a, key, token, h.Now())
	} else {
		result, err = h.Service.Start(r.Context(), a, key, req.Kind, req.Skill, h.Now())
	}
	if err != nil {
		problem(w, err)
		return
	}
	respond(w, 200, json.RawMessage(result))
}

func (h *HTTP) farmHTTP(w http.ResponseWriter, r *http.Request, actor, key string) {
	if r.Method == "GET" && r.URL.Path == "/v1/life/farm" {
		view, err := h.Service.FarmView(r.Context(), actor, h.Now())
		if err != nil {
			problem(w, err)
			return
		}
		respond(w, 200, view)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/life/farm/")
	if r.Method != "POST" || (path != "leases" && path != "plant" && path != "harvest") {
		respond(w, 404, map[string]string{"error": "not_found"})
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		problem(w, economy.ErrInvalid)
		return
	}
	var request struct {
		PlotID  string `json:"plot_id"`
		CycleID string `json:"cycle_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF ||
		(request.PlotID != "" && !validFarmID(request.PlotID)) ||
		(request.CycleID != "" && !validFarmID(request.CycleID)) {
		problem(w, economy.ErrInvalid)
		return
	}
	var raw []byte
	var err error
	switch path {
	case "leases":
		if request.CycleID != "" {
			problem(w, economy.ErrInvalid)
			return
		}
		raw, err = h.Service.LeaseFarmPlot(r.Context(), actor, key, request.PlotID, h.Now())
	case "plant":
		if request.PlotID == "" || request.CycleID != "" {
			problem(w, economy.ErrInvalid)
			return
		}
		raw, err = h.Service.PlantFarm(r.Context(), actor, key, request.PlotID, h.Now())
	case "harvest":
		if request.CycleID == "" || request.PlotID != "" {
			problem(w, economy.ErrInvalid)
			return
		}
		raw, err = h.Service.HarvestFarm(r.Context(), actor, key, request.CycleID, h.Now())
	}
	if err != nil {
		problem(w, err)
		return
	}
	respond(w, 200, json.RawMessage(raw))
}

func validFarmID(value string) bool {
	var parsed pgtype.UUID
	return len(value) == 36 && parsed.Scan(value) == nil && parsed.Valid
}
