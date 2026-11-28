package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

type World struct {
	ID             string    `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Seed           int64     `json:"seed"`
	SeedVersion    string    `json:"seed_version"`
	RulesetVersion string    `json:"ruleset_version"`
	EpochAt        time.Time `json:"epoch_at"`
	TickSeconds    int64     `json:"tick_seconds"`
	LastTick       int64     `json:"last_tick_no"`
	Version        int64     `json:"state_version"`
	Status         string    `json:"status"`
}
type Region struct {
	ID        string `json:"id"`
	WorldID   string `json:"world_id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Type      string `json:"region_type"`
	ParentID  string `json:"parent_region_id,omitempty"`
	Specialty string `json:"specialty,omitempty"`
}
type RegionState struct {
	RegionID       string `json:"region_id"`
	Population     int64  `json:"population"`
	Infrastructure int    `json:"infrastructure"`
	PublicServices int    `json:"public_services"`
	Trust          int    `json:"trust"`
	Welfare        int    `json:"welfare"`
	Weather        int    `json:"weather"`
	Version        int64  `json:"version"`
}
type Cohort struct {
	RegionID   string `json:"region_id"`
	Group      string `json:"group_code"`
	Headcount  int64  `json:"headcount"`
	WorkingAge int64  `json:"working_age_count"`
	Employed   int64  `json:"employed_count"`
	Skill      int    `json:"skill_index"`
	Income     int    `json:"income_index"`
}
type Resource struct {
	RegionID     string `json:"region_id"`
	Code         string `json:"resource_code"`
	Kind         string `json:"kind"`
	Quantity     int64  `json:"quantity"`
	Capacity     int64  `json:"max_quantity"`
	Regeneration int64  `json:"regeneration_per_tick"`
}
type Stock struct {
	RegionID  string `json:"region_id"`
	Sector    string `json:"owner_sector"`
	Commodity string `json:"commodity_code"`
	Quantity  int64  `json:"quantity"`
}
type Snapshot struct {
	World     World         `json:"world"`
	Regions   []Region      `json:"regions"`
	States    []RegionState `json:"states"`
	Cohorts   []Cohort      `json:"cohorts"`
	Resources []Resource    `json:"resources"`
	Stocks    []Stock       `json:"stocks"`
}

