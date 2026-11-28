package economy

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

type BusinessRequest struct {
	Name   string `json:"name"`
	Region string `json:"region_id"`
	Recipe string `json:"recipe"`
}

func (s *Store) CreateBusiness(ctx context.Context, player, key string, req BusinessRequest) ([]byte, error) {
	return s.Command(ctx, player, key, "business", req, func(tx pgx.Tx) (any, error) {
		if validateText(req.Name, 60) != nil {
			return nil, ErrInvalid
		}
		if _, ok := s.Rules.Recipe(req.Recipe); !ok {
			return nil, ErrInvalid
		}
		if err := s.leaf(ctx, tx, req.Region); err != nil {
			return nil, err
		}
		var n int64
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM economy.actors WHERE owner_id=$1", player).Scan(&n); err != nil {
			return nil, err
		}
		if n >= 3 {
			return nil, ErrCapacity
		}
		a := Actor{ID: id(player + ":business:" + key), Kind: "business", Name: req.Name, Region: req.Region, Owner: player}
		if err := s.createActor(ctx, tx, a); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO economy.businesses(actor_id,recipe,facility_capacity,employee_capacity,npc) VALUES($1,$2,10,10,false)", a.ID, req.Recipe); err != nil {
			return nil, err
		}
		if err := s.transfer(ctx, tx, "capital:"+a.ID, "BUSINESS_CAPITAL", account(player), account(a.ID), 1000); err != nil {
			return nil, err
		}
		if err := s.transfer(ctx, tx, "registration:"+a.ID, "BUSINESS_REGISTRATION", account(player), account(treasury(s.World, req.Region)), 100); err != nil {
			return nil, err
		}
		a.Balance = 1000
		return a, nil
	})
}

type TransferRequest struct {
	From   string `json:"from_actor_id"`
	To     string `json:"to_actor_id"`
	Amount int64  `json:"amount_minor"`
}

func (s *Store) Capital(ctx context.Context, player, key string, req TransferRequest) ([]byte, error) {
	return s.Command(ctx, player, key, "capital_transfer", req, func(tx pgx.Tx) (any, error) {
		if req.From == req.To || req.Amount < 1 || req.Amount > 1000000000 {
			return nil, ErrInvalid
		}
		if err := s.owned(ctx, tx, player, req.From); err != nil {
			return nil, err
		}
		if err := s.owned(ctx, tx, player, req.To); err != nil {
			return nil, err
		}
		if err := s.transfer(ctx, tx, "capital-transfer:"+player+":"+key, "OWNER_CAPITAL_TRANSFER", account(req.From), account(req.To), req.Amount); err != nil {
			return nil, err
		}
		return map[string]any{"transferred_minor": req.Amount}, nil
	})
}

type ProductionRequest struct {
	Business string `json:"business_id"`
	Batches  int64  `json:"batches"`
}

