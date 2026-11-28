package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"nusa/api/internal/world/domain"
	worldpg "nusa/api/internal/world/postgres"
	"sync/atomic"
	"time"
)

type Service struct {
	Economy          *economy.Store
	WorldRepo        *worldpg.Repository
	World            string
	Rules            Rules
	Denied           atomic.Int64
	DuplicateBallots atomic.Int64
	BudgetFailures   atomic.Int64
	LastRun          atomic.Int64
	ResidenceMover   func(context.Context, string, string, time.Time) error
	CandidateSocial  func(context.Context, pgx.Tx, string) (int64, int64, error)
	ConflictExtra    func(context.Context, pgx.Tx, string, string, string, time.Time) (bool, error)
}

func (s *Service) command(ctx context.Context, actor, key, op string, req any, now time.Time, fn func(pgx.Tx) (any, error)) ([]byte, error) {
	raw, err := s.Economy.Command(ctx, actor, key, "governance:"+op, req, fn)
	if errors.Is(err, ErrForbidden) || errors.Is(err, ErrIneligible) {
		s.Denied.Add(1)
		_ = s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
			return s.audit(ctx, tx, "denied:"+actor+":"+key+":"+op, "governance.action.denied", "", actor, "", map[string]string{"operation": op}, "restricted", now)
		})
	}
	return raw, err
}
func (s *Service) audit(ctx context.Context, tx pgx.Tx, key, event, region, actor, aggregate string, payload any, visibility string, now time.Time) error {
	b, _ := json.Marshal(payload)
	tag, err := tx.Exec(ctx, "INSERT INTO governance.audit_events(id,world_id,region_id,actor_id,action_key,event_key,aggregate_id,payload,visibility,created_at) VALUES($1,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5,$6,NULLIF($7,'')::uuid,$8,$9,$10) ON CONFLICT(world_id,action_key) DO NOTHING", id(s.World+":audit:"+key), s.World, region, actor, key, event, aggregate, b, visibility, now.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	var version int64
	if err = tx.QueryRow(ctx, "UPDATE governance.states SET version=version+1 WHERE world_id=$1 RETURNING version", s.World).Scan(&version); err != nil {
		return err
	}
	if visibility == "public" {
		return s.Economy.PublishGovernanceEvent(ctx, tx, event, hash(key), map[string]any{"event_key": event, "world_id": s.World, "ruleset_version": s.Rules.Version, "aggregate_version": version, "region_id": region, "aggregate_id": aggregate, "parameters": payload})
	}
	return nil
}
func (s *Service) nextSequence(ctx context.Context, tx pgx.Tx) (int64, error) {
	var seq int64
	err := tx.QueryRow(ctx, "UPDATE governance.states SET sequence=sequence+1 WHERE world_id=$1 RETURNING sequence", s.World).Scan(&seq)
	return seq, err
}
func (s *Service) official(ctx context.Context, tx pgx.Tx, region, code string, seat int) (string, error) {
	actor := id(fmt.Sprintf("%s:official:%s:%s:%d", s.World, region, code, seat))
	name := map[string]string{"KADES": "Kepala Desa", "BPD": "Wakil Warga", "TREASURER": "Bendahara", "LURAH": "Lurah", "CAMAT": "Camat", "REGENT": "Pengawas Kabupaten", "CANDIDATE": "Calon Warga"}[code]
	_, err := tx.Exec(ctx, "INSERT INTO economy.actors(id,world_id,kind,name,region_id) VALUES($1,$2,'official',$3,$4) ON CONFLICT(id) DO NOTHING", actor, s.World, fmt.Sprintf("%s NPC %d", name, seat), region)
	return actor, err
}
func (s *Service) ensureCitizen(ctx context.Context, tx pgx.Tx, actor string, now time.Time) error {
	var region string
	var kind string
	if err := tx.QueryRow(ctx, "SELECT kind,COALESCE(region_id::text,'') FROM economy.actors WHERE world_id=$1 AND id=$2", s.World, actor).Scan(&kind, &region); err != nil {
		return err
	}
	if kind != "player" {
		return nil
	}
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT COALESCE(min(j.created_at),$2) FROM economy.journals j JOIN economy.ledger_entries e ON e.journal_id=j.id JOIN economy.money_accounts a ON a.id=e.account_id WHERE a.actor_id=$1 AND j.reason='STARTER_RESERVE_TRANSFER'`, actor, now.UTC()).Scan(&created); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "INSERT INTO governance.citizens(actor_id,world_id,created_at,resident_since,last_active_at) VALUES($1,$2,$3,$3,$4) ON CONFLICT(actor_id) DO NOTHING", actor, s.World, created.UTC(), now.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 && !s.Economy.SocialEnabled {
		_, err = tx.Exec(ctx, "INSERT INTO governance.residency_history_legacy(world_id,actor_id,region_id,starts_at) VALUES($1,$2,$3,$4)", s.World, actor, region, created.UTC())
	}
	return err
}
func (s *Service) Touch(ctx context.Context, actor string, now time.Time) error {
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		if err := s.ensureCitizen(ctx, tx, actor, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE governance.citizens SET last_active_at=GREATEST(last_active_at,$2) WHERE actor_id=$1", actor, now.UTC())
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE governance.office_terms SET warning_at=NULL,delegated_at=NULL WHERE holder_id=$1 AND status='active' AND ends_at>$2", actor, now.UTC())
		return err
	})
}
func (s *Service) Initialize(ctx context.Context, world domain.Snapshot, now time.Time) error {
	s.World = world.World.ID
	if s.Rules.Version == "" {
		s.Rules = DefaultRules()
	}
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		b, _ := json.Marshal(s.Rules)
		if _, err := tx.Exec(ctx, "INSERT INTO governance.rulesets VALUES($1,$2,$3) ON CONFLICT(version) DO NOTHING", s.Rules.Version, hash(s.Rules), b); err != nil {
			return err
		}
		var checksum string
		if err := tx.QueryRow(ctx, "SELECT checksum FROM governance.rulesets WHERE version=$1", s.Rules.Version).Scan(&checksum); err != nil {
			return err
		}
		if checksum != hash(s.Rules) {
			return ErrState
		}
		var version string
		err := tx.QueryRow(ctx, "SELECT ruleset_version FROM governance.states WHERE world_id=$1", s.World).Scan(&version)
		if err == nil {
			if version != s.Rules.Version {
				return ErrState
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO governance.states(world_id,ruleset_version,activated_at) VALUES($1,$2,$3)", s.World, s.Rules.Version, now.UTC()); err != nil {
			return err
		}
		var electionSeat, electionRegion string
		for _, region := range world.Canonical().Regions {
			codes := []string{}
			switch region.Type {
			case "village":
				codes = []string{"KADES", "BPD", "TREASURER"}
			case "urban_village":
				codes = []string{"LURAH", "TREASURER"}
			case "district":
				codes = []string{"CAMAT"}
			case "regency":
				codes = []string{"REGENT"}
			}
			for _, code := range codes {
				office := id(s.World + ":office:" + region.ID + ":" + code)
				if _, err = tx.Exec(ctx, "INSERT INTO governance.offices(id,world_id,region_id,code) VALUES($1,$2,$3,$4)", office, s.World, region.ID, code); err != nil {
					return err
				}
				count := 1
				if code == "BPD" {
					count = 3
				}
				for seatNo := 1; seatNo <= count; seatNo++ {
					seat := id(fmt.Sprintf("%s:seat:%d", office, seatNo))
					if _, err = tx.Exec(ctx, "INSERT INTO governance.office_seats VALUES($1,$2,$3,$4)", seat, s.World, office, seatNo); err != nil {
						return err
					}
					actor, err := s.official(ctx, tx, region.ID, code, seatNo)
					if err != nil {
						return err
					}
					ends := now.Add(time.Duration(s.Rules.TermSeconds) * time.Second)
					if region.Code == "SUMBERJATI" && code == "KADES" {
						ends = now.Add(s.Rules.ElectionWindow())
						electionSeat = seat
						electionRegion = region.ID
					}
					if err = s.installTerm(ctx, tx, seat, actor, now, ends, false); err != nil {
						return err
					}
				}
			}
			if domain.Leaf(region.Type) {
				if err = s.seedBudget(ctx, tx, region.ID, now); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "INSERT INTO governance.performance(region_id,trust) SELECT region_id,trust FROM world.region_states WHERE region_id=$1", region.ID); err != nil {
					return err
				}
			}
		}
		// Explicit oversight scopes, including administrative review in Puspasari.
		for _, region := range world.Regions {
			if !domain.Leaf(region.Type) {
				continue
			}
			for _, parent := range world.Regions {
				if parent.Type != "regency" && !(parent.Type == "district" && parent.ID == region.ParentID) {
					continue
				}
				code := "REGENT"
				if parent.Type == "district" {
					code = "CAMAT"
				}
				permissions := []string{"audit.verify", "office.suspend"}
				if region.Type == "urban_village" {
					permissions = append(permissions, "proposal.review")
				}
				for _, permission := range permissions {
					if _, err = tx.Exec(ctx, "INSERT INTO governance.delegations VALUES($1,$2,$3)", id(s.World+":office:"+parent.ID+":"+code), region.ID, permission); err != nil {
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
			var p string
			if err = rows.Scan(&p); err != nil {
				rows.Close()
				return err
			}
			players = append(players, p)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, p := range players {
			if err = s.ensureCitizen(ctx, tx, p, now); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "INSERT INTO governance.ownership_history(world_id,business_id,owner_id,starts_at) SELECT world_id,id,owner_id,$2 FROM economy.actors WHERE world_id=$1 AND kind='business' AND owner_id IS NOT NULL", s.World, now.UTC()); err != nil {
			return err
		}
		if electionSeat != "" {
			if err = s.createElection(ctx, tx, electionSeat, electionRegion, 1, now, true); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, "activation", "governance.activated", "", "", "", map[string]any{"ruleset_version": s.Rules.Version, "election_region": "SUMBERJATI", "alpha_clock": true}, "public", now)
	})
}
func (s *Service) Attach() {
	s.Economy.CharacterCreated = s.ensureCitizen
	s.Economy.GovernanceEnabled = true
	s.Economy.Activity = s.Touch
	s.Economy.FeePolicy = s.EffectiveFee
	s.Economy.PublicLabor = s.ReservedLabor
	s.Economy.PublicWorkBusy = s.WorkBusy
	s.Economy.LegacyProjectSettled = s.LegacySettled
}
func (s *Service) installTerm(ctx context.Context, tx pgx.Tx, seat, actor string, start, end time.Time, caretaker bool) error {
	var n int64
	var major bool
	if err := tx.QueryRow(ctx, "SELECT COALESCE(max(term_no),0)+1 FROM governance.office_terms WHERE seat_id=$1", seat).Scan(&n); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "SELECT t.major FROM governance.office_seats s JOIN governance.offices o ON o.id=s.office_id JOIN governance.office_types t ON t.code=o.code WHERE s.id=$1 AND s.world_id=$2", seat, s.World).Scan(&major); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO governance.office_terms(id,world_id,seat_id,holder_id,term_no,starts_at,ends_at,status,caretaker,is_major) VALUES($1,$2,$3,$4,$5,$6,$7,'active',$8,$9)", id(fmt.Sprintf("%s:term:%d", seat, n)), s.World, seat, actor, n, start.UTC(), end.UTC(), caretaker, major)
	return err
}
func (s *Service) ReservedLabor(ctx context.Context, tx pgx.Tx, region string) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, "SELECT COALESCE(sum(labor_units),0) FROM governance.projects WHERE world_id=$1 AND region_id=$2 AND status IN ('construction','verification')", s.World, region).Scan(&n)
	return n, err
}
func (s *Service) WorkBusy(ctx context.Context, tx pgx.Tx, actor string) (bool, error) {
	var b bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.public_work WHERE actor_id=$1 AND status='running')", actor).Scan(&b)
	return b, err
}
