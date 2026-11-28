package runtime

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPostgresArchitectureReadsDoNotWaitForWorldWriter(t *testing.T) {
	f := setup(t)
	subject := "17dc0046-0861-4f36-a334-47bca62bad72"
	actor := f.create(t, subject, "read-no-world-lock", "Read Without Lock")
	_, err := f.a.Repo.Pool.Exec(context.Background(), "UPDATE life.profiles SET energy=75,energy_at=$2 WHERE actor_id=$1", actor, time.Now().UTC().Add(-10*time.Minute))
	must(t, err)
	var before string
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), "SELECT row_to_json(p)::text FROM life.profiles p WHERE actor_id=$1", actor).Scan(&before))
	writer, err := f.a.Repo.Pool.Begin(context.Background())
	must(t, err)
	defer writer.Rollback(context.Background())
	_, err = writer.Exec(context.Background(), "SELECT id FROM world.worlds WHERE id=$1 FOR UPDATE", f.a.World)
	must(t, err)
	token := f.token(t, subject)
	for _, route := range []string{"/v1/dashboard", "/v1/economy", "/v1/life"} {
		completed := make(chan *httptest.ResponseRecorder, 1)
		go func() { completed <- f.request("GET", route, token, "", "", "", nil) }()
		select {
		case response := <-completed:
			if response.Code != 200 {
				t.Fatal("read unavailable while writer holds world lock", route, response.Code)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("read waited for a world writer", route)
		}
	}
	var after string
	must(t, f.a.Repo.Pool.QueryRow(context.Background(), "SELECT row_to_json(p)::text FROM life.profiles p WHERE actor_id=$1", actor).Scan(&after))
	if after != before {
		t.Fatal("read changed persisted energy, recovery remainder or profile")
	}
}

func TestPostgresArchitectureReadRepairAndSuspension(t *testing.T) {
	f := setup(t)
	subject := "aece6fd8-667d-4bfb-ab24-d2c2d1ea2884"
	actor := f.create(t, subject, "read-repair-profile", "Read Repair Citizen")
	_, err := f.a.Repo.Pool.Exec(context.Background(), "DELETE FROM life.profiles WHERE actor_id=$1", actor)
	must(t, err)
	response := f.request("GET", "/v1/dashboard", f.token(t, subject), "", "", "", nil)
	if response.Code != 200 || f.n(t, "SELECT count(*) FROM life.profiles WHERE actor_id=$1", actor) != 1 {
		t.Fatal("legacy profile repair failed")
	}
	_, err = f.a.Repo.Pool.Exec(context.Background(), "UPDATE governance.citizens SET suspended=true WHERE actor_id=$1", actor)
	must(t, err)
	if response = f.request("GET", "/v1/dashboard", f.token(t, subject), "", "", "", nil); response.Code != 401 {
		t.Fatal("suspended citizen read dashboard", response.Code)
	}
	response = f.request("GET", "/v1/economy", f.token(t, subject), "", "", "", nil)
	var envelope struct {
		Data struct {
			Authenticated bool  `json:"authenticated"`
			Actors        []any `json:"actors"`
		} `json:"data"`
	}
	must(t, json.Unmarshal(response.Body.Bytes(), &envelope))
	if envelope.Data.Authenticated || len(envelope.Data.Actors) != 0 {
		t.Fatal("suspended citizen received private economy data")
	}
}
