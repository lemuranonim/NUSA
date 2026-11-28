package postgres

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"nusa/api/internal/simulation/engine"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/domain"
)

//go:embed migrations/*.sql
var migrations embed.FS
var ErrVersionConflict = errors.New("immutable version differs from persisted configuration")

type Repository struct {
	Pool *pgxpool.Pool
	// TickHook coordinates an activated module in the same PostgreSQL transaction.
	TickHook func(context.Context, pgx.Tx, *domain.Snapshot) error
}
type TickRecord struct {
	Number       int64     `json:"tick_no"`
	Ruleset      string    `json:"ruleset_version"`
	InputVersion int64     `json:"input_state_version"`
	InputHash    string    `json:"input_hash"`
	Hash         string    `json:"state_hash"`
	CommittedAt  time.Time `json:"committed_at"`
}

func Open(ctx context.Context, url string) (*Repository, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("invalid PostgreSQL configuration")
	}
	cfg.MaxConns = 12
	if raw := os.Getenv("NUSA_DB_MAX_CONNS"); raw != "" {
		n, parseErr := strconv.Atoi(raw)
		if parseErr != nil || n < 1 || n > 40 {
			return nil, fmt.Errorf("NUSA_DB_MAX_CONNS must be between 1 and 40")
		}
		cfg.MaxConns = int32(n)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("PostgreSQL unavailable: %w", err)
	}
	return &Repository{Pool: pool}, nil
}
func (r *Repository) Close() { r.Pool.Close() }
func Retryable(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "40001" || pg.Code == "40P01")
}
func (r *Repository) retry(ctx context.Context, fn func() error) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		err = fn()
		if !Retryable(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 10 * time.Millisecond):
		}
	}
	return err
}
func (r *Repository) Migrate(ctx context.Context) error {
	return r.retry(ctx, func() error {
		tx, err := r.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(710312026)"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS world; CREATE TABLE IF NOT EXISTS world.schema_migrations(name text PRIMARY KEY, checksum text NOT NULL)"); err != nil {
			return err
		}
		entries, err := migrations.ReadDir("migrations")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			sql, err := migrations.ReadFile("migrations/" + entry.Name())
			if err != nil {
				return err
			}
			hash, _, _ := config.Hash(string(sql))
			var existing string
			err = tx.QueryRow(ctx, "SELECT checksum FROM world.schema_migrations WHERE name=$1", entry.Name()).Scan(&existing)
			if err == nil {
				if existing != hash {
					return ErrVersionConflict
				}
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err = tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("migration %s: %w", entry.Name(), err)
			}
			if _, err = tx.Exec(ctx, "INSERT INTO world.schema_migrations VALUES($1,$2)", entry.Name(), hash); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	})
}
func immutable(ctx context.Context, tx pgx.Tx, table, version string, value any) error {
	hash, b, err := config.Hash(value)
	if err != nil {
		return err
	}
	if table != "rulesets" && table != "seed_versions" {
		return fmt.Errorf("invalid config table")
	}
	if _, err = tx.Exec(ctx, "INSERT INTO world."+table+"(version,checksum,config) VALUES($1,$2,$3) ON CONFLICT(version) DO NOTHING", version, hash, b); err != nil {
		return err
	}
	var existing string
	if err = tx.QueryRow(ctx, "SELECT checksum FROM world."+table+" WHERE version=$1", version).Scan(&existing); err != nil {
		return err
	}
	if existing != hash {
		return ErrVersionConflict
	}
	return nil
}
func (r *Repository) Initialize(ctx context.Context, seed config.Seed, rules config.Rules, epoch time.Time) error {
	snapshot, err := seed.Snapshot(rules, epoch)
	if err != nil {
		return err
	}
	return r.retry(ctx, func() error {
		tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(710312027)"); err != nil {
			return err
		}
		if err = immutable(ctx, tx, "rulesets", rules.Version, rules); err != nil {
			return err
		}
		if err = immutable(ctx, tx, "seed_versions", seed.Version, seed); err != nil {
			return err
		}
		var id string
		err = tx.QueryRow(ctx, "SELECT id::text FROM world.worlds WHERE code=$1 FOR UPDATE", seed.Code).Scan(&id)
		if err == nil {
			current, err := load(ctx, tx, seed.Code, false)
			if err != nil {
				return err
			}
			if current.World.SeedVersion != seed.Version || current.World.RulesetVersion != rules.Version || current.World.Seed != seed.Value || current.World.TickSeconds != rules.TickSeconds {
				return ErrVersionConflict
			}
			if err = current.Validate(); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		w := snapshot.World
		if _, err = tx.Exec(ctx, "INSERT INTO world.worlds(id,code,name,seed,seed_version,ruleset_version,epoch_at,tick_seconds,status) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", w.ID, w.Code, w.Name, w.Seed, w.SeedVersion, w.RulesetVersion, w.EpochAt, w.TickSeconds, w.Status); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, reg := range snapshot.Regions {
			var parent any
			if reg.ParentID != "" {
				parent = reg.ParentID
			}
			batch.Queue("INSERT INTO world.regions(id,world_id,parent_region_id,code,name,region_type,specialty) VALUES($1,$2,$3,$4,$5,$6,$7)", reg.ID, reg.WorldID, parent, reg.Code, reg.Name, reg.Type, reg.Specialty)
		}
		for _, st := range snapshot.States {
			batch.Queue("INSERT INTO world.region_states(region_id,population,infrastructure,public_services,trust,welfare,weather,version) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", st.RegionID, st.Population, st.Infrastructure, st.PublicServices, st.Trust, st.Welfare, st.Weather, st.Version)
		}
		for _, c := range snapshot.Cohorts {
			batch.Queue("INSERT INTO world.population_cohorts VALUES($1,$2,$3,$4,$5,$6,$7)", c.RegionID, c.Group, c.Headcount, c.WorkingAge, c.Employed, c.Skill, c.Income)
		}
		for _, resource := range snapshot.Resources {
			batch.Queue("INSERT INTO world.region_resources VALUES($1,$2,$3,$4,$5,$6)", resource.RegionID, resource.Code, resource.Kind, resource.Quantity, resource.Capacity, resource.Regeneration)
		}
		for _, stock := range snapshot.Stocks {
			batch.Queue("INSERT INTO world.region_stocks VALUES($1,$2,$3,$4)", stock.RegionID, stock.Sector, stock.Commodity, stock.Quantity)
		}
		if err = tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
}
func load(ctx context.Context, tx pgx.Tx, code string, lock bool) (domain.Snapshot, error) {
	s := domain.Snapshot{Regions: []domain.Region{}, States: []domain.RegionState{}, Cohorts: []domain.Cohort{}, Resources: []domain.Resource{}, Stocks: []domain.Stock{}}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	w := &s.World
	err := tx.QueryRow(ctx, "SELECT id::text,code,name,seed,seed_version,ruleset_version,epoch_at,tick_seconds,last_tick_no,state_version,status FROM world.worlds WHERE code=$1"+suffix, code).Scan(&w.ID, &w.Code, &w.Name, &w.Seed, &w.SeedVersion, &w.RulesetVersion, &w.EpochAt, &w.TickSeconds, &w.LastTick, &w.Version, &w.Status)
	if err != nil {
		return s, err
	}
	rows, err := tx.Query(ctx, "SELECT id::text,world_id::text,COALESCE(parent_region_id::text,''),code,name,region_type,specialty FROM world.regions WHERE world_id=$1 ORDER BY code", w.ID)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var v domain.Region
		if err = rows.Scan(&v.ID, &v.WorldID, &v.ParentID, &v.Code, &v.Name, &v.Type, &v.Specialty); err != nil {
			rows.Close()
			return s, err
		}
		s.Regions = append(s.Regions, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	rows, err = tx.Query(ctx, "SELECT s.region_id::text,s.population,s.infrastructure,s.public_services,s.trust,s.welfare,s.weather,s.version FROM world.region_states s JOIN world.regions r ON r.id=s.region_id WHERE r.world_id=$1 ORDER BY s.region_id", w.ID)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var v domain.RegionState
		if err = rows.Scan(&v.RegionID, &v.Population, &v.Infrastructure, &v.PublicServices, &v.Trust, &v.Welfare, &v.Weather, &v.Version); err != nil {
			rows.Close()
			return s, err
		}
		s.States = append(s.States, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	rows, err = tx.Query(ctx, "SELECT c.region_id::text,c.group_code,c.headcount,c.working_age_count,c.employed_count,c.skill_index,c.income_index FROM world.population_cohorts c JOIN world.regions r ON r.id=c.region_id WHERE r.world_id=$1 ORDER BY c.region_id,c.group_code", w.ID)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var v domain.Cohort
		if err = rows.Scan(&v.RegionID, &v.Group, &v.Headcount, &v.WorkingAge, &v.Employed, &v.Skill, &v.Income); err != nil {
			rows.Close()
			return s, err
		}
		s.Cohorts = append(s.Cohorts, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	rows, err = tx.Query(ctx, "SELECT c.region_id::text,c.resource_code,c.kind,c.quantity,c.max_quantity,c.regeneration_per_tick FROM world.region_resources c JOIN world.regions r ON r.id=c.region_id WHERE r.world_id=$1 ORDER BY c.region_id,c.resource_code", w.ID)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var v domain.Resource
		if err = rows.Scan(&v.RegionID, &v.Code, &v.Kind, &v.Quantity, &v.Capacity, &v.Regeneration); err != nil {
			rows.Close()
			return s, err
		}
		s.Resources = append(s.Resources, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	rows, err = tx.Query(ctx, "SELECT c.region_id::text,c.owner_sector,c.commodity_code,c.quantity FROM world.region_stocks c JOIN world.regions r ON r.id=c.region_id WHERE r.world_id=$1 ORDER BY c.region_id,c.owner_sector,c.commodity_code", w.ID)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var v domain.Stock
		if err = rows.Scan(&v.RegionID, &v.Sector, &v.Commodity, &v.Quantity); err != nil {
			rows.Close()
			return s, err
		}
		s.Stocks = append(s.Stocks, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	return s.Canonical(), s.Validate()
}
func (r *Repository) Current(ctx context.Context, code string) (domain.Snapshot, error) {
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Snapshot{}, err
	}
	defer tx.Rollback(ctx)
	s, err := load(ctx, tx, code, false)
	if err != nil {
		return s, err
	}
	return s, tx.Commit(ctx)
}
func (r *Repository) CommitNext(ctx context.Context, code string, now time.Time) (bool, TickRecord, error) {
	var committed bool
	var record TickRecord
	err := r.retry(ctx, func() error {
		committed = false
		record = TickRecord{}
		tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		current, err := load(ctx, tx, code, true)
		if err != nil {
			return err
		}
		w := current.World
		if w.DueTicks(now) <= w.LastTick {
			return nil
		}
		var b []byte
		if err = tx.QueryRow(ctx, "SELECT config FROM world.rulesets WHERE version=$1", w.RulesetVersion).Scan(&b); err != nil {
			return err
		}
		var rules config.Rules
		if err = json.Unmarshal(b, &rules); err != nil {
			return err
		}
		result, err := engine.Calculate(current, rules, w.LastTick+1)
		if err != nil {
			return err
		}
		next := result.State
		if r.TickHook != nil {
			if err = r.TickHook(ctx, tx, &next); err != nil {
				return err
			}
			if err = next.Validate(); err != nil {
				return err
			}
			result.StateHash, err = next.Hash()
			if err != nil {
				return err
			}
		}
		batch := &pgx.Batch{}
		for _, resource := range next.Resources {
			batch.Queue("UPDATE world.region_resources SET quantity=$3 WHERE region_id=$1 AND resource_code=$2", resource.RegionID, resource.Code, resource.Quantity)
		}
		for _, st := range next.States {
			batch.Queue("UPDATE world.region_states SET weather=$2,version=$3,welfare=$4,trust=$5 WHERE region_id=$1", st.RegionID, st.Weather, st.Version, st.Welfare, st.Trust)
			batch.Queue("INSERT INTO world.region_metric_history(region_id,tick_no,population,infrastructure,public_services,trust,welfare,weather,state_version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", st.RegionID, next.World.LastTick, st.Population, st.Infrastructure, st.PublicServices, st.Trust, st.Welfare, st.Weather, st.Version)
		}
		if err = tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		record = TickRecord{Number: next.World.LastTick, Ruleset: rules.Version, InputVersion: w.Version, InputHash: result.InputHash, Hash: result.StateHash}
		if err = tx.QueryRow(ctx, "INSERT INTO world.simulation_ticks(world_id,tick_no,ruleset_version,seed_version,input_state_version,input_hash,state_hash) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING committed_at", w.ID, record.Number, w.RulesetVersion, w.SeedVersion, w.Version, record.InputHash, record.Hash).Scan(&record.CommittedAt); err != nil {
			return err
		}
		record.CommittedAt = record.CommittedAt.UTC()
		if _, err = tx.Exec(ctx, "UPDATE world.worlds SET last_tick_no=$2,state_version=$3 WHERE id=$1", w.ID, next.World.LastTick, next.World.Version); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"world_id": w.ID, "tick_no": record.Number, "state_hash": record.Hash})
		if _, err = tx.Exec(ctx, "INSERT INTO world.outbox_events(event_id,world_id,tick_no,event_type,payload) VALUES($1,$2,$3,'WORLD_TICK_COMMITTED',$4)", w.ID+":"+fmt.Sprint(record.Number), w.ID, record.Number, payload); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		committed = true
		return nil
	})
	return committed, record, err
}
func (r *Repository) Rules(ctx context.Context, version string) (config.Rules, error) {
	var b []byte
	var rules config.Rules
	err := r.Pool.QueryRow(ctx, "SELECT config FROM world.rulesets WHERE version=$1", version).Scan(&b)
	if err != nil {
		return rules, err
	}
	err = json.Unmarshal(b, &rules)
	if err != nil {
		return rules, err
	}
	return rules, rules.Validate()
}
func (r *Repository) Ticks(ctx context.Context, code string, limit int) ([]TickRecord, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := r.Pool.Query(ctx, "SELECT t.tick_no,t.ruleset_version,t.input_state_version,t.input_hash,t.state_hash,t.committed_at FROM world.simulation_ticks t JOIN world.worlds w ON w.id=t.world_id WHERE w.code=$1 ORDER BY t.tick_no DESC LIMIT $2", code, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TickRecord{}
	for rows.Next() {
		var v TickRecord
		if err = rows.Scan(&v.Number, &v.Ruleset, &v.InputVersion, &v.InputHash, &v.Hash, &v.CommittedAt); err != nil {
			return nil, err
		}
		v.CommittedAt = v.CommittedAt.UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) PendingOutbox(ctx context.Context, code string) (int64, error) {
	var n int64
	err := r.Pool.QueryRow(ctx, "SELECT count(*) FROM world.outbox_events o JOIN world.worlds w ON w.id=o.world_id WHERE w.code=$1 AND o.published_at IS NULL", code).Scan(&n)
	return n, err
}
func (r *Repository) History(ctx context.Context, id string) ([]domain.RegionState, error) {
	rows, err := r.Pool.Query(ctx, "SELECT region_id::text,population,infrastructure,public_services,trust,welfare,weather,state_version FROM world.region_metric_history WHERE region_id=$1 ORDER BY tick_no DESC LIMIT 30", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.RegionState{}
	for rows.Next() {
		var v domain.RegionState
		if err = rows.Scan(&v.RegionID, &v.Population, &v.Infrastructure, &v.PublicServices, &v.Trust, &v.Welfare, &v.Weather, &v.Version); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Exposed only for diagnostics/tests; all SQL identifiers above are fixed literals.
func MigrationNames() []string {
	entries, _ := migrations.ReadDir("migrations")
	out := []string{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}
