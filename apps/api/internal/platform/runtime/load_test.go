package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"
)

// A repeatable local burst baseline, not a staging capacity or soak certificate.
// Each virtual player has a different identity and reads only its own character.
func TestPostgresArchitectureHundredPlayerReadBurst(t *testing.T) {
	f := setup(t)
	type player struct{ actor, token string }
	people := make([]player, 100)
	for i := range people {
		subject := RandomID()
		people[i] = player{actor: f.create(t, subject, "load-create", fmt.Sprintf("Load Citizen %03d", i)), token: f.token(t, subject)}
	}
	server := httptest.NewServer(f.a.Handler())
	defer server.Close()
	client := &http.Client{Timeout: 30 * time.Second}
	defer client.CloseIdleConnections()
	var group sync.WaitGroup
	latency := make(chan time.Duration, len(people)*2)
	failures := make(chan string, len(people)*2)
	started := time.Now()
	for _, person := range people {
		group.Add(1)
		go func(p player) {
			defer group.Done()
			for _, path := range []string{"/v1/characters/me", "/v1/dashboard"} {
				req, _ := http.NewRequest("GET", server.URL+path, nil)
				req.Header.Set("Authorization", "Bearer "+p.token)
				at := time.Now()
				response, err := client.Do(req)
				if err != nil {
					failures <- err.Error()
					continue
				}
				raw, err := io.ReadAll(response.Body)
				response.Body.Close()
				latency <- time.Since(at)
				if err != nil || response.StatusCode != 200 {
					failures <- fmt.Sprintf("%s status %d", path, response.StatusCode)
					continue
				}
				if path == "/v1/characters/me" {
					var body struct {
						Data struct {
							Actor string `json:"actor_id"`
						} `json:"data"`
					}
					if json.Unmarshal(raw, &body) != nil || body.Data.Actor != p.actor {
						failures <- "cross-player identity leak"
					}
				}
			}
		}(person)
	}
	group.Wait()
	close(latency)
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	samples := []time.Duration{}
	for elapsed := range latency {
		samples = append(samples, elapsed)
	}
	if len(samples) != 200 {
		t.Fatalf("completed %d/200 requests", len(samples))
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	t.Logf("LOCAL_BURST players=100 requests=200 total_ms=%d p50_ms=%d p95_ms=%d p99_ms=%d errors=%t; loopback, shared local PostgreSQL, no sustained/staging load claim", time.Since(started).Milliseconds(), samples[99].Milliseconds(), samples[189].Milliseconds(), samples[197].Milliseconds(), t.Failed())
}
