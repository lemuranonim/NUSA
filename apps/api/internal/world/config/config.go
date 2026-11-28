package config

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"nusa/api/internal/world/domain"
)

//go:embed seeds/*.json rulesets/*.json
var files embed.FS

type Rules struct {
	Version     string `json:"version"`
	TickSeconds int64  `json:"tick_seconds"`
	MaxCatchup  int    `json:"max_catchup_ticks_per_run"`
	WeatherMin  int    `json:"weather_min"`
	WeatherMax  int    `json:"weather_max"`
	Regenerate  bool   `json:"resource_regeneration_enabled"`
	Scope       string `json:"simulation_scope"`
}

func (r Rules) Validate() error {
	if r.Version == "" || r.TickSeconds <= 0 || r.MaxCatchup < 1 || r.MaxCatchup > 96 || r.WeatherMin < 0 || r.WeatherMax > 100 || r.WeatherMin > r.WeatherMax || r.Scope != "foundation_environment_only" {
		return fmt.Errorf("invalid ruleset")
	}
	return nil
}

type SeedRegion struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Parent         string  `json:"parent"`
	Specialty      string  `json:"specialty"`
	Population     int64   `json:"population"`
	Soil           int64   `json:"soil"`
	Water          int64   `json:"water"`
	Infrastructure int     `json:"infrastructure"`
	Land           int64   `json:"land"`
	Industry       int64   `json:"industry"`
	Cohorts        []int64 `json:"cohorts"`
}
type Defaults struct {
	Services       int   `json:"public_services"`
	Trust          int   `json:"trust"`
	Welfare        int   `json:"welfare"`
	Weather        int   `json:"weather"`
	WaterCapacity  int64 `json:"water_capacity"`
	WaterRegen     int64 `json:"water_regeneration"`
	ForestInitial  int64 `json:"forest_initial"`
	ForestCapacity int64 `json:"forest_capacity"`
	ForestRegen    int64 `json:"forest_regeneration"`
}
type Seed struct {
	Version     string       `json:"version"`
	Code        string       `json:"world_code"`
	Name        string       `json:"name"`
	Value       int64        `json:"seed"`
	Assumptions string       `json:"assumptions"`
	Regions     []SeedRegion `json:"regions"`
	Defaults    Defaults     `json:"defaults"`
	Commodities []string     `json:"commodities"`
}

func Load() (Seed, Rules, error) {
	var seed Seed
	var rules Rules
	s, err := files.ReadFile("seeds/alpha-v1.json")
	if err != nil {
		return seed, rules, err
	}
	r, err := files.ReadFile("rulesets/p0-v1.json")
	if err != nil {
		return seed, rules, err
	}
	if err = json.Unmarshal(s, &seed); err != nil {
		return seed, rules, err
	}
	if err = json.Unmarshal(r, &rules); err != nil {
		return seed, rules, err
	}
	return seed, rules, rules.Validate()
}
func Hash(v any) (string, []byte, error) {
	b, err := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), b, err
}
func (s Seed) Snapshot(r Rules, epoch time.Time) (domain.Snapshot, error) {
	if err := r.Validate(); err != nil {
		return domain.Snapshot{}, err
	}
	worldID := domain.StableID(s.Code)
	out := domain.Snapshot{World: domain.World{ID: worldID, Code: s.Code, Name: s.Name, Seed: s.Value, SeedVersion: s.Version, RulesetVersion: r.Version, EpochAt: epoch.UTC().Truncate(time.Second), TickSeconds: r.TickSeconds, Status: "active"}, Regions: []domain.Region{}, States: []domain.RegionState{}, Cohorts: []domain.Cohort{}, Resources: []domain.Resource{}, Stocks: []domain.Stock{}}
	for _, reg := range s.Regions {
		id := domain.StableID(s.Code + ":" + reg.Code)
		parent := ""
		if reg.Parent != "" {
			parent = domain.StableID(s.Code + ":" + reg.Parent)
		}
		out.Regions = append(out.Regions, domain.Region{ID: id, WorldID: worldID, Code: reg.Code, Name: reg.Name, Type: reg.Type, ParentID: parent, Specialty: reg.Specialty})
		out.States = append(out.States, domain.RegionState{RegionID: id, Population: reg.Population, Infrastructure: reg.Infrastructure, PublicServices: s.Defaults.Services, Trust: s.Defaults.Trust, Welfare: s.Defaults.Welfare, Weather: s.Defaults.Weather})
		if !domain.Leaf(reg.Type) {
			continue
		}
		if len(reg.Cohorts) != 4 {
			return out, fmt.Errorf("seed requires 4 cohort groups")
		}
		for i, group := range []string{"AGRICULTURE", "TRADE_SERVICES", "INDUSTRY", "INACTIVE"} {
			head := reg.Cohorts[i]
			working := head * 4 / 5
			employed := working * 9 / 10
			if group == "INACTIVE" {
				working = head / 4
				employed = 0
			}
			out.Cohorts = append(out.Cohorts, domain.Cohort{RegionID: id, Group: group, Headcount: head, WorkingAge: working, Employed: employed, Skill: 50, Income: 50})
		}
		out.Resources = append(out.Resources, domain.Resource{RegionID: id, Code: "SOIL_QUALITY", Kind: "capacity", Quantity: reg.Soil, Capacity: 100}, domain.Resource{RegionID: id, Code: "WATER", Kind: "renewable", Quantity: reg.Water * s.Defaults.WaterCapacity / 100, Capacity: s.Defaults.WaterCapacity, Regeneration: s.Defaults.WaterRegen}, domain.Resource{RegionID: id, Code: "FARM_LAND", Kind: "capacity", Quantity: reg.Land, Capacity: reg.Land}, domain.Resource{RegionID: id, Code: "INDUSTRIAL_CAPACITY", Kind: "capacity", Quantity: reg.Industry, Capacity: reg.Industry}, domain.Resource{RegionID: id, Code: "FOREST", Kind: "renewable", Quantity: s.Defaults.ForestInitial, Capacity: s.Defaults.ForestCapacity, Regeneration: s.Defaults.ForestRegen})
		for _, commodity := range s.Commodities {
			out.Stocks = append(out.Stocks, domain.Stock{RegionID: id, Sector: "NPC", Commodity: commodity})
		}
	}
	return out.Canonical(), out.Validate()
}
