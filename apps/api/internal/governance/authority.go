package governance

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

var rolePermissions = map[string][]string{
	"KADES": {"budget.draft", "project.authorize", "policy.enact"}, "LURAH": {"budget.draft", "project.authorize", "policy.enact", "proposal.review"}, "BPD": {"proposal.review"}, "TREASURER": {"payment.execute"}, "CAMAT": {"proposal.review", "audit.verify", "office.suspend"}, "REGENT": {"proposal.review", "audit.verify", "office.suspend"},
}

func roleAllows(code, permission string) bool {
	for _, p := range rolePermissions[code] {
		if p == permission {
			return true
		}
	}
	return false
}

type authority struct {
	Seat, Actor, Code, Kind string
	Caretaker               bool
}

func (s *Service) authorities(ctx context.Context, tx pgx.Tx, region, permission string, now time.Time) ([]authority, error) {
	rows, err := tx.Query(ctx, `SELECT s.id::text,t.holder_id::text,o.code,a.kind,t.caretaker FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id JOIN economy.actors a ON a.id=t.holder_id LEFT JOIN governance.citizens c ON c.actor_id=a.id
 WHERE t.world_id=$1 AND t.status='active' AND o.enabled AND t.starts_at<=$3 AND t.ends_at>$3 AND
 (o.region_id=$2 OR EXISTS(SELECT 1 FROM governance.delegations d WHERE d.office_id=o.id AND d.region_id=$2 AND d.permission=$4)) AND
 (a.kind='official' OR (NOT COALESCE(c.suspended,true) AND c.last_active_at>$5 AND t.delegated_at IS NULL)) ORDER BY o.code,s.seat_no,t.id`, s.World, region, now.UTC(), permission, now.Add(-time.Duration(s.Rules.DelegationSeconds)*time.Second))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []authority{}
	for rows.Next() {
		var a authority
		if err = rows.Scan(&a.Seat, &a.Actor, &a.Code, &a.Kind, &a.Caretaker); err != nil {
			return nil, err
		}
		if roleAllows(a.Code, permission) {
			if a.Caretaker && (permission == "project.authorize" || permission == "policy.enact" || permission == "budget.draft") {
				continue
			}
			out = append(out, a)
		}
	}
	return out, rows.Err()
}
func (s *Service) check(ctx context.Context, tx pgx.Tx, actor, region, permission string, now time.Time) error {
	all, err := s.authorities(ctx, tx, region, permission, now)
	if err != nil {
		return err
	}
	for _, a := range all {
		if a.Actor == actor {
			return nil
		}
	}
	return ErrForbidden
}
func (s *Service) npcAuthority(ctx context.Context, tx pgx.Tx, region, permission string, now time.Time) (authority, bool, error) {
	all, err := s.authorities(ctx, tx, region, permission, now)
	if err != nil {
		return authority{}, false, err
	}
	for _, a := range all {
		if a.Kind == "official" {
			return a, true, nil
		}
	}
	return authority{}, false, nil
}
func (s *Service) resident(ctx context.Context, tx pgx.Tx, actor, region string) error {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.citizens c JOIN economy.actors a ON a.id=c.actor_id WHERE c.world_id=$1 AND c.actor_id=$2 AND a.region_id=$3 AND NOT c.suspended)", s.World, actor, region).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}
func (s *Service) JoinCouncil(ctx context.Context, actor, key, region string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "council.apply", region, now, func(tx pgx.Tx) (any, error) {
		if err := s.resident(ctx, tx, actor, region); err != nil {
			return nil, err
		}
		ok, _, err := s.eligible(ctx, tx, actor, region, now, true)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrIneligible
		}
		var busy bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.office_terms WHERE world_id=$1 AND holder_id=$2 AND status='active' AND ends_at>$3)", s.World, actor, now.UTC()).Scan(&busy); err != nil {
			return nil, err
		}
		if busy {
			return nil, ErrIneligible
		}
		var seat, old string
		err = tx.QueryRow(ctx, `SELECT s.id::text,t.id::text FROM governance.offices o JOIN governance.office_seats s ON s.office_id=o.id JOIN governance.office_terms t ON t.seat_id=s.id JOIN economy.actors a ON a.id=t.holder_id WHERE o.world_id=$1 AND o.region_id=$2 AND o.code='BPD' AND t.status='active' AND a.kind='official' AND t.ends_at>$3 ORDER BY s.seat_no LIMIT 1`, s.World, region, now.UTC()).Scan(&seat, &old)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET status='ended' WHERE id=$1", old); err != nil {
			return nil, err
		}
		if err = s.installTerm(ctx, tx, seat, actor, now, now.Add(time.Duration(s.Rules.TermSeconds)*time.Second), false); err != nil {
			return nil, err
		}
		return map[string]string{"seat_id": seat, "status": "active"}, s.audit(ctx, tx, "council:"+actor+":"+key, "governance.office.appointed", region, actor, seat, map[string]string{"selection": "qualified_resident_replaces_npc_seat"}, "public", now)
	})
}
func (s *Service) Suspend(ctx context.Context, actor, key, termID, reason string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "office.suspend", struct{ Term, Reason string }{termID, reason}, now, func(tx pgx.Tx) (any, error) {
		if !validText(reason, 500) {
			return nil, ErrInvalid
		}
		var region, seat, holder string
		err := tx.QueryRow(ctx, "SELECT o.region_id::text,t.seat_id::text,t.holder_id::text FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE t.world_id=$1 AND t.id=$2 AND t.status='active'", s.World, termID).Scan(&region, &seat, &holder)
		if err != nil {
			return nil, err
		}
		if err = s.check(ctx, tx, actor, region, "office.suspend", now); err != nil {
			return nil, err
		}
		if actor == holder {
			return nil, ErrForbidden
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET status='suspended' WHERE id=$1", termID); err != nil {
			return nil, err
		}
		if err = s.caretaker(ctx, tx, seat, region, now); err != nil {
			return nil, err
		}
		return map[string]string{"status": "suspended"}, s.audit(ctx, tx, "suspend:"+termID+":"+key, "governance.office.suspended", region, actor, termID, map[string]string{"reason": reason}, "public", now)
	})
}
func (s *Service) caretaker(ctx context.Context, tx pgx.Tx, seat, region string, now time.Time) error {
	var code string
	var number int
	if err := tx.QueryRow(ctx, "SELECT o.code,s.seat_no FROM governance.office_seats s JOIN governance.offices o ON o.id=s.office_id WHERE s.id=$1", seat).Scan(&code, &number); err != nil {
		return err
	}
	npc, err := s.official(ctx, tx, region, code, 90+number)
	if err != nil {
		return err
	}
	return s.installTerm(ctx, tx, seat, npc, now, now.Add(time.Duration(s.Rules.RetrySeconds)*time.Second), true)
}
func (s *Service) continuity(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT t.id::text,t.seat_id::text,o.region_id::text,a.kind,t.ends_at,COALESCE(c.last_active_at,$2),t.warning_at,t.delegated_at FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id JOIN economy.actors a ON a.id=t.holder_id LEFT JOIN governance.citizens c ON c.actor_id=a.id WHERE t.world_id=$1 AND t.status='active' ORDER BY t.id`, s.World, now.UTC())
	if err != nil {
		return err
	}
	type item struct {
		id, seat, region, kind string
		ends, active           time.Time
		warning, delegated     *time.Time
	}
	items := []item{}
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.id, &v.seat, &v.region, &v.kind, &v.ends, &v.active, &v.warning, &v.delegated); err != nil {
			rows.Close()
			return err
		}
		items = append(items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, t := range items {
		inactive := now.Sub(t.active)
		if !now.Before(t.ends) || (t.kind == "player" && inactive >= time.Duration(s.Rules.VacancySeconds)*time.Second) {
			if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET status='ended' WHERE id=$1", t.id); err != nil {
				return err
			}
			if err = s.caretaker(ctx, tx, t.seat, t.region, now); err != nil {
				return err
			}
			if err = s.audit(ctx, tx, "continuity:"+t.id, "governance.office.caretaker", t.region, "", t.seat, map[string]string{"reason": "term_expired_or_inactive"}, "public", now); err != nil {
				return err
			}
			continue
		}
		if t.kind != "player" {
			continue
		}
		if inactive >= time.Duration(s.Rules.WarningSeconds)*time.Second && t.warning == nil {
			if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET warning_at=$2 WHERE id=$1", t.id, now.UTC()); err != nil {
				return err
			}
			if err = s.audit(ctx, tx, "warning:"+t.id, "governance.office.inactivity_warning", t.region, "", t.seat, nil, "public", now); err != nil {
				return err
			}
		}
		if inactive >= time.Duration(s.Rules.DelegationSeconds)*time.Second && t.delegated == nil {
			if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET delegated_at=$2 WHERE id=$1", t.id, now.UTC()); err != nil {
				return err
			}
			if err = s.audit(ctx, tx, "delegation:"+t.id, "governance.office.limited_delegation", t.region, "", t.seat, map[string]bool{"existing_obligations_only": true}, "public", now); err != nil {
				return err
			}
		}
	}
	return nil
}
