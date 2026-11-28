package life

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"nusa/api/internal/world/domain"
	"time"
)

var ErrEnergy = economy.ErrEnergy

type Service struct {
	Economy *economy.Store
	World   string
	Legacy  *LegacyArchive
}
type Rules struct {
	Version        string `json:"version"`
	Regen          int    `json:"energy_per_minute"`
	HarvestSeconds int    `json:"harvest_seconds"`
	LearnSeconds   int    `json:"learn_seconds"`
	Tuition        int64  `json:"tuition_minor"`
	HarvestDaily   int    `json:"harvest_daily_limit"`
	PauseWorkRegen bool   `json:"pause_energy_during_work,omitempty"`
}

func previousRuleset() Rules {
	return Rules{Version: "0.5.1-life.1", Regen: 5, HarvestSeconds: 180, LearnSeconds: 120, Tuition: 30, HarvestDaily: 4}
}
func Ruleset() Rules {
	r := previousRuleset()
	r.Version, r.PauseWorkRegen = "0.5.2-life.1", true
	return r
}
func id(v string) string { return domain.StableID("life:" + v) }
func (s *Service) active(ctx context.Context, tx pgx.Tx, a string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM economy.actors a JOIN governance.citizens c ON c.actor_id=a.id WHERE a.world_id=$1 AND a.id=$2 AND a.kind='player' AND NOT c.suspended)`, s.World, a).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return economy.ErrForbidden
	}
	return nil
}
func (s *Service) ensure(ctx context.Context, tx pgx.Tx, a string, now time.Time) error {
	if err := s.active(ctx, tx, a); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO life.profiles(actor_id,world_id,energy_at) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", a, s.World, now.UTC()); err != nil {
		return err
	}
	// Process server time once, retaining fractional recovery separately. Work
	// pauses are derived from funded immutable contracts/costs, including jobs
	// completed while offline. Intervals from before activation are unchanged.
	_, err := tx.Exec(ctx, `WITH elapsed AS (
 SELECT p.actor_id,`+recoveryMicrosecondsSQL(2)+` AS recovery_us
 FROM life.profiles p WHERE p.actor_id=$1
) UPDATE life.profiles p SET
 energy=LEAST(100,p.energy+LEAST(20,e.recovery_us/60000000)::integer*5),
 energy_remainder_us=e.recovery_us%60000000,energy_at=GREATEST(p.energy_at,$2::timestamptz)
 FROM elapsed e WHERE p.actor_id=e.actor_id`, a, now.UTC())
	return err
}
func (s *Service) Initialize(ctx context.Context, now time.Time) error {
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		raw, _ := json.Marshal(Ruleset())
		sum := sha256.Sum256(raw)
		checksum := hex.EncodeToString(sum[:])
		if _, err := tx.Exec(ctx, "INSERT INTO life.rulesets VALUES($1,$2,$3) ON CONFLICT DO NOTHING", Ruleset().Version, checksum, raw); err != nil {
			return err
		}
		var saved string
		if err := tx.QueryRow(ctx, "SELECT checksum FROM life.rulesets WHERE version=$1", Ruleset().Version).Scan(&saved); err != nil {
			return err
		}
		if checksum != saved {
			return economy.ErrConflict
		}
		var version string
		if _, err := tx.Exec(ctx, "INSERT INTO life.states(world_id,ruleset_version,activated_at,work_recovery_from) VALUES($1,$2,$3,$3) ON CONFLICT DO NOTHING", s.World, Ruleset().Version, now.UTC()); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT ruleset_version FROM life.states WHERE world_id=$1", s.World).Scan(&version); err != nil {
			return err
		}
		if version != Ruleset().Version {
			previous, _ := json.Marshal(previousRuleset())
			previousSum := sha256.Sum256(previous)
			var previousChecksum string
			if err := tx.QueryRow(ctx, "SELECT checksum FROM life.rulesets WHERE version=$1", version).Scan(&previousChecksum); err != nil {
				return err
			}
			if version != previousRuleset().Version || previousChecksum != hex.EncodeToString(previousSum[:]) {
				return economy.ErrConflict
			}
			if _, err := tx.Exec(ctx, "UPDATE life.states SET ruleset_version=$2,work_recovery_from=$3 WHERE world_id=$1", s.World, Ruleset().Version, now.UTC()); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO life.profiles(actor_id,world_id,energy_at) SELECT a.id,a.world_id,$2 FROM economy.actors a WHERE a.world_id=$1 AND a.kind='player' ON CONFLICT DO NOTHING`, s.World, now.UTC())
		return err
	})
}
func (s *Service) Attach() {
	created := s.Economy.CharacterCreated
	s.Economy.CharacterCreated = func(ctx context.Context, tx pgx.Tx, a string, n time.Time) error {
		if created != nil {
			if err := created(ctx, tx, a, n); err != nil {
				return err
			}
		}
		return s.ensure(ctx, tx, a, n)
	}
	previous := s.Economy.Activity
	s.Economy.Activity = func(ctx context.Context, a string, n time.Time) error {
		if previous != nil {
			if err := previous(ctx, a, n); err != nil {
				return err
			}
		}
		return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error { return s.ensure(ctx, tx, a, n) })
	}
	busy := s.Economy.PublicWorkBusy
	s.Economy.PublicWorkBusy = func(ctx context.Context, tx pgx.Tx, a string) (bool, error) {
		if busy != nil {
			ok, err := busy(ctx, tx, a)
			if ok || err != nil {
				return ok, err
			}
		}
		var ok bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM life.jobs WHERE actor_id=$1 AND status='running') OR EXISTS(SELECT 1 FROM economy.employment_contracts WHERE employee_id=$1 AND status='running')`, a).Scan(&ok)
		return ok, err
	}
	s.Economy.PersonalAction = s.spend
	s.Economy.CharacterLevel = func(ctx context.Context, tx pgx.Tx, a string) (int, error) {
		var level int
		err := tx.QueryRow(ctx, "SELECT COALESCE((SELECT 1+xp/100 FROM life.profiles WHERE actor_id=$1),(SELECT level FROM governance.citizens WHERE actor_id=$1),1)", a).Scan(&level)
		return level, err
	}
}
func (s *Service) spend(ctx context.Context, tx pgx.Tx, a, kind, ref string, now time.Time) error {
	if err := s.ensure(ctx, tx, a, now); err != nil {
		return err
	}
	costs := map[string]int{"harvest": 20, "learn": 10, "work": 25, "public_work": 25, "volunteer": 15,
		"farm_plant": FarmRuleset().PlantEnergy, "farm_harvest": FarmRuleset().HarvestEnergy}
	cost, ok := costs[kind]
	if !ok {
		return economy.ErrInvalid
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM life.activity_costs WHERE actor_id=$1 AND source_type=$2 AND source_id=$3)", a, kind, ref).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	tag, err := tx.Exec(ctx, "UPDATE life.profiles SET energy=energy-$2 WHERE actor_id=$1 AND energy>=$2", a, cost)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrEnergy
	}
	_, err = tx.Exec(ctx, "INSERT INTO life.activity_costs VALUES($1,$2,$3,$4,$5)", a, kind, ref, cost, now.UTC())
	return err
}
func (s *Service) Start(ctx context.Context, a, key, kind, skill string, now time.Time) ([]byte, error) {
	if kind == "harvest" {
		skill = "agriculture"
	}
	req := struct{ Kind, Skill string }{kind, skill}
	return s.Economy.Command(ctx, a, key, "life.start", req, func(tx pgx.Tx) (any, error) {
		if kind != "harvest" && kind != "learn" {
			return nil, economy.ErrInvalid
		}
		if skill != "agriculture" && skill != "trade" && skill != "civic" {
			return nil, economy.ErrInvalid
		}
		if err := s.ensure(ctx, tx, a, now); err != nil {
			return nil, err
		}
		if s.Economy.PublicWorkBusy != nil {
			busy, err := s.Economy.PublicWorkBusy(ctx, tx, a)
			if err != nil {
				return nil, err
			}
			if busy {
				return nil, economy.ErrCapacity
			}
		}
		var region string
		if err := tx.QueryRow(ctx, "SELECT region_id::text FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", a).Scan(&region); err != nil {
			return nil, err
		}
		ref := id(a + ":job:" + key)
		if err := s.spend(ctx, tx, a, kind, ref, now); err != nil {
			return nil, err
		}
		quantity, water := int64(0), int64(0)
		journal := ""
		seconds := Ruleset().LearnSeconds
		if kind == "harvest" {
			var count, soil, weather, infra, skillValue int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM life.jobs WHERE actor_id=$1 AND kind='harvest' AND starts_at>=$2 AND starts_at<$3", a, now.UTC().Truncate(24*time.Hour), now.UTC().Truncate(24*time.Hour).Add(24*time.Hour)).Scan(&count); err != nil {
				return nil, err
			}
			if count >= Ruleset().HarvestDaily {
				return nil, economy.ErrCapacity
			}
			if err := tx.QueryRow(ctx, `SELECT (SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='SOIL_QUALITY'),weather,infrastructure,(SELECT agriculture FROM life.profiles WHERE actor_id=$2) FROM world.region_states WHERE region_id=$1`, region, a).Scan(&soil, &weather, &infra, &skillValue); err != nil {
				return nil, err
			}
			quantity = max(1, economy.Yield(4, 1, soil, weather, infra, true)+int64(min(2, skillValue/10)))
			water = 3
			seconds = Ruleset().HarvestSeconds
			tag, err := tx.Exec(ctx, "UPDATE world.region_resources SET quantity=quantity-$2 WHERE region_id=$1 AND resource_code='WATER' AND quantity>=$2", region, water)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, economy.ErrCapacity
			}
			if _, err = tx.Exec(ctx, "UPDATE world.worlds SET state_version=state_version+1 WHERE id=$1", s.World); err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, "UPDATE world.region_states SET version=version+1 WHERE region_id=$1", region); err != nil {
				return nil, err
			}
		} else {
			var recipient string
			if err := tx.QueryRow(ctx, "SELECT id::text FROM economy.actors WHERE world_id=$1 AND region_id=$2 AND kind='household'", s.World, region).Scan(&recipient); err != nil {
				return nil, err
			}
			var err error
			journal, err = s.Economy.SocialTransfer(ctx, tx, "life-tuition:"+ref, "LEARNING_TUITION", a, recipient, Ruleset().Tuition)
			if err != nil {
				return nil, err
			}
		}
		finish := now.UTC().Add(time.Duration(seconds) * time.Second)
		_, err := tx.Exec(ctx, `INSERT INTO life.jobs(id,world_id,actor_id,region_id,kind,skill,status,starts_at,finish_at,output_quantity,water_used,tuition_journal_id) VALUES($1,$2,$3,$4,$5,$6,'running',$7,$8,$9,$10,NULLIF($11,'')::uuid)`, ref, s.World, a, region, kind, skill, now.UTC(), finish, quantity, water, journal)
		return map[string]any{"id": ref, "kind": kind, "finish_at": finish, "status": "running", "output_quantity": quantity}, err
	})
}
func (s *Service) award(ctx context.Context, tx pgx.Tx, a, source, ref, skill string, xp, delta int, at time.Time) error {
	tag, err := tx.Exec(ctx, `INSERT INTO life.experience_events VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, a, source, ref, xp, skill, delta, at.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	// skill is a server-owned enum from the immutable job/source mapping.
	if skill != "agriculture" && skill != "trade" && skill != "civic" {
		return economy.ErrInvalid
	}
	_, err = tx.Exec(ctx, "UPDATE life.profiles SET xp=LEAST(1000000,xp+$2),"+skill+"=LEAST(100,"+skill+"+$3) WHERE actor_id=$1", a, xp, delta)
	return err
}
func (s *Service) Run(ctx context.Context, now time.Time) error {
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id::text,actor_id::text,region_id::text,kind,skill,output_quantity FROM life.jobs WHERE world_id=$1 AND status='running' AND finish_at<=$2 ORDER BY finish_at,id LIMIT 100", s.World, now.UTC())
		if err != nil {
			return err
		}
		type job struct {
			id, a, r, kind, skill string
			q                     int64
		}
		jobs := []job{}
		for rows.Next() {
			var j job
			if err = rows.Scan(&j.id, &j.a, &j.r, &j.kind, &j.skill, &j.q); err != nil {
				rows.Close()
				return err
			}
			jobs = append(jobs, j)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, j := range jobs {
			movement := int64(0)
			xp, delta := 20, 2
			if j.kind == "harvest" {
				movement, err = s.Economy.PersonalHarvest(ctx, tx, j.a, j.r, j.id, j.q)
				if err != nil {
					return err
				}
				xp, delta = 15, 1
			}
			if _, err = tx.Exec(ctx, "UPDATE life.jobs SET status='completed',completed_at=$2,inventory_movement_id=NULLIF($3,0) WHERE id=$1", j.id, now.UTC(), movement); err != nil {
				return err
			}
			if err = s.award(ctx, tx, j.a, j.kind, j.id, j.skill, xp, delta, now); err != nil {
				return err
			}
		}
		// Rewards for existing modules use their completed payroll/contribution proof;
		// activities that began before activation are excluded by the cost record.
		rows, err = tx.Query(ctx, `SELECT c.actor_id::text,c.source_type,c.source_id::text,c.created_at FROM life.activity_costs c
   JOIN life.profiles p ON p.actor_id=c.actor_id WHERE p.world_id=$1 AND c.source_type IN ('work','public_work','volunteer')
   AND NOT EXISTS(SELECT 1 FROM life.experience_events x WHERE x.actor_id=c.actor_id AND x.source_type=c.source_type AND x.source_id=c.source_id)
   AND ((c.source_type='work' AND EXISTS(SELECT 1 FROM economy.employment_contracts w WHERE w.id=c.source_id AND w.employee_id=c.actor_id AND w.status='completed' AND EXISTS(SELECT 1 FROM economy.journals j WHERE j.journal_key='work-wage:'||w.id::text AND j.world_id=$1)))
    OR (c.source_type='public_work' AND EXISTS(SELECT 1 FROM governance.public_work w WHERE w.id=c.source_id AND w.actor_id=c.actor_id AND w.status='completed' AND w.paid_at IS NOT NULL))
    OR (c.source_type='volunteer' AND EXISTS(SELECT 1 FROM social.contributions v JOIN social.community_events e ON e.id=v.event_id WHERE v.id=c.source_id AND v.actor_id=c.actor_id AND v.kind='labor' AND v.status='verified' AND e.status='completed')))
   ORDER BY c.created_at,c.source_id LIMIT 100`, s.World)
		if err != nil {
			return err
		}
		type proof struct {
			a, kind, ref string
			at           time.Time
		}
		proofs := []proof{}
		for rows.Next() {
			var p proof
			if err = rows.Scan(&p.a, &p.kind, &p.ref, &p.at); err != nil {
				rows.Close()
				return err
			}
			proofs = append(proofs, p)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, p := range proofs {
			skill, xp := "civic", 10
			if p.kind == "work" {
				skill, xp = "trade", 12
			}
			if err = s.award(ctx, tx, p.a, p.kind, p.ref, skill, xp, 1, now); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Service) Work(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := s.Run(ctx, now); err != nil && ctx.Err() == nil {
				report(err)
			}
		}
	}
}