func Leaf(t string) bool { return t == "village" || t == "urban_village" }
func StableID(value string) string {
	sum := sha256.Sum256([]byte("nusa:world:" + value))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
func (s Snapshot) Canonical() Snapshot {
	s.Regions = append([]Region{}, s.Regions...)
	s.States = append([]RegionState{}, s.States...)
	s.Cohorts = append([]Cohort{}, s.Cohorts...)
	s.Resources = append([]Resource{}, s.Resources...)
	s.Stocks = append([]Stock{}, s.Stocks...)
	sort.Slice(s.Regions, func(i, j int) bool { return s.Regions[i].Code < s.Regions[j].Code })
	sort.Slice(s.States, func(i, j int) bool { return s.States[i].RegionID < s.States[j].RegionID })
	sort.Slice(s.Cohorts, func(i, j int) bool {
		a, b := s.Cohorts[i], s.Cohorts[j]
		return a.RegionID+":"+a.Group < b.RegionID+":"+b.Group
	})
	sort.Slice(s.Resources, func(i, j int) bool {
		a, b := s.Resources[i], s.Resources[j]
		return a.RegionID+":"+a.Code < b.RegionID+":"+b.Code
	})
	sort.Slice(s.Stocks, func(i, j int) bool {
		a, b := s.Stocks[i], s.Stocks[j]
		return a.RegionID+":"+a.Sector+":"+a.Commodity < b.RegionID+":"+b.Sector+":"+b.Commodity
	})
	s.World.EpochAt = s.World.EpochAt.UTC()
	return s
}
func (s Snapshot) Hash() (string, error) {
	b, err := json.Marshal(s.Canonical())
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func (s Snapshot) Validate() error {
	if s.World.ID == "" || s.World.Code == "" || s.World.TickSeconds <= 0 || s.World.SeedVersion == "" || s.World.RulesetVersion == "" || s.World.EpochAt.IsZero() || s.World.LastTick < 0 || s.World.Version < 0 || (s.World.Status != "active" && s.World.Status != "paused") {
		return fmt.Errorf("invalid world")
	}
	regions := map[string]Region{}
	codes := map[string]bool{}
	roots := 0
	for _, r := range s.Regions {
		if r.ID == "" || r.WorldID != s.World.ID || codes[r.Code] {
			return fmt.Errorf("invalid region identity")
		}
		if _, ok := regions[r.ID]; ok {
			return fmt.Errorf("duplicate region")
		}
		regions[r.ID] = r
		codes[r.Code] = true
	}
	for _, r := range s.Regions {
		if r.Type == "country" {
			if r.ParentID != "" {
				return fmt.Errorf("country has parent")
			}
			roots++
			continue
		}
		parent, ok := regions[r.ParentID]
		if !ok || !ValidParent(r.Type, parent.Type) {
			return fmt.Errorf("invalid parent for %s", r.Code)
		}
		seen := map[string]bool{r.ID: true}
		for ancestor := r.ParentID; ancestor != ""; ancestor = regions[ancestor].ParentID {
			if seen[ancestor] {
				return fmt.Errorf("region cycle")
			}
			seen[ancestor] = true
			if _, ok := regions[ancestor]; !ok {
				return fmt.Errorf("missing ancestor")
			}
		}
	}
	if roots != 1 {
		return fmt.Errorf("world must have one country")
	}
	states := map[string]RegionState{}
	totals := map[string]int64{}
	cohortKeys := map[string]bool{}
	for _, c := range s.Cohorts {
		r, ok := regions[c.RegionID]
		key := c.RegionID + ":" + c.Group
		if !ok || !Leaf(r.Type) || cohortKeys[key] || c.Group == "" || c.Headcount < 0 || c.WorkingAge < 0 || c.WorkingAge > c.Headcount || c.Employed < 0 || c.Employed > c.WorkingAge || c.Skill < 0 || c.Skill > 100 || c.Income < 0 || c.Income > 100 {
			return fmt.Errorf("invalid cohort")
		}
		cohortKeys[key] = true
		totals[c.RegionID] += c.Headcount
	}
	for _, st := range s.States {
		if _, ok := regions[st.RegionID]; !ok {
			return fmt.Errorf("orphan state")
		}
		if _, ok := states[st.RegionID]; ok {
			return fmt.Errorf("duplicate state")
		}
		states[st.RegionID] = st
		if st.Population != totals[st.RegionID] || st.Population < 0 || st.Version < 0 {
			return fmt.Errorf("population summary mismatch")
		}
		for _, score := range []int{st.Infrastructure, st.PublicServices, st.Trust, st.Welfare, st.Weather} {
			if score < 0 || score > 100 {
				return fmt.Errorf("invalid indicator")
			}
		}
	}
	if len(states) != len(regions) {
		return fmt.Errorf("missing region state")
	}
	resourceKeys := map[string]bool{}
	for _, r := range s.Resources {
		key := r.RegionID + ":" + r.Code
		if _, ok := regions[r.RegionID]; !ok {
			return fmt.Errorf("orphan resource")
		}
		if r.Code == "" || resourceKeys[key] || r.Quantity < 0 || r.Capacity < 0 || r.Quantity > r.Capacity || r.Regeneration < 0 || (r.Kind != "renewable" && r.Kind != "capacity" && r.Kind != "finite") || (r.Kind != "renewable" && r.Regeneration != 0) {
			return fmt.Errorf("invalid resource")
		}
		resourceKeys[key] = true
	}
	stockKeys := map[string]bool{}
	for _, st := range s.Stocks {
		key := st.RegionID + ":" + st.Sector + ":" + st.Commodity
		if _, ok := regions[st.RegionID]; !ok {
			return fmt.Errorf("orphan stock")
		}
		if st.Quantity < 0 || stockKeys[key] || st.Sector == "" || st.Commodity == "" {
			return fmt.Errorf("invalid stock")
		}
		stockKeys[key] = true
	}
	return nil
}
func ValidParent(child, parent string) bool {
	switch child {
	case "province":
		return parent == "country"
	case "regency", "city":
		return parent == "province"
	case "district":
		return parent == "regency" || parent == "city"
	case "village", "urban_village":
		return parent == "district"
	}
	return false
}
func (w World) DueTicks(now time.Time) int64 {
	if w.Status != "active" || now.Before(w.EpochAt) {
		return 0
	}
	return int64(now.Sub(w.EpochAt)/time.Second) / w.TickSeconds
}
