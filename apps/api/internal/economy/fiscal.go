package economy

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// E06 uses a published NPC caretaker policy until governance supplies scoped
// approvals in v0.4. Players propose; they never choose a payee or release cash.
func (s *Store) ProposeRoad(ctx context.Context, player, key, routeID string, now time.Time) ([]byte, error) {
	if s.GovernanceEnabled {
		return nil, ErrForbidden
	}
	return s.Command(ctx, player, key, "propose_road", routeID, func(tx pgx.Tx) (any, error) {
		a, err := s.actor(ctx, tx, player)
		if err != nil {
			return nil, err
		}
		route, err := s.route(ctx, tx, routeID)
		if err != nil {
			return nil, err
		}
		if a.Region != route.Source {
			return nil, ErrForbidden
		}
		if route.Infrastructure >= 90 {
			return nil, ErrCapacity
		}
		var active int64
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM economy.public_projects WHERE region_id=$1 AND (status='construction' OR started_at>$2)", a.Region, now.Add(-24*time.Hour)).Scan(&active); err != nil {
			return nil, err
		}
		if active > 0 {
			return nil, ErrCapacity
		}
		var labor, reserved int64
		if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(working_age_count-employed_count),0) FROM world.population_cohorts WHERE region_id=$1", a.Region).Scan(&labor); err != nil {
			return nil, err
		}
		if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(labor_units),0) FROM economy.production_jobs WHERE region_id=$1 AND status='running'", a.Region).Scan(&reserved); err != nil {
			return nil, err
		}
		if labor-reserved < 80 {
			return nil, ErrCapacity
		}
		const ceiling int64 = 20000
		const wage int64 = 400
		budget := id(s.World + ":budget:" + a.Region)
		var free int64
		if err = tx.QueryRow(ctx, "SELECT allocated_minor-committed_minor-spent_minor FROM economy.government_budgets WHERE id=$1", budget).Scan(&free); err != nil {
			return nil, err
		}
		if free < ceiling {
			return nil, ErrFunds
		}
		project := id(player + ":project:" + key)
		government := treasury(s.World, a.Region)
		fund, err := s.ensureEscrow(ctx, tx, government, project)
		if err != nil {
			return nil, err
		}
		if err = s.transfer(ctx, tx, "project-fund:"+project, "PUBLIC_PROJECT_COMMITMENT", account(government), fund, ceiling); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.government_budgets SET committed_minor=committed_minor+$2 WHERE id=$1", budget, ceiling); err != nil {
			return nil, err
		}
		for _, material := range []struct {
			code     string
			q, limit int64
		}{{"LUMBER", 20, 100}, {"TOOLS", 10, 200}} {
			// Public book priority is preserved. The proposer cannot supply their own
			// project; broader office and ownership review belongs to governance v0.4.
			var ownOffers int64
			if err = tx.QueryRow(ctx, "SELECT count(*) FROM economy.market_orders o JOIN economy.actors a ON a.id=o.actor_id WHERE o.region_id=$1 AND o.commodity=$2 AND o.side='sell' AND o.status='open' AND a.owner_id=$3", a.Region, material.code, player).Scan(&ownOffers); err != nil {
				return nil, err
			}
			if ownOffers > 0 {
				return nil, ErrForbidden
			}
			order, err := s.placeFundedOrder(ctx, tx, OrderRequest{Actor: government, Region: a.Region, Commodity: material.code, Side: "buy", Price: material.limit, Quantity: material.q, IOC: true}, "project-material:"+project+":"+material.code, now, fund)
			if err != nil {
				return nil, err
			}
			if order.Remaining > 0 {
				return nil, ErrStock
			}
			if _, err = s.take(ctx, tx, government, a.Region, material.code, "available", material.q, "PROJECT_MATERIAL", project); err != nil {
				return nil, err
			}
		}
		var remaining int64
		if err = tx.QueryRow(ctx, "SELECT balance_minor FROM economy.money_accounts WHERE id=$1", fund).Scan(&remaining); err != nil {
			return nil, err
		}
		if remaining < wage {
			return nil, ErrFunds
		}
		finish := now.UTC().Add(time.Hour)
		spent := ceiling - remaining
		if _, err = tx.Exec(ctx, "INSERT INTO economy.public_projects(id,world_id,region_id,proposer_id,route_id,budget_id,status,ceiling_minor,spent_minor,labor_wage_minor,started_at,finish_at) VALUES($1,$2,$3,$4,$5,$6,'construction',$7,$8,$9,$10,$11)", project, s.World, a.Region, player, route.ID, budget, ceiling, spent, wage, now.UTC(), finish); err != nil {
			return nil, err
		}
		if err = s.event(ctx, tx, "PUBLIC_PROJECT_FUNDED", project, map[string]any{"authority": "NPC_CARETAKER_ALPHA_POLICY", "ceiling_minor": ceiling, "materials_spent_minor": spent, "labor_units": 80}); err != nil {
			return nil, err
		}
		return map[string]any{"id": project, "status": "construction", "finish_at": finish, "committed_minor": ceiling, "materials_spent_minor": spent}, nil
	})
}
func (s *Store) completeProjects(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT id::text,region_id::text,route_id::text,budget_id::text,ceiling_minor,spent_minor,labor_wage_minor FROM economy.public_projects WHERE world_id=$1 AND status='construction' AND finish_at<=$2 ORDER BY finish_at,id LIMIT 100 FOR UPDATE", s.World, now.UTC())
	if err != nil {
		return err
	}
	type project struct {
		id, region, route, budget string
		ceiling, spent, wage      int64
	}
	projects := []project{}
	for rows.Next() {
		var p project
		if err = rows.Scan(&p.id, &p.region, &p.route, &p.budget, &p.ceiling, &p.spent, &p.wage); err != nil {
			rows.Close()
			return err
		}
		projects = append(projects, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range projects {
		government := treasury(s.World, p.region)
		fund := escrow(government, p.id)
		if err = s.transfer(ctx, tx, "project-wage:"+p.id, "PUBLIC_PROJECT_WAGE", fund, account(household(s.World, p.region)), p.wage); err != nil {
			return err
		}
		refund := p.ceiling - p.spent - p.wage
		if refund > 0 {
			if err = s.transfer(ctx, tx, "project-refund:"+p.id, "PUBLIC_PROJECT_UNUSED_FUNDS", fund, account(government), refund); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.government_budgets SET committed_minor=committed_minor-$2,spent_minor=spent_minor+$3 WHERE id=$1", p.budget, p.ceiling, p.spent+p.wage); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.routes SET infrastructure=LEAST(90,infrastructure+10),version=version+1 WHERE id=$1", p.route); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE world.region_states SET infrastructure=LEAST(100,infrastructure+2),version=version+1 WHERE region_id=$1", p.region); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE world.worlds SET state_version=state_version+1 WHERE id=$1", s.World); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.public_projects SET status='completed',spent_minor=$2,completed_at=$3 WHERE id=$1", p.id, p.spent+p.wage, now.UTC()); err != nil {
			return err
		}
		if s.LegacyProjectSettled != nil {
			if err = s.LegacyProjectSettled(ctx, tx, p.id, p.ceiling, p.spent+p.wage); err != nil {
				return err
			}
		}
		if err = s.event(ctx, tx, "PUBLIC_PROJECT_COMPLETED", p.id, map[string]any{"spent_minor": p.spent + p.wage, "road_improvement": 10}); err != nil {
			return err
		}
	}
	return nil
}

