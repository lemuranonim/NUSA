package governance

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (h *HTTP) read(w http.ResponseWriter, r *http.Request, actor string) {
	s, ctx := h.Service, r.Context()
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/governance"), "/")
	parts := strings.Split(path, "/")
	region := r.URL.Query().Get("region_id")
	if path == "characters/me/offices" {
		var raw []byte
		err := s.Economy.Pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(v) ORDER BY v.starts_at DESC),'[]') FROM (SELECT o.code,o.region_id,t.starts_at,t.ends_at,t.status,t.caretaker FROM governance.office_terms t JOIN governance.office_seats st ON st.id=t.seat_id JOIN governance.offices o ON o.id=st.office_id WHERE t.world_id=$1 AND t.holder_id=$2) v`, s.World, actor).Scan(&raw)
		if err != nil {
			failure(w, err)
			return
		}
		response(w, 200, json.RawMessage(raw))
		return
	}
	key, entity := "", ""
	switch {
	case path == "":
	case path == "audit-events":
		key = "audit"
	case path == "elections":
		key = "elections"
	case path == "metrics":
		key = "metrics"
	case len(parts) >= 2 && parts[0] == "regions" && len(parts) <= 3:
		region = parts[1]
		if len(parts) == 3 {
			key = parts[2]
			if key == "finance" {
				key = "budgets"
			}
			if key != "offices" && key != "proposals" && key != "policies" && key != "projects" && key != "budgets" {
				failure(w, ErrInvalid)
				return
			}
		}
	case len(parts) >= 2 && parts[0] == "elections" && len(parts) <= 3:
		entity = parts[1]
		err := s.Economy.Pool.QueryRow(ctx, `SELECT o.region_id::text FROM governance.elections e JOIN governance.office_seats st ON st.id=e.seat_id JOIN governance.offices o ON o.id=st.office_id WHERE e.world_id=$1 AND e.id=$2`, s.World, entity).Scan(&region)
		if err != nil {
			failure(w, err)
			return
		}
		key = "election"
	case len(parts) == 2 && parts[0] == "proposals":
		entity = parts[1]
		err := s.Economy.Pool.QueryRow(ctx, "SELECT region_id::text FROM governance.proposals WHERE world_id=$1 AND id=$2", s.World, entity).Scan(&region)
		if err != nil {
			failure(w, err)
			return
		}
		key = "proposal"
	case len(parts) == 3 && parts[0] == "projects" && parts[2] == "progress":
		entity = parts[1]
		err := s.Economy.Pool.QueryRow(ctx, "SELECT region_id::text FROM governance.projects WHERE world_id=$1 AND id=$2", s.World, entity).Scan(&region)
		if err != nil {
			failure(w, err)
			return
		}
		key = "project"
	default:
		failure(w, ErrPrivate)
		return
	}
	v, err := s.View(ctx, actor, region, h.Now())
	if err != nil {
		failure(w, err)
		return
	}
	if key == "" {
		response(w, 200, v)
		return
	}
	if key == "election" {
		for _, e := range v["elections"].([]map[string]any) {
			if e["election"].(Election).ID != entity {
				continue
			}
			if len(parts) == 3 {
				switch parts[2] {
				case "eligibility":
					response(w, 200, map[string]any{"can_nominate": e["can_nominate"], "can_vote": e["can_vote"], "reasons": e["eligibility_reasons"]})
					return
				case "results":
					if _, ok := e["results"]; !ok {
						failure(w, ErrState)
						return
					}
					response(w, 200, e["results"])
					return
				default:
					failure(w, ErrPrivate)
					return
				}
			}
			response(w, 200, e)
			return
		}
		failure(w, ErrState)
		return
	}
	if key == "proposal" || key == "project" {
		var items []map[string]any
		data := v[map[string]string{"proposal": "proposals", "project": "projects"}[key]].(json.RawMessage)
		if err = json.Unmarshal(data, &items); err != nil {
			failure(w, err)
			return
		}
		for _, p := range items {
			if p["id"] == entity {
				response(w, 200, p)
				return
			}
		}
		w.WriteHeader(404)
		return
	}
	if key == "budgets" {
		response(w, 200, map[string]any{"budgets": v[key], "treasury": v["treasury"]})
		return
	}
	response(w, 200, v[key])
}
