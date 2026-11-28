package social

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"nusa/api/internal/world/domain"
	worldpg "nusa/api/internal/world/postgres"
	"time"
)

type Service struct {
	Economy    *economy.Store
	Governance *governance.Service
	WorldRepo  *worldpg.Repository
	World      string
	Rules      Rules
}

func (s *Service) command(ctx context.Context, actor, key, op string, req any, fn func(pgx.Tx) (any, error)) ([]byte, error) {
	return s.Economy.Command(ctx, actor, key, "social:"+op, req, func(tx pgx.Tx) (any, error) {
		if err := s.player(ctx, tx, actor); err != nil {
			return nil, err
		}
		return fn(tx)
	})
}

type rowReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Service) player(ctx context.Context, tx rowReader, actor string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM economy.actors a JOIN governance.citizens c ON c.actor_id=a.id WHERE a.world_id=$1 AND a.id=$2 AND a.kind='player' AND NOT c.suspended)`, s.World, actor).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}
func (s *Service) audit(ctx context.Context, tx pgx.Tx, ref, event, actor, aggregate, visibility string, params any, now time.Time) error {
	raw, _ := json.Marshal(params)
	tag, err := tx.Exec(ctx, "INSERT INTO social.audit_events VALUES($1,$2,NULLIF($3,'')::uuid,$4,NULLIF($5,'')::uuid,$6,$7,$8) ON CONFLICT(id) DO NOTHING", id(s.World+":audit:"+ref), s.World, actor, event, aggregate, raw, visibility, now.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if _, err = tx.Exec(ctx, "UPDATE social.states SET version=version+1 WHERE world_id=$1", s.World); err != nil {
		return err
	}
	if visibility == "public" {
		return s.Economy.PublishGovernanceEvent(ctx, tx, event, hash(ref), map[string]any{"event_key": event, "world_id": s.World, "ruleset_version": s.Rules.Version, "aggregate_id": aggregate, "parameters": params})
	}
	return nil
}
func (s *Service) notify(ctx context.Context, tx pgx.Tx, ref, actor, event string, params any, now time.Time) error {
	b, _ := json.Marshal(params)
	_, err := tx.Exec(ctx, "INSERT INTO social.notifications(id,actor_id,event_key,parameters,created_at) VALUES($1,$2,$3,$4,$5) ON CONFLICT(id) DO NOTHING", id(ref+":notify:"+actor), actor, event, b, now.UTC())
	return err
}
func (s *Service) rate(ctx context.Context, tx pgx.Tx, actor, action string, limit int, now time.Time) error {
	var count int
	if err := tx.QueryRow(ctx, "INSERT INTO social.rate_limits VALUES($1,$2,$3,1) ON CONFLICT(actor_id,action,window_at) DO UPDATE SET count=social.rate_limits.count+1 RETURNING count", actor, action, now.UTC().Truncate(time.Minute)).Scan(&count); err != nil {
		return err
	}
	if count > limit {
		return ErrRate
	}
	return nil
}
func (s *Service) Initialize(ctx context.Context, w domain.Snapshot, now time.Time) error {
	s.World = w.World.ID
	if s.Rules.Version == "" {
		s.Rules = DefaultRules()
	}
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		b, _ := json.Marshal(s.Rules)
		if _, err := tx.Exec(ctx, "INSERT INTO social.rulesets VALUES($1,$2,$3) ON CONFLICT(version) DO NOTHING", s.Rules.Version, hash(s.Rules), b); err != nil {
			return err
		}
		var checksum string
		if err := tx.QueryRow(ctx, "SELECT checksum FROM social.rulesets WHERE version=$1", s.Rules.Version).Scan(&checksum); err != nil {
			return err
		}
		if checksum != hash(s.Rules) {
			return ErrState
		}
		var version string
		err := tx.QueryRow(ctx, "SELECT ruleset_version FROM social.states WHERE world_id=$1", s.World).Scan(&version)
		if err == nil {
			if version != s.Rules.Version {
				return ErrState
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.states(world_id,ruleset_version,activated_at) VALUES($1,$2,$3)", s.World, s.Rules.Version, now.UTC()); err != nil {
			return err
		}
		for _, r := range w.Canonical().Regions {
			if !domain.Leaf(r.Type) {
				continue
			}
			if _, err = tx.Exec(ctx, "INSERT INTO social.region_indicators(region_id) VALUES($1)", r.ID); err != nil {
				return err
			}
			if err = s.space(ctx, tx, id(r.ID+":feed"), "region", r.ID, "", "", "", now); err != nil {
				return err
			}
			for rw := 1; rw <= 2; rw++ {
				parent := id(fmt.Sprintf("%s:RW%03d", r.ID, rw))
				if _, err = tx.Exec(ctx, "INSERT INTO social.neighborhoods VALUES($1,$2,$3,NULL,$4,'rw',$5)", parent, s.World, r.ID, fmt.Sprintf("RW%03d", rw), fmt.Sprintf("RW %03d", rw)); err != nil {
					return err
				}
				if err = s.space(ctx, tx, id(parent+":feed"), "neighborhood", r.ID, parent, "", "", now); err != nil {
					return err
				}
				for rt := 1; rt <= 2; rt++ {
					num := (rw-1)*2 + rt
					unit := id(fmt.Sprintf("%s:RT%03d", r.ID, num))
					if _, err = tx.Exec(ctx, "INSERT INTO social.neighborhoods VALUES($1,$2,$3,$4,$5,'rt',$6)", unit, s.World, r.ID, parent, fmt.Sprintf("RT%03d", num), fmt.Sprintf("RT %03d", num)); err != nil {
						return err
					}
					if err = s.space(ctx, tx, id(unit+":feed"), "neighborhood", r.ID, unit, "", "", now); err != nil {
						return err
					}
				}
			}
		}
		rows, err := tx.Query(ctx, "SELECT id::text FROM economy.actors WHERE world_id=$1 AND kind='player' ORDER BY id", s.World)
		if err != nil {
			return err
		}
		players := []string{}
		for rows.Next() {
			var a string
			if err = rows.Scan(&a); err != nil {
				rows.Close()
				return err
			}
			players = append(players, a)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, a := range players {
			if err = s.ensureProfile(ctx, tx, a, now); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, "activation", "social.activated", "", "", "public", map[string]any{"ruleset_version": s.Rules.Version}, now)
	})
}
func (s *Service) space(ctx context.Context, tx pgx.Tx, space, kind, region, neighborhood, organization, pair string, now time.Time) error {
	_, err := tx.Exec(ctx, "INSERT INTO social.communication_spaces(id,world_id,kind,region_id,neighborhood_id,organization_id,pair_key,created_at) VALUES($1,$2,$3,NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,NULLIF($7,''),$8)", space, s.World, kind, region, neighborhood, organization, pair, now.UTC())
	return err
}
func (s *Service) ensureProfile(ctx context.Context, tx pgx.Tx, actor string, now time.Time) error {
	var valid bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.actors WHERE world_id=$1 AND id=$2 AND kind='player')", s.World, actor).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrForbidden
	}
	tag, err := tx.Exec(ctx, "INSERT INTO social.profiles(actor_id,world_id) VALUES($1,$2) ON CONFLICT DO NOTHING", actor, s.World)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	var region string
	var start time.Time
	if err = tx.QueryRow(ctx, "SELECT a.region_id::text,c.resident_since FROM economy.actors a JOIN governance.citizens c ON c.actor_id=a.id WHERE a.id=$1", actor).Scan(&region, &start); err != nil {
		return err
	}
	unit := id(region + ":RT001")
	if _, err = tx.Exec(ctx, "INSERT INTO social.residencies(id,world_id,actor_id,region_id,neighborhood_id,started_at) VALUES($1,$2,$3,$4,$5,$6)", id(actor+":initial-residence"), s.World, actor, region, unit, start.UTC()); err != nil {
		return err
	}
	for _, dim := range []string{"social_trust", "economic_reliability", "civic_contribution"} {
		if _, err = tx.Exec(ctx, "INSERT INTO social.reputation_scores VALUES($1,$2,50)", actor, dim); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) Touch(ctx context.Context, actor string, now time.Time) error {
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error { return s.ensureProfile(ctx, tx, actor, now) })
}
func (s *Service) Attach() {
	created := s.Economy.CharacterCreated
	s.Economy.CharacterCreated = func(ctx context.Context, tx pgx.Tx, a string, n time.Time) error {
		if created != nil {
			if err := created(ctx, tx, a, n); err != nil {
				return err
			}
		}
		return s.ensureProfile(ctx, tx, a, n)
	}
	s.Economy.SocialEnabled = true
	previous := s.Economy.Activity
	s.Economy.Activity = func(ctx context.Context, a string, n time.Time) error {
		if previous != nil {
			if err := previous(ctx, a, n); err != nil {
				return err
			}
		}
		return s.Touch(ctx, a, n)
	}
	busy := s.Economy.PublicWorkBusy
	s.Economy.PublicWorkBusy = func(ctx context.Context, tx pgx.Tx, a string) (bool, error) {
		if busy != nil {
			b, err := busy(ctx, tx, a)
			if b || err != nil {
				return b, err
			}
		}
		return s.Busy(ctx, tx, a)
	}
	s.Governance.ResidenceMover = s.MoveResidence
	s.Governance.CandidateSocial = s.CandidateScores
	s.Governance.ConflictExtra = s.GovernmentConflict
}
func (s *Service) Busy(ctx context.Context, tx pgx.Tx, actor string) (bool, error) {
	var busy bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.contributions WHERE actor_id=$1 AND kind='labor' AND status='running')", actor).Scan(&busy)
	return busy, err
}