func (s *Store) StartProduction(ctx context.Context, player, key string, req ProductionRequest, now time.Time) ([]byte, error) {
	return s.Command(ctx, player, key, "production", req, func(tx pgx.Tx) (any, error) {
		if req.Batches < 1 || req.Batches > 1000 {
			return nil, ErrInvalid
		}
		if err := s.owned(ctx, tx, player, req.Business); err != nil {
			return nil, err
		}
		a, err := s.actor(ctx, tx, req.Business)
		if err != nil {
			return nil, err
		}
		var code, status string
		var facility, employees int64
		var npc bool
		if err = tx.QueryRow(ctx, "SELECT recipe,facility_capacity,employee_capacity,npc,status FROM economy.businesses WHERE actor_id=$1", a.ID).Scan(&code, &facility, &employees, &npc, &status); err != nil {
			return nil, err
		}
		if npc || status != "active" {
			return nil, ErrForbidden
		}
		recipe, ok := s.Rules.Recipe(code)
		if !ok {
			return nil, ErrInvalid
		}
		var activeBusiness, activeRegion, activeCapacity, availableLabor int64
		if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(batches),0) FROM economy.production_jobs WHERE business_id=$1 AND status='running'", a.ID).Scan(&activeBusiness); err != nil {
			return nil, err
		}
		if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(labor_units),0) FROM economy.production_jobs WHERE region_id=$1 AND status='running'", a.Region).Scan(&activeRegion); err != nil {
			return nil, err
		}
		var projectLabor int64
		if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(labor_units),0) FROM economy.public_projects WHERE region_id=$1 AND status='construction'", a.Region).Scan(&projectLabor); err != nil {
			return nil, err
		}
		activeRegion += projectLabor
		if s.PublicLabor != nil {
			extra, err := s.PublicLabor(ctx, tx, a.Region)
			if err != nil {
				return nil, err
			}
			activeRegion += extra
		}
		if err = tx.QueryRow(ctx, "SELECT COALESCE(sum(capacity_units),0) FROM economy.production_jobs WHERE region_id=$1 AND capacity_code=$2 AND status='running'", a.Region, recipe.Capacity).Scan(&activeCapacity); err != nil {
			return nil, err
		}
		if recipe.Capacity == "FARM_LAND" {
			var leased int64
			if err = tx.QueryRow(ctx, `SELECT count(*) FROM life.farm_plots p WHERE world_id=$1 AND region_id=$2 AND
 (lease_ends_at>$3 OR EXISTS(SELECT 1 FROM life.crop_cycles c WHERE c.plot_id=p.id AND c.status='planted'))`, s.World, a.Region, now.UTC()).Scan(&leased); err != nil {
				return nil, err
			}
			activeCapacity += leased
		}
		if err = tx.QueryRow(ctx, "SELECT sum(working_age_count-employed_count) FROM world.population_cohorts WHERE region_id=$1", a.Region).Scan(&availableLabor); err != nil {
			return nil, err
		}
		var capacity int64
		if err = tx.QueryRow(ctx, "SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code=$2", a.Region, recipe.Capacity).Scan(&capacity); err != nil {
			return nil, err
		}
		if req.Batches+activeBusiness > min(facility, employees) || req.Batches+activeRegion > availableLabor || req.Batches+activeCapacity > capacity {
			return nil, ErrCapacity
		}
		j := Job{ID: id(player + ":production:" + key), Business: a.ID, Recipe: code, Batches: req.Batches, Wage: recipe.Wage * req.Batches, Status: "running", Finish: now.UTC().Add(time.Duration(recipe.Seconds) * time.Second)}
		cost := int64(0)
		if recipe.Input != "" {
			cost, err = s.move(ctx, tx, a.ID, a.ID, a.Region, a.Region, recipe.Input, "available", "reserved", recipe.InputQuantity*req.Batches, "PRODUCTION_RESERVE", j.ID)
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO economy.inventory_reservations VALUES($1,$2,$3,$4,$5,'production',$6)", j.ID, s.World, a.ID, a.Region, recipe.Input, recipe.InputQuantity*req.Batches); err != nil {
				return nil, err
			}
		}
		for _, res := range []struct {
			code     string
			quantity int64
		}{{"WATER", recipe.Water * req.Batches}, {"FOREST", recipe.Forest * req.Batches}} {
			if res.quantity == 0 {
				continue
			}
			tag, err := tx.Exec(ctx, "UPDATE world.region_resources SET quantity=quantity-$3 WHERE region_id=$1 AND resource_code=$2 AND quantity>=$3", a.Region, res.code, res.quantity)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrCapacity
			}
		}
		var soil, weather, infra int
		if err = tx.QueryRow(ctx, "SELECT (SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='SOIL_QUALITY'),weather,infrastructure FROM world.region_states WHERE region_id=$1", a.Region).Scan(&soil, &weather, &infra); err != nil {
			return nil, err
		}
		j.Output = Yield(recipe.Output, req.Batches, soil, weather, infra, code == "GRAIN" || code == "VEGETABLE")
		var tick int64
		if err = tx.QueryRow(ctx, "SELECT last_tick FROM economy.states WHERE world_id=$1", s.World).Scan(&tick); err != nil {
			return nil, err
		}
		modifier, err := s.modifier(ctx, tx, a.Region, code, tick)
		if err != nil {
			return nil, err
		}
		j.Output = j.Output * modifier / 10000
		if j.Output == 0 {
			return nil, ErrCapacity
		}
		wageAccount, err := s.ensureEscrow(ctx, tx, a.ID, j.ID)
		if err != nil {
			return nil, err
		}
		if err = s.transfer(ctx, tx, "job-fund:"+j.ID, "PRODUCTION_WAGE_ESCROW", account(a.ID), wageAccount, j.Wage); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO economy.production_jobs(id,world_id,business_id,region_id,recipe,batches,output_quantity,output_cost_minor,wage_minor,labor_units,capacity_code,capacity_units,status,started_at,finish_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$6,$10,$6,'running',$11,$12)", j.ID, s.World, a.ID, a.Region, code, req.Batches, j.Output, cost+j.Wage, j.Wage, recipe.Capacity, now.UTC(), j.Finish); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE world.worlds SET state_version=state_version+1 WHERE id=$1", s.World); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE world.region_states SET version=version+1 WHERE region_id=$1", a.Region); err != nil {
			return nil, err
		}
		return j, nil
	})
}
func (s *Store) CancelProduction(ctx context.Context, player, key, jobID string, now time.Time) ([]byte, error) {
	return s.Command(ctx, player, key, "cancel_production", jobID, func(tx pgx.Tx) (any, error) {
		var a, region, code, status string
		var batches, wage int64
		var finish time.Time
		if err := tx.QueryRow(ctx, "SELECT business_id::text,region_id::text,recipe,status,batches,wage_minor,finish_at FROM economy.production_jobs WHERE world_id=$1 AND id=$2", s.World, jobID).Scan(&a, &region, &code, &status, &batches, &wage, &finish); err != nil {
			return nil, err
		}
		if err := s.owned(ctx, tx, player, a); err != nil {
			return nil, err
		}
		if status != "running" || !now.Before(finish) {
			return nil, ErrConflict
		}
		recipe, _ := s.Rules.Recipe(code)
		if recipe.Input != "" {
			if _, err := s.move(ctx, tx, a, a, region, region, recipe.Input, "reserved", "available", recipe.InputQuantity*batches, "PRODUCTION_CANCEL", jobID); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, "UPDATE economy.inventory_reservations SET remaining=0 WHERE id=$1", jobID); err != nil {
				return nil, err
			}
		}
		if err := s.transfer(ctx, tx, "job-cancel:"+jobID, "PRODUCTION_WAGE_REFUND", escrow(a, jobID), account(a), wage); err != nil {
			return nil, err
		}
		// Water/forest were consumed when work began and are intentionally not refunded.
		if _, err := tx.Exec(ctx, "UPDATE economy.production_jobs SET status='cancelled',completed_at=$2 WHERE id=$1", jobID, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]string{"id": jobID, "status": "cancelled"}, nil
	})
}
func (s *Store) StartWork(ctx context.Context, player, key, employer string, now time.Time) ([]byte, error) {
	return s.Command(ctx, player, key, "work", employer, func(tx pgx.Tx) (any, error) {
		if s.PublicWorkBusy != nil {
			busy, err := s.PublicWorkBusy(ctx, tx, player)
			if err != nil {
				return nil, err
			}
			if busy {
				return nil, ErrCapacity
			}
		}
		a, err := s.actor(ctx, tx, player)
		if err != nil {
			return nil, err
		}
		e, err := s.actor(ctx, tx, employer)
		if err != nil {
			return nil, err
		}
		if a.Region != e.Region {
			return nil, ErrForbidden
		}
		var capacity int64
		if err = tx.QueryRow(ctx, "SELECT employee_capacity FROM economy.businesses WHERE actor_id=$1 AND npc AND status='active'", employer).Scan(&capacity); err != nil {
			return nil, err
		}
		var active, recent int64
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM economy.employment_contracts WHERE employer_id=$1 AND status='running'", employer).Scan(&active); err != nil {
			return nil, err
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM economy.employment_contracts WHERE employee_id=$1 AND (status='running' OR ($3::bigint>0 AND starts_at>$2))", player, now.Add(-time.Duration(s.Rules.WorkCooldownSeconds)*time.Second), s.Rules.WorkCooldownSeconds).Scan(&recent); err != nil {
			return nil, err
		}
		if active >= capacity || recent > 0 {
			return nil, ErrCapacity
		}
		ref := id(player + ":work:" + key)
		if s.PersonalAction != nil {
			if err = s.PersonalAction(ctx, tx, player, "work", ref, now); err != nil {
				return nil, err
			}
		}
		wage := s.Rules.WorkWage
		esc, err := s.ensureEscrow(ctx, tx, employer, ref)
		if err != nil {
			return nil, err
		}
		if err = s.transfer(ctx, tx, "work-fund:"+ref, "EMPLOYMENT_ESCROW", account(employer), esc, wage); err != nil {
			return nil, err
		}
		finish := now.UTC().Add(time.Duration(s.Rules.WorkSeconds) * time.Second)
		if _, err = tx.Exec(ctx, "INSERT INTO economy.employment_contracts(id,world_id,employer_id,employee_id,wage_minor,starts_at,ends_at,status) VALUES($1,$2,$3,$4,$5,$6,$7,'running')", ref, s.World, employer, player, wage, now.UTC(), finish); err != nil {
			return nil, err
		}
		return map[string]any{"id": ref, "finish_at": finish, "wage_minor": wage, "status": "running"}, nil
	})
}
func (s *Store) CompleteDue(ctx context.Context, now time.Time) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		var changed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM economy.production_jobs WHERE world_id=$1 AND status='running' AND finish_at<=$2)
  OR EXISTS(SELECT 1 FROM economy.employment_contracts WHERE world_id=$1 AND status='running' AND ends_at<=$2)
  OR EXISTS(SELECT 1 FROM economy.shipments WHERE world_id=$1 AND status='in_transit' AND arrives_at<=$2)
  OR EXISTS(SELECT 1 FROM economy.public_projects WHERE world_id=$1 AND status='construction' AND finish_at<=$2)`, s.World, now.UTC()).Scan(&changed); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id::text,business_id::text,region_id::text,recipe,batches,output_quantity,wage_minor FROM economy.production_jobs WHERE world_id=$1 AND status='running' AND finish_at<=$2 ORDER BY finish_at,id LIMIT 100 FOR UPDATE", s.World, now.UTC())
		if err != nil {
			return err
		}
		type dueJob struct {
			id, a, region, code   string
			batches, output, wage int64
		}
		jobs := []dueJob{}
		for rows.Next() {
			var j dueJob
			if err = rows.Scan(&j.id, &j.a, &j.region, &j.code, &j.batches, &j.output, &j.wage); err != nil {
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
			recipe, ok := s.Rules.Recipe(j.code)
			if !ok {
				return ErrInvalid
			}
			cost := int64(0)
			if recipe.Input != "" {
				cost, err = s.take(ctx, tx, j.a, j.region, recipe.Input, "reserved", recipe.InputQuantity*j.batches, "PRODUCTION_INPUT", j.id)
				if err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "UPDATE economy.inventory_reservations SET remaining=0 WHERE id=$1", j.id); err != nil {
					return err
				}
			}
			if err = s.transfer(ctx, tx, "job-wage:"+j.id, "PRODUCTION_WAGE", escrow(j.a, j.id), account(household(s.World, j.region)), j.wage); err != nil {
				return err
			}
			if err = s.movement(ctx, tx, j.a, j.region, j.code, "available", j.output, cost+j.wage, "PRODUCTION_OUTPUT", j.id); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE economy.production_jobs SET status='completed',output_cost_minor=$2,completed_at=$3 WHERE id=$1", j.id, cost+j.wage, now.UTC()); err != nil {
				return err
			}
			if err = s.event(ctx, tx, "PRODUCTION_COMPLETED", j.id, map[string]any{"quantity": j.output}); err != nil {
				return err
			}
		}
		rows, err = tx.Query(ctx, "SELECT id::text,employer_id::text,employee_id::text,wage_minor FROM economy.employment_contracts WHERE world_id=$1 AND status='running' AND ends_at<=$2 ORDER BY ends_at,id LIMIT 100 FOR UPDATE", s.World, now.UTC())
		if err != nil {
			return err
		}
		type dueWork struct {
			id, employer, employee string
			wage                   int64
		}
		work := []dueWork{}
		for rows.Next() {
			var j dueWork
			if err = rows.Scan(&j.id, &j.employer, &j.employee, &j.wage); err != nil {
				rows.Close()
				return err
			}
			work = append(work, j)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, j := range work {
			if err = s.transfer(ctx, tx, "work-wage:"+j.id, "EMPLOYMENT_WAGE", escrow(j.employer, j.id), account(j.employee), j.wage); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE economy.employment_contracts SET status='completed',completed_at=$2 WHERE id=$1", j.id, now.UTC()); err != nil {
				return err
			}
			if err = s.event(ctx, tx, "WORK_COMPLETED", j.id, map[string]any{"wage_minor": j.wage}); err != nil {
				return err
			}
		}
		if err = s.deliverDue(ctx, tx, now); err != nil {
			return err
		}
		if err = s.completeProjects(ctx, tx, now); err != nil {
			return err
		}
		if changed {
			_, err = tx.Exec(ctx, "UPDATE economy.states SET version=version+1 WHERE world_id=$1", s.World)
		}
		return err
	})
}
func (s *Store) Work(ctx context.Context, log func(error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			run, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := s.CompleteDue(run, now)
			if err == nil {
				err = s.PublishEvents(run)
			}
			cancel()
			if err != nil && ctx.Err() == nil {
				log(fmt.Errorf("economy durable worker: %w", err))
			}
		}
	}
}
