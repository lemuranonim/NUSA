package social

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Service) move(ctx context.Context, tx pgx.Tx, actor, region, unit string, now time.Time) error {
	if err := s.player(ctx, tx, actor); err != nil {
		return err
	}
	var valid, busy bool
	if unit == "" {
		unit = id(region + ":RT001")
	}
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.neighborhoods WHERE world_id=$1 AND id=$2 AND region_id=$3 AND unit_type='rt'),EXISTS(SELECT 1 FROM governance.office_terms WHERE world_id=$1 AND holder_id=$4 AND status='active' AND ends_at>$5)", s.World, unit, region, actor, now.UTC()).Scan(&valid, &busy); err != nil {
		return err
	}
	if !valid {
		return ErrInvalid
	}
	if busy {
		return ErrForbidden
	}
	var old, oldRegion string
	var start time.Time
	if err := tx.QueryRow(ctx, "SELECT id::text,region_id::text,started_at FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", actor).Scan(&old, &oldRegion, &start); err != nil {
		return err
	}
	if now.Sub(start) < time.Duration(s.Rules.ResidencyCooldownSeconds)*time.Second {
		return ErrState
	}
	if !now.After(start) {
		return ErrState
	}
	if _, err := tx.Exec(ctx, "UPDATE social.residencies SET ended_at=$2 WHERE id=$1", old, now.UTC()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO social.residencies(id,world_id,actor_id,region_id,neighborhood_id,started_at) VALUES($1,$2,$3,$4,$5,$6)", id(fmt.Sprintf("%s:residence:%d", actor, now.UnixNano())), s.World, actor, region, unit, now.UTC()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE economy.actors SET region_id=$2 WHERE id=$1", actor, region); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `WITH closed AS (UPDATE social.organization_memberships m SET status='left',ended_at=$3 FROM social.organizations o WHERE o.id=m.organization_id AND o.world_id=$1 AND o.scope='region' AND o.home_region_id<>$4 AND m.member_actor_id=$2 AND m.status IN ('pending','active') RETURNING m.organization_id) UPDATE social.organizations SET version=version+1 WHERE id IN (SELECT organization_id FROM closed)`, s.World, actor, now.UTC(), region); err != nil {
		return err
	}
	if oldRegion != region {
		if _, err := tx.Exec(ctx, "UPDATE governance.citizens SET resident_since=$2 WHERE actor_id=$1", actor, now.UTC()); err != nil {
			return err
		}
	}
	return s.audit(ctx, tx, fmt.Sprintf("move:%s:%d", actor, now.UnixNano()), "social.residency.changed", actor, "", "private", map[string]string{"region_id": region, "neighborhood_id": unit}, now)
}
func (s *Service) MoveResidence(ctx context.Context, actor, region string, now time.Time) error {
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error { return s.move(ctx, tx, actor, region, "", now) })
}
func (s *Service) Move(ctx context.Context, actor, key, region, unit string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "residence.move", struct{ Region, Unit string }{region, unit}, func(tx pgx.Tx) (any, error) {
		err := s.move(ctx, tx, actor, region, unit, now)
		return map[string]string{"region_id": region, "neighborhood_id": unit}, err
	})
}
