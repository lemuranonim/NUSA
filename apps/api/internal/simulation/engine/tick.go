package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
)

type Result struct {
	State       domain.Snapshot
	InputHash   string
	StateHash   string
	Regenerated int64
}

// Calculate has no clock, random generator, database, network or other side effects.
// P0 intentionally evolves only environmental state; economy follows in later phases.
func Calculate(input domain.Snapshot, rules config.Rules, tick int64) (Result, error) {
	if err := input.Validate(); err != nil {
		return Result{}, err
	}
	if err := rules.Validate(); err != nil {
		return Result{}, err
	}
	if input.World.RulesetVersion != rules.Version || input.World.TickSeconds != rules.TickSeconds || tick != input.World.LastTick+1 {
		return Result{}, fmt.Errorf("tick/ruleset mismatch")
	}
	before, err := input.Hash()
	if err != nil {
		return Result{}, err
	}
	next := input.Canonical()
	var regenerated int64
	if rules.Regenerate {
		for i := range next.Resources {
			resource := &next.Resources[i]
			if resource.Kind != "renewable" {
				continue
			}
			gain := min(resource.Regeneration, resource.Capacity-resource.Quantity)
			resource.Quantity += gain
			regenerated += gain
		}
	}
	for i := range next.States {
		st := &next.States[i]
		leaf := false
		for _, reg := range next.Regions {
			if reg.ID == st.RegionID {
				leaf = domain.Leaf(reg.Type)
				break
			}
		}
		if leaf {
			sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:weather:%s", next.World.Seed, tick, st.RegionID, rules.Version)))
			st.Weather = rules.WeatherMin + int(binary.BigEndian.Uint64(sum[:8])%uint64(rules.WeatherMax-rules.WeatherMin+1))
		}
		st.Version++
	}
	next.World.LastTick = tick
	next.World.Version++
	if err = next.Validate(); err != nil {
		return Result{}, err
	}
	hash, err := next.Hash()
	return Result{next, before, hash, regenerated}, err
}