// Monetary adjustments are deliberately internal: callers must be trusted system
// code and supply a reason. There is no HTTP mint/burn route.
func (s *Store) Monetary(ctx context.Context, key, target string, amount int64, mint bool, reason string) error {
	if amount < 1 || amount > 1000000000 || validateText(reason, 200) != nil {
		return ErrInvalid
	}
	_, err := s.Command(ctx, reserve(s.World), key, "monetary", struct {
		Target string
		Amount int64
		Mint   bool
		Reason string
	}{target, amount, mint, reason}, func(tx pgx.Tx) (any, error) {
		from, to, kind := account(control(s.World)), account(target), "MINT"
		if !mint {
			from, to, kind = to, from, "BURN"
		}
		if err := s.transfer(ctx, tx, "monetary:"+key, kind, from, to, amount); err != nil {
			return nil, err
		}
		return map[string]any{"reason": reason, "amount_minor": amount}, s.event(ctx, tx, kind, key, map[string]any{"reason": reason, "amount_minor": amount})
	})
	return err
}
func (s *Store) modifier(ctx context.Context, tx pgx.Tx, region, code string, tick int64) (int64, error) {
	var bp int64
	err := tx.QueryRow(ctx, "SELECT COALESCE(min(multiplier_bp),10000) FROM economy.production_effects WHERE world_id=$1 AND region_id=$2 AND recipe=$3 AND starts_tick<=$4 AND ends_tick>=$4", s.World, region, code, tick).Scan(&bp)
	return bp, err
}
func (s *Store) ScheduleEffect(ctx context.Context, key, region, code string, bp, start, end int64, reason string) error {
	if bp < 0 || bp > 20000 || start < 1 || end < start || validateText(reason, 200) != nil {
		return ErrInvalid
	}
	if _, ok := s.Rules.Recipe(code); !ok {
		return ErrInvalid
	}
	_, err := s.Command(ctx, reserve(s.World), key, "production_effect", struct {
		Region, Code   string
		BP, Start, End int64
		Reason         string
	}{region, code, bp, start, end, reason}, func(tx pgx.Tx) (any, error) {
		if err := s.leaf(ctx, tx, region); err != nil {
			return nil, err
		}
		effect := id(s.World + ":effect:" + key)
		if _, err := tx.Exec(ctx, "INSERT INTO economy.production_effects VALUES($1,$2,$3,$4,$5,$6,$7,$8)", effect, s.World, region, code, bp, start, end, reason); err != nil {
			return nil, err
		}
		return map[string]string{"id": effect}, s.event(ctx, tx, "ECONOMIC_EFFECT_SCHEDULED", key, map[string]any{"reason": reason, "multiplier_bp": bp, "starts_tick": start, "ends_tick": end})
	})
	return err
}
