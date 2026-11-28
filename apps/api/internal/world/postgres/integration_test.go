package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"nusa/api/internal/world/application"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
	worldhttp "nusa/api/internal/world/httpapi"
	"nusa/api/internal/world/postgres"
)

type fixtureDB struct {
	repo  *postgres.Repository
	url   string
	seed  config.Seed
	rules config.Rules
	epoch time.Time
}

func fixture(t *testing.T) fixtureDB {
	t.Helper()
	adminURL := os.Getenv("WORLD_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("set WORLD_TEST_DATABASE_URL or run npm run test:world:integration")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("nusa_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	connection := u.String()
	repo, err := postgres.Open(ctx, connection)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		repo.Close()
		if !strings.HasPrefix(name, "nusa_test_") {
			panic("refusing cleanup of non-test database")
		}
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Errorf("test database cleanup: %v", err)
		}
		admin.Close()
	})
	if err = repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	seed, rules, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	epoch := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if err = repo.Initialize(ctx, seed, rules, epoch); err != nil {
		t.Fatal(err)
	}
	return fixtureDB{repo, connection, seed, rules, epoch}
}
func current(t *testing.T, f fixtureDB) domain.Snapshot {
	t.Helper()
	s, err := f.repo.Current(context.Background(), f.seed.Code)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func count(t *testing.T, f fixtureDB, table string) int64 {
	t.Helper()
	allowed := map[string]bool{"simulation_ticks": true, "outbox_events": true, "regions": true, "region_metric_history": true}
	if !allowed[table] {
		t.Fatal("invalid test table")
	}
	var n int64
	if err := f.repo.Pool.QueryRow(context.Background(), "SELECT count(*) FROM world."+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
func TestPostgresMigrationsSeedAndIntegrity(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	s := current(t, f)
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if count(t, f, "regions") != 9 || len(s.Cohorts) != 16 || len(s.Resources) != 20 || len(s.Stocks) != 20 {
		t.Fatal("relational seed incomplete")
	}
	before, _ := s.Hash()
	if err := f.repo.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Initialize(ctx, f.seed, f.rules, f.epoch.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	after := current(t, f)
	hash, _ := after.Hash()
	if hash != before || !after.World.EpochAt.Equal(f.epoch) {
		t.Fatal("restart reset seed or epoch")
	}
	for _, statement := range []string{
		"UPDATE world.region_resources SET quantity=-1 WHERE resource_code='WATER'",
		"UPDATE world.population_cohorts SET headcount=headcount+1 WHERE group_code='AGRICULTURE'",
		"UPDATE world.population_cohorts SET employed_count=working_age_count+1 WHERE group_code='AGRICULTURE'",
		"UPDATE world.regions SET parent_region_id=(SELECT id FROM world.regions WHERE code='SAMUDRA') WHERE code='SUMBERJATI'",
		"UPDATE world.rulesets SET checksum='modified'",
		"UPDATE world.seed_versions SET checksum='modified'",
	} {
		if _, err := f.repo.Pool.Exec(ctx, statement); err == nil {
			t.Fatalf("database accepted invalid mutation: %s", statement)
		}
	}
	bad := f.seed
	bad.Name = "Silently changed seed"
	if err := f.repo.Initialize(ctx, bad, f.rules, f.epoch); err == nil {
		t.Fatal("modified seed version accepted")
	}
	unchanged, _ := current(t, f).Hash()
	if unchanged != before {
		t.Fatal("failed integrity checks changed state")
	}
}
func TestPostgres100ConcurrentTickAttemptsCommitOnce(t *testing.T) {
	f := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := make(chan struct{})
	var wg sync.WaitGroup
	var commits atomic.Int32
	errors := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, _, err := f.repo.CommitNext(ctx, f.seed.Code, f.epoch.Add(6*time.Hour))
			if err != nil {
				errors <- err
			}
			if ok {
				commits.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	if commits.Load() != 1 || count(t, f, "simulation_ticks") != 1 || count(t, f, "outbox_events") != 1 {
		t.Fatal("duplicate tick state effect")
	}
	if s := current(t, f); s.World.LastTick != 1 || s.World.Version != 1 {
		t.Fatal("world version advanced twice")
	}
	if _, err := f.repo.Pool.Exec(ctx, "INSERT INTO world.simulation_ticks SELECT * FROM world.simulation_ticks"); err == nil {
		t.Fatal("duplicate tick constraint not enforced")
	}
}
func TestPostgresCrashRollbackAndWorkerRestart(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	before, _ := current(t, f).Hash()
	_, err := f.repo.Pool.Exec(ctx, "CREATE FUNCTION world.test_abort_tick() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'simulated crash before commit'; END $$; CREATE TRIGGER test_abort BEFORE INSERT ON world.simulation_ticks FOR EACH ROW EXECUTE FUNCTION world.test_abort_tick()")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.repo.CommitNext(ctx, f.seed.Code, f.epoch.Add(6*time.Hour)); err == nil {
		t.Fatal("fault injection did not abort")
	}
	after, _ := current(t, f).Hash()
	if before != after || count(t, f, "simulation_ticks") != 0 || count(t, f, "outbox_events") != 0 || count(t, f, "region_metric_history") != 0 {
		t.Fatal("uncommitted effects survived crash")
	}
	if _, err = f.repo.Pool.Exec(ctx, "DROP TRIGGER test_abort ON world.simulation_ticks; DROP FUNCTION world.test_abort_tick()"); err != nil {
		t.Fatal(err)
	}
	ok, record, err := f.repo.CommitNext(ctx, f.seed.Code, f.epoch.Add(6*time.Hour))
	if err != nil || !ok {
		t.Fatalf("retry failed: %v", err)
	}
	f.repo.Close()
	reopened, err := postgres.Open(ctx, f.url)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	f.repo = reopened
	if err = f.repo.Initialize(ctx, f.seed, f.rules, time.Now()); err != nil {
		t.Fatal(err)
	}
	ok, _, err = f.repo.CommitNext(ctx, f.seed.Code, f.epoch.Add(6*time.Hour))
	if err != nil || ok {
		t.Fatal("lost acknowledgement replay duplicated state")
	}
	hash, _ := current(t, f).Hash()
	if hash != record.Hash || count(t, f, "simulation_ticks") != 1 {
		t.Fatal("restart changed committed state")
	}
}
func TestPostgresDeterministicReplay120Ticks(t *testing.T) {
	a, b := fixture(t), fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	previous, _ := current(t, a).Hash()
	for n := int64(1); n <= 120; n++ {
		now := a.epoch.Add(time.Duration(n) * 6 * time.Hour)
		ca, ra, err := a.repo.CommitNext(ctx, a.seed.Code, now)
		if err != nil || !ca {
			t.Fatalf("tick %d: %v", n, err)
		}
		cb, rb, err := b.repo.CommitNext(ctx, b.seed.Code, now)
		if err != nil || !cb {
			t.Fatalf("replay %d: %v", n, err)
		}
		if ra.Hash != rb.Hash || ra.InputHash != rb.InputHash || ra.InputHash != previous {
			t.Fatalf("hash chain mismatch at tick %d", n)
		}
		previous = ra.Hash
	}
	if count(t, a, "simulation_ticks") != 120 || count(t, b, "outbox_events") != 120 {
		t.Fatal("missing durable tick/outbox record")
	}
	if err := current(t, a).Validate(); err != nil {
		t.Fatal(err)
	}
}
func TestPostgresCatchupAndPause(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	service := application.Service{Repo: f.repo, Code: f.seed.Code}
	for _, expected := range []int{4, 4, 2, 0} {
		n, err := service.RunDue(ctx, f.epoch.Add(60*time.Hour))
		if err != nil || n != expected {
			t.Fatalf("catchup got %d expected %d: %v", n, expected, err)
		}
	}
	if service.Metrics.Committed.Load() != 10 {
		t.Fatal("incorrect committed metric")
	}
	if _, err := f.repo.Pool.Exec(ctx, "UPDATE world.worlds SET status='paused'"); err != nil {
		t.Fatal(err)
	}
	n, err := service.RunDue(ctx, f.epoch.Add(120*time.Hour))
	if err != nil || n != 0 {
		t.Fatal("paused world advanced")
	}
}
func TestPostgresSchedulerRunsDueTick(t *testing.T) {
	f := fixture(t)
	service := application.Service{Repo: f.repo, Code: f.seed.Code}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); service.Work(ctx, 20*time.Millisecond) }()
	deadline := time.Now().Add(5 * time.Second)
	for service.Metrics.Committed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if service.Metrics.Committed.Load() == 0 {
		t.Fatal("scheduler never committed a due tick")
	}
	if err := current(t, f).Validate(); err != nil {
		t.Fatal(err)
	}
}
func TestPostgresReadAPI(t *testing.T) {
	f := fixture(t)
	if ok, _, err := f.repo.CommitNext(context.Background(), f.seed.Code, f.epoch.Add(6*time.Hour)); err != nil || !ok {
		t.Fatalf("seed API tick: %v", err)
	}
	handler := worldhttp.New(&application.Service{Repo: f.repo, Code: f.seed.Code})
	for _, tt := range []struct {
		method, path string
		status       int
	}{{"GET", "/v1/health", 200}, {"GET", "/v1/ready", 200}, {"GET", "/v1/worlds/current", 200}, {"GET", "/v1/worlds/current/ticks", 200}, {"GET", "/v1/regions", 200}, {"GET", "/v1/regions?type=village", 200}, {"GET", "/v1/regions/SUMBERJATI/overview", 200}, {"GET", "/v1/regions/PUSPASARI/resources", 200}, {"GET", "/v1/regions/SUMBERJATI/history", 200}, {"GET", "/v1/regions/unknown", 404}, {"POST", "/v1/worlds/current", 405}, {"GET", "/metrics", 200}} {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			if out.Code != tt.status {
				t.Fatalf("%s returned %d: %s", tt.path, out.Code, out.Body.String())
			}
			if tt.path == "/v1/worlds/current" && tt.method == "GET" {
				var v struct {
					Population  int64 `json:"npc_total"`
					Settlements int   `json:"settlement_count"`
				}
				if err := json.Unmarshal(out.Body.Bytes(), &v); err != nil || v.Population != 10100 || v.Settlements != 4 {
					t.Fatal("invalid world read contract")
				}
			}
			if tt.path == "/metrics" {
				b, _ := io.ReadAll(out.Result().Body)
				if !strings.Contains(string(b), "world_tick_lag_seconds") {
					t.Fatal("missing operational metrics")
				}
			}
			if tt.path == "/v1/worlds/current/ticks" {
				var v struct {
					Ticks []postgres.TickRecord `json:"ticks"`
				}
				if err := json.Unmarshal(out.Body.Bytes(), &v); err != nil || len(v.Ticks) != 1 || v.Ticks[0].CommittedAt.Location() != time.UTC {
					t.Fatal("tick API must expose a committed UTC timestamp")
				}
			}
		})
	}
}
