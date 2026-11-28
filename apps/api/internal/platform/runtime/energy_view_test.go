package runtime

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPostgresArchitectureCharacterDashboardEnergyReadContract(t *testing.T) {
	f := setup(t)
	subject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	actor := f.create(t, subject, "energy-read", "Read Energy Citizen")
	var employer string
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), `SELECT b.actor_id::text FROM economy.businesses b JOIN core.actors a ON a.id=b.actor_id WHERE b.npc AND a.region_id=(SELECT region_id FROM core.actors WHERE id=$1) ORDER BY b.actor_id LIMIT 1`, actor).Scan(&employer))
	_, err := f.a.Economy.StartWork(context.Background(), actor, "energy-work", employer, f.at)
	must(t, err)
	for _, path := range []string{"/v1/characters/me", "/v1/dashboard", "/v1/life"} {
		w := f.request("GET", path, f.token(t, subject), "", "", "", nil)
		if w.Code != 200 {
			t.Fatal("energy view unavailable", path, w.Code, w.Body.String())
		}
		var response struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		must(t, json.Unmarshal(w.Body.Bytes(), &response))
		var energy int
		if path == "/v1/characters/me" {
			must(t, json.Unmarshal(response.Data["energy"], &energy))
		} else {
			key := "profile"
			if path == "/v1/dashboard" {
				key = "character"
			}
			var profiles []struct {
				Energy int `json:"energy"`
			}
			must(t, json.Unmarshal(response.Data[key], &profiles))
			if len(profiles) != 1 {
				t.Fatal("profile response changed shape", path)
			}
			energy = profiles[0].Energy
		}
		if energy != 75 {
			t.Fatal("read recovered energy during work", path, energy)
		}
	}
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", actor) != 75 {
		t.Fatal("GET persisted energy")
	}
}
