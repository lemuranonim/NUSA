package runtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"log/slog"
	"nusa/api/internal/character"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"nusa/api/internal/life"
	"nusa/api/internal/ops"
	"nusa/api/internal/platform/security"
	"nusa/api/internal/social"
	"nusa/api/internal/world/application"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
	"nusa/api/internal/world/postgres"
	"os"
	"strings"
	"time"
)

type Config struct {
	Mode, DatabaseURL, Listen, Origins, SupabaseURL, PublishableKey, BroadcastSecret string
	RealtimeEnabled                                                                  bool
}

func Environment() Config {
	mode := os.Getenv("NUSA_MODE")
	if mode == "" {
		mode = "development"
	}
	db := os.Getenv("WORLD_DATABASE_URL")
	if db == "" {
		db = os.Getenv("DATABASE_URL")
	}
	listen := os.Getenv("WORLD_LISTEN")
	if listen == "" {
		if p := os.Getenv("PORT"); p != "" {
			listen = ":" + p
		} else {
			listen = "127.0.0.1:8081"
		}
	}
	return Config{Mode: mode, DatabaseURL: db, Listen: listen, Origins: os.Getenv("ALLOWED_ORIGINS"), SupabaseURL: strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"), PublishableKey: os.Getenv("SUPABASE_PUBLISHABLE_KEY"), BroadcastSecret: os.Getenv("SUPABASE_BROADCAST_SECRET"), RealtimeEnabled: os.Getenv("NUSA_REALTIME_ENABLED") == "true"}
}

type App struct {
	Config     Config
	Repo       *postgres.Repository
	World      string
	Logger     *slog.Logger
	Economy    *economy.Store
	Governance *governance.Service
	Social     *social.Service
	Life       *life.Service
	Character  *character.Service
	Simulation *application.Service
	Scheduler  *ops.Scheduler
	Dispatcher *ops.Dispatcher
	Verifier   *security.Verifier
}

func RandomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure random source unavailable")
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func Open(ctx context.Context, c Config, migrate bool) (*App, error) {
	policy, err := security.NewPolicy(c.Mode, c.Origins)
	if err != nil {
		return nil, err
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("WORLD_DATABASE_URL is required")
	}
	if c.PublishableKey != "" && !security.PublishableKey(c.PublishableKey) {
		return nil, errors.New("SUPABASE_PUBLISHABLE_KEY must be a publishable or legacy anon key, never a server secret")
	}
	repo, err := postgres.Open(ctx, c.DatabaseURL)
	if err != nil {
		return nil, err
	}
	good := false
	defer func() {
		if !good {
			repo.Close()
		}
	}()
	if migrate {
		if err = repo.Migrate(ctx); err != nil {
			return nil, err
		}
	}
	if c.Mode == "production" && !migrate {
		var elevated bool
		if err = repo.Pool.QueryRow(ctx, "SELECT rolsuper OR rolcreatedb OR rolcreaterole OR has_schema_privilege(current_user,'world','CREATE') FROM pg_roles WHERE rolname=current_user").Scan(&elevated); err != nil {
			return nil, err
		}
		if elevated {
			return nil, errors.New("production runtime requires a non-owner database role without schema privileges")
		}
	}
	seed, rules, err := config.Load()
	if err != nil {
		return nil, err
	}
	if migrate {
		epoch := time.Now().UTC().Truncate(time.Second)
		if raw := os.Getenv("NUSA_WORLD_EPOCH"); raw != "" {
			epoch, err = time.Parse(time.RFC3339, raw)
			if err != nil {
				return nil, errors.New("invalid NUSA_WORLD_EPOCH")
			}
		}
		if err = repo.Initialize(ctx, seed, rules, epoch); err != nil {
			return nil, err
		}
	}
	snapshot, err := repo.Current(ctx, seed.Code)
	if err != nil {
		return nil, fmt.Errorf("world must be migrated and seeded before runtime starts: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	e := &economy.Store{Pool: repo.Pool, World: snapshot.World.ID, Rules: economy.DefaultRules(), Security: policy}
	if err = e.Initialize(ctx, snapshot); err != nil {
		return nil, err
	}
	g := &governance.Service{Economy: e, WorldRepo: repo, World: snapshot.World.ID, Rules: governance.DefaultRules()}
	if err = g.Initialize(ctx, snapshot, time.Now().UTC()); err != nil {
		return nil, err
	}
	g.Attach()
	s := &social.Service{Economy: e, Governance: g, WorldRepo: repo, World: snapshot.World.ID, Rules: social.DefaultRules()}
	if err = s.Initialize(ctx, snapshot, time.Now().UTC()); err != nil {
		return nil, err
	}
	s.Attach()
	l := &life.Service{Economy: e, World: snapshot.World.ID}
	if !policy.Production {
		l.Legacy = life.LoadLegacy("../../.data")
	}
	if err = l.Initialize(ctx, time.Now().UTC()); err != nil {
		return nil, err
	}
	l.Attach()
	// Initialized characters need only a fresh eligibility check on GET/HEAD.
	// Energy is projected by read models and persisted by commands. Avoid two
	// world-locking profile initialization transactions on every dashboard poll.
	// Missing/suspended profiles retain the existing checked repair/denial path.
	e.ReadActivity = func(ctx context.Context, actor string, at time.Time) error {
		var ready bool
		err := e.Pool.QueryRow(ctx, `SELECT EXISTS(
 SELECT 1 FROM core.actors a
 JOIN governance.citizens c ON c.actor_id=a.id AND NOT c.suspended
 JOIN life.profiles l ON l.actor_id=a.id AND l.world_id=a.world_id
 JOIN social.profiles s ON s.actor_id=a.id AND s.world_id=a.world_id
 WHERE a.world_id=$1 AND a.id=$2 AND a.kind='player' AND a.status='active')`, e.World, actor).Scan(&ready)
		if err != nil || ready {
			return err
		}
		return e.Activity(ctx, actor, at)
	}
	repo.TickHook = func(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
		if err := g.BeforeTick(ctx, tx, next); err != nil {
			return err
		}
		if err := e.Tick(ctx, tx, next); err != nil {
			return err
		}
		if err := g.AfterTick(ctx, tx, next); err != nil {
			return err
		}
		return s.Tick(ctx, tx, next)
	}
	app := &App{Config: c, Repo: repo, World: snapshot.World.ID, Logger: logger, Economy: e, Governance: g, Social: s, Life: l, Character: &character.Service{Economy: e, WorldCode: seed.Code}, Simulation: &application.Service{Repo: repo, Code: seed.Code, Logger: logger}, Verifier: &security.Verifier{URL: c.SupabaseURL, PublishableKey: c.PublishableKey}}
	app.Dispatcher = &ops.Dispatcher{Pool: repo.Pool, World: app.World, URL: c.SupabaseURL, Secret: c.BroadcastSecret}
	app.Scheduler = &ops.Scheduler{Pool: repo.Pool, World: app.World, Owner: RandomID(), Handler: app.HandleJob}
	good = true
	return app, nil
}
func (a *App) HandleJob(ctx context.Context, kind string, at time.Time) error {
	switch kind {
	case "world_tick":
		n, err := a.Simulation.RunDue(ctx, at)
		if err != nil {
			return err
		}
		if n == 0 {
			var exists bool
			if err = a.Repo.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM ops.simulation_snapshots s JOIN world.worlds w ON w.id=s.world_id AND w.last_tick_no=s.tick_no WHERE s.world_id=$1)", a.World).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return nil
			}
		}
		snapshot, err := a.Repo.Current(ctx, a.Simulation.Code)
		if err != nil {
			return err
		}
		hash, err := snapshot.Hash()
		if err != nil {
			return err
		}
		raw, err := json.Marshal(snapshot.Canonical())
		if err != nil {
			return err
		}
		_, err = a.Repo.Pool.Exec(ctx, "INSERT INTO ops.simulation_snapshots(world_id,tick_no,state_hash,snapshot) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", a.World, snapshot.World.LastTick, hash, raw)
		return err
	case "scheduled_actions":
		if err := a.Economy.CompleteDue(ctx, at); err != nil {
			return err
		}
		if err := a.Governance.Run(ctx, at); err != nil {
			return err
		}
		if err := a.Social.Run(ctx, at); err != nil {
			return err
		}
		return a.Life.Run(ctx, at)
	case "outbox":
		if err := a.Economy.PublishEvents(ctx); err != nil {
			return err
		}
		return a.Dispatcher.Run(ctx, at)
	}
	return errors.New("unknown_job")
}
func (a *App) Work(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := a.Scheduler.Run(ctx, "all", time.Now().UTC()); err != nil && ctx.Err() == nil {
			a.Logger.Error("worker_failed", "code", "handler_failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
