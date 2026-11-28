package engine_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"nusa/api/internal/simulation/engine"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
)

func fixture(t *testing.T) (domain.Snapshot, config.Rules) {
	t.Helper()
	seed, rules, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	state, err := seed.Snapshot(rules, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return state, rules
}
func TestSeedHierarchyPopulationAndClock(t *testing.T) {
	s, _ := fixture(t)
	var total int64
	leaves := 0
	for _, st := range s.States {
		total += st.Population
	}
	for _, r := range s.Regions {
		if domain.Leaf(r.Type) {
			leaves++
		}
	}
	if len(s.Regions) != 9 || leaves != 4 || total != 10100 {
		t.Fatal("incorrect NUSA Alpha seed")
	}
	if s.World.TickSeconds != 21600 {
		t.Fatal("wrong clock")
	}
	for _, tt := range []struct {
		delta time.Duration
		due   int64
	}{{-time.Hour, 0}, {0, 0}, {6*time.Hour - time.Nanosecond, 0}, {6 * time.Hour, 1}, {24 * time.Hour, 4}} {
		if n := s.World.DueTicks(s.World.EpochAt.Add(tt.delta)); n != tt.due {
			t.Fatalf("due=%d expected %d", n, tt.due)
		}
	}
}
func TestPureDeterministicReplay120Ticks(t *testing.T) {
	a, rules := fixture(t)
	b := a.Canonical()
	slices.Reverse(b.Regions)
	slices.Reverse(b.States)
	slices.Reverse(b.Cohorts)
	slices.Reverse(b.Resources)
	slices.Reverse(b.Stocks)
	for tick := int64(1); tick <= 120; tick++ {
		before, _ := json.Marshal(a)
		ra, err := engine.Calculate(a, rules, tick)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(a)
		if string(before) != string(after) {
			t.Fatal("calculation mutated input")
		}
		rb, err := engine.Calculate(b, rules, tick)
		if err != nil {
			t.Fatal(err)
		}
		if ra.StateHash != rb.StateHash || ra.InputHash != rb.InputHash {
			t.Fatalf("non-deterministic tick %d", tick)
		}
		if err = ra.State.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, stock := range ra.State.Stocks {
			if stock.Quantity != 0 {
				t.Fatal("P0 created unimplemented commodity production")
			}
		}
		a, b = ra.State, rb.State
	}
}
func TestInvalidStateAndDuplicateTickRejected(t *testing.T) {
	s, rules := fixture(t)
	for _, test := range []struct {
		name   string
		change func(*domain.Snapshot)
	}{
		{"negative stock", func(s *domain.Snapshot) { s.Stocks[0].Quantity = -1 }},
		{"resource above capacity", func(s *domain.Snapshot) { s.Resources[0].Quantity = s.Resources[0].Capacity + 1 }},
		{"cohort mismatch", func(s *domain.Snapshot) { s.Cohorts[0].Headcount++ }},
		{"employment above workforce", func(s *domain.Snapshot) { s.Cohorts[0].Employed = s.Cohorts[0].WorkingAge + 1 }},
		{"cross-world region", func(s *domain.Snapshot) { s.Regions[0].WorldID = "another-world" }},
		{"invalid parent", func(s *domain.Snapshot) {
			for i := range s.Regions {
				if s.Regions[i].Type == "village" {
					s.Regions[i].ParentID = domain.StableID("NUSA_ALPHA:SAMUDRA")
					break
				}
			}
		}},
		{"cycle", func(s *domain.Snapshot) { s.Regions[0].ParentID = s.Regions[0].ID }},
		{"invalid score", func(s *domain.Snapshot) { s.States[0].Welfare = 101 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := s.Canonical()
			test.change(&bad)
			if _, err := engine.Calculate(bad, rules, 1); err == nil {
				t.Fatal("invalid state accepted")
			}
		})
	}
	if _, err := engine.Calculate(s, rules, 0); err == nil {
		t.Fatal("duplicate tick accepted")
	}
	badRules := rules
	badRules.Version = "unknown"
	if _, err := engine.Calculate(s, badRules, 1); err == nil {
		t.Fatal("wrong rules accepted")
	}
}
func TestRegenerationRespectsCapacity(t *testing.T) {
	s, rules := fixture(t)
	for i := range s.Resources {
		if s.Resources[i].Kind == "renewable" {
			s.Resources[i].Quantity = s.Resources[i].Capacity - 1
			s.Resources[i].Regeneration = 1000
		}
	}
	r, err := engine.Calculate(s, rules, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, resource := range r.State.Resources {
		if resource.Kind == "renewable" && resource.Quantity != resource.Capacity {
			t.Fatal("invalid regeneration")
		}
	}
}
