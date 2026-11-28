// read-profile is an operator-only, SELECT-only diagnostic for the three
// approved hosted fixtures. It never opens the application, migrates, seeds,
// starts a listener, writes a character or runs a worker.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"nusa/api/internal/economy"
	"nusa/api/internal/life"
	"os"
	"sort"
	"strings"
	"time"
)

type checkpoint struct {
	Origin   string   `json:"origin"`
	Actors   []string `json:"actors"`
	Subjects []string `json:"subjects"`
}
type compactDashboard interface {
	Dashboard(context.Context, string, time.Time) (map[string]any, error)
}

func run(label string) error {
	u, err := url.Parse(os.Getenv("NUSA_STAGING_PROFILE_DATABASE_URL"))
	if err != nil || u.User == nil || (u.Scheme != "postgresql" && u.Scheme != "postgres") || u.Hostname() != "aws-0-eu-west-1.pooler.supabase.com" || u.Path != "/postgres" || u.User.Username() != "nusa_worker_staging.hedaedikezigythywwsj" {
		return errors.New("staging_read_profile_wrong_target")
	}
	q := u.Query()
	q.Set("sslmode", "verify-full")
	q.Set("sslrootcert", os.Getenv("NUSA_STAGING_CA_CERT_PATH"))
	u.RawQuery = q.Encode()
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return errors.New("staging_read_profile_configuration_failed")
	}
	cfg.MaxConns = 1
	cfg.ConnConfig.ConnectTimeout = 15 * time.Second
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET SESSION default_transaction_read_only=on")
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return errors.New("staging_read_profile_connect_failed")
	}
	defer pool.Close()
	connection, err := pool.Acquire(ctx)
	if err != nil {
		return errors.New("staging_read_profile_connect_failed")
	}
	transport, ok := connection.Conn().PgConn().Conn().(*tls.Conn)
	verified := ok && transport.ConnectionState().HandshakeComplete && len(transport.ConnectionState().VerifiedChains) > 0
	connection.Release()
	if !verified {
		return errors.New("staging_read_profile_verified_tls_required")
	}
	var identity, readOnly string
	if err = pool.QueryRow(ctx, "SELECT current_user,current_setting('default_transaction_read_only')").Scan(&identity, &readOnly); err != nil || identity != "nusa_worker_staging" || readOnly != "on" {
		return errors.New("staging_read_profile_runtime_role_required")
	}
	raw, err := os.ReadFile(os.Getenv("NUSA_STAGING_E2E_CHECKPOINT_PATH"))
	if err != nil {
		return errors.New("staging_read_profile_checkpoint_unavailable")
	}
	var state checkpoint
	if json.Unmarshal(raw, &state) != nil || state.Origin != "https://nusa-staging.vercel.app" || len(state.Actors) != 3 || len(state.Subjects) != 3 {
		return errors.New("staging_read_profile_fixture_required")
	}
	names := []string{"E2E Farmer 261102", "E2E Neighbor 261102", "E2E Member 261102"}
	var world string
	for i, actor := range state.Actors {
		var fixtureWorld string
		if err = pool.QueryRow(ctx, `SELECT c.world_id::text FROM game.characters c JOIN world.worlds w ON w.id=c.world_id JOIN social.residencies r ON r.actor_id=c.actor_id AND r.ended_at IS NULL JOIN world.regions v ON v.id=r.region_id WHERE c.actor_id=$1 AND c.auth_user_id=$2 AND c.display_name=$3 AND w.code='NUSA_ALPHA' AND v.code='SUMBERJATI'`, actor, state.Subjects[i], names[i]).Scan(&fixtureWorld); err != nil || (world != "" && world != fixtureWorld) {
			return errors.New("staging_read_profile_identity_mismatch")
		}
		world = fixtureWorld
	}
	e := &economy.Store{Pool: pool, World: world, Rules: economy.DefaultRules()}
	l := &life.Service{Economy: e, World: world}
	timings := map[string][]int64{"economy": {}, "dashboard": {}}
	compact, hasCompact := any(l).(compactDashboard)
	for i := 0; i < 10; i++ {
		actor := state.Actors[i%3]
		start := time.Now()
		if _, err = e.View(ctx, actor, "", ""); err != nil {
			return errors.New("staging_read_profile_economy_failed")
		}
		timings["economy"] = append(timings["economy"], time.Since(start).Milliseconds())
		start = time.Now()
		if hasCompact {
			_, err = compact.Dashboard(ctx, actor, time.Now().UTC())
		} else {
			_, err = l.View(ctx, actor, time.Now().UTC())
		}
		if err != nil {
			return errors.New("staging_read_profile_dashboard_failed")
		}
		timings["dashboard"] = append(timings["dashboard"], time.Since(start).Milliseconds())
	}
	summary := map[string]any{}
	for name, values := range timings {
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		summary[name] = map[string]any{"count": len(values), "min_ms": values[0], "median_ms": values[4], "p95_ms": values[9], "max_ms": values[9]}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"checked_at": time.Now().UTC(), "label": label, "client_tls_verified": true, "session_read_only": true, "max_connections": 1, "fixture_accounts": 3, "compact_dashboard_available": hasCompact, "summary": summary, "limitation": "Direct SQL diagnostic from one operator network using scoped runtime role; no HTTP/JWT/BFF timing or representative load certification. Optional full-view runtime hooks are not attached."})
}

func main() {
	label := flag.String("label", "candidate", "baseline or candidate")
	flag.Parse()
	if (*label != "baseline" && *label != "candidate") || len(flag.Args()) != 0 {
		fmt.Fprintln(os.Stderr, "staging_read_profile_label_required")
		os.Exit(1)
	}
	if err := run(*label); err != nil {
		// Driver errors can include connection metadata. Print fixed codes only.
		message := err.Error()
		if !strings.HasPrefix(message, "staging_read_profile_") {
			message = "staging_read_profile_failed"
		}
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
}
