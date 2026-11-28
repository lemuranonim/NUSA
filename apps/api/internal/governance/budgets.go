package governance

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

var categories = []string{"INFRASTRUCTURE", "ECONOMIC_DEVELOPMENT", "PUBLIC_SERVICES", "ADMINISTRATION", "EMERGENCY"}

func (s *Service) seedBudget(ctx context.Context, tx pgx.Tx, region string, now time.Time) error {
	f, err := s.Economy.PublicFunds(ctx, tx, region)
	if err != nil {
		return err
	}
	fiscal := id(s.World + ":fiscal:" + region)
	budget := id(fiscal + ":revision:1")
	if _, err = tx.Exec(ctx, "INSERT INTO governance.fiscal_periods VALUES($1,$2,$3,$4,$5,'active')", fiscal, s.World, region, now.UTC(), now.Add(365*24*time.Hour).UTC()); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO governance.budgets(id,world_id,fiscal_id,revision,status,created_at) VALUES($1,$2,$3,1,'approved',$4)", budget, s.World, fiscal, now.UTC()); err != nil {
		return err
	}
	infra := max(f.Authorized*40/100, f.Spent+f.Committed)
	rest := f.Authorized - infra
	amounts := []int64{infra, rest * 50 / 100, rest * 30 / 100, rest * 10 / 100, rest - rest*50/100 - rest*30/100 - rest*10/100}
	for i, c := range categories {
		spent, committed := int64(0), int64(0)
		if i == 0 {
			spent, committed = f.Spent, f.Committed
		}
		if _, err = tx.Exec(ctx, "INSERT INTO governance.budget_lines VALUES($1,$2,$3,$4,$5,$6)", id(budget+":"+c), budget, c, amounts[i], spent, committed); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO governance.budget_commitments(id,world_id,region_id,line_id,original_line_id,legacy_project_id,ceiling_minor,remaining_minor,spent_minor,status)
 SELECT p.id,$1,p.region_id,$3,$3,p.id,p.ceiling_minor,p.ceiling_minor,0,'active' FROM economy.public_projects p WHERE p.world_id=$1 AND p.region_id=$2 AND p.status='construction'`, s.World, region, id(budget+":INFRASTRUCTURE"))
	return err
}
func (s *Service) LegacySettled(ctx context.Context, tx pgx.Tx, project string, ceiling, spent int64) error {
	var line, region string
	err := tx.QueryRow(ctx, "SELECT line_id::text,region_id::text FROM governance.budget_commitments WHERE world_id=$1 AND legacy_project_id=$2 AND status='active'", s.World, project).Scan(&line, &region)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.budget_lines SET committed_minor=committed_minor-$2,spent_minor=spent_minor+$3 WHERE id=$1", line, ceiling, spent); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.budget_commitments SET remaining_minor=0,spent_minor=$2,status='settled' WHERE legacy_project_id=$1", project, spent); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE governance.performance SET completed_projects=completed_projects+1 WHERE region_id=$1", region)
	return err
}
func (s *Service) commit(ctx context.Context, tx pgx.Tx, ref, region, category, project, policy string, amount int64) error {
	var line string
	var free int64
	if err := tx.QueryRow(ctx, `SELECT l.id::text,l.authorized_minor-l.spent_minor-l.committed_minor FROM governance.budget_lines l JOIN governance.budgets b ON b.id=l.budget_id JOIN governance.fiscal_periods f ON f.id=b.fiscal_id WHERE b.world_id=$1 AND f.region_id=$2 AND f.status='active' AND b.status='approved' AND l.category=$3`, s.World, region, category).Scan(&line, &free); err != nil {
		return err
	}
	if amount <= 0 || free < amount {
		s.BudgetFailures.Add(1)
		return ErrFunds
	}
	if err := s.Economy.CommitPublicFunds(ctx, tx, ref, region, amount); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE governance.budget_lines SET committed_minor=committed_minor+$2 WHERE id=$1", line, amount); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO governance.budget_commitments(id,world_id,region_id,line_id,original_line_id,project_id,policy_id,ceiling_minor,remaining_minor,status) VALUES($1,$2,$3,$4,$4,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,$7,$7,'active')", ref, s.World, region, line, project, policy, amount)
	return err
}
func (s *Service) spend(ctx context.Context, tx pgx.Tx, ref, region, payee, invoice string, amount int64) error {
	var line string
	var remaining int64
	if err := tx.QueryRow(ctx, "SELECT line_id::text,remaining_minor FROM governance.budget_commitments WHERE world_id=$1 AND id=$2 AND status='active'", s.World, ref).Scan(&line, &remaining); err != nil {
		return err
	}
	if amount <= 0 || remaining < amount {
		return ErrFunds
	}
	if err := s.Economy.SpendPublicFunds(ctx, tx, ref, region, payee, invoice, amount); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE governance.budget_lines SET committed_minor=committed_minor-$2,spent_minor=spent_minor+$2 WHERE id=$1", line, amount); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE governance.budget_commitments SET remaining_minor=remaining_minor-$2,spent_minor=spent_minor+$2 WHERE id=$1", ref, amount)
	return err
}
func (s *Service) release(ctx context.Context, tx pgx.Tx, ref, region string) error {
	var line string
	var remaining int64
	if err := tx.QueryRow(ctx, "SELECT line_id::text,remaining_minor FROM governance.budget_commitments WHERE world_id=$1 AND id=$2 AND status='active'", s.World, ref).Scan(&line, &remaining); err != nil {
		return err
	}
	if err := s.Economy.RefundPublicFunds(ctx, tx, ref, region, remaining); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE governance.budget_lines SET committed_minor=committed_minor-$2 WHERE id=$1", line, remaining); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE governance.budget_commitments SET remaining_minor=0,status='settled' WHERE id=$1", ref)
	return err
}

type BudgetRequest struct {
	Region string           `json:"region_id"`
	Lines  map[string]int64 `json:"lines"`
}

func (s *Service) DraftBudget(ctx context.Context, actor, key string, req BudgetRequest, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "budget.draft", req, now, func(tx pgx.Tx) (any, error) {
		if err := s.check(ctx, tx, actor, req.Region, "budget.draft", now); err != nil {
			return nil, err
		}
		if len(req.Lines) != len(categories) {
			return nil, ErrInvalid
		}
		total := int64(0)
		for _, c := range categories {
			q, ok := req.Lines[c]
			if !ok || q < 0 || q > 1000000000 {
				return nil, ErrInvalid
			}
			total += q
		}
		funds, err := s.Economy.PublicFunds(ctx, tx, req.Region)
		if err != nil {
			return nil, err
		}
		if total > funds.Cash+funds.Spent+funds.Committed {
			return nil, ErrFunds
		}
		var fiscal, base string
		var revision int
		if err = tx.QueryRow(ctx, `SELECT f.id::text,b.id::text,(SELECT COALESCE(max(revision),0)+1 FROM governance.budgets WHERE fiscal_id=f.id) FROM governance.fiscal_periods f JOIN governance.budgets b ON b.fiscal_id=f.id AND b.status='approved' WHERE f.world_id=$1 AND f.region_id=$2 AND f.status='active'`, s.World, req.Region).Scan(&fiscal, &base, &revision); err != nil {
			return nil, err
		}
		budget := id(actor + ":budget:" + key)
		if _, err = tx.Exec(ctx, "INSERT INTO governance.budgets(id,world_id,fiscal_id,revision,base_budget_id,status,created_at) VALUES($1,$2,$3,$4,$5,'draft',$6)", budget, s.World, fiscal, revision, base, now.UTC()); err != nil {
			return nil, err
		}
		for _, c := range categories {
			if _, err = tx.Exec(ctx, "INSERT INTO governance.budget_lines(id,budget_id,category,authorized_minor) VALUES($1,$2,$3,$4)", id(budget+":"+c), budget, c, req.Lines[c]); err != nil {
				return nil, err
			}
		}
		return map[string]any{"id": budget, "revision": revision, "status": "draft"}, s.audit(ctx, tx, "budget-draft:"+budget, "governance.budget.drafted", req.Region, actor, budget, map[string]int64{"authorized_minor": total}, "public", now)
	})
}
func (s *Service) SubmitBudget(ctx context.Context, actor, key, budget string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "budget.submit", budget, now, func(tx pgx.Tx) (any, error) {
		var region, status string
		var existing *string
		if err := tx.QueryRow(ctx, "SELECT f.region_id::text,b.status,b.proposal_id::text FROM governance.budgets b JOIN governance.fiscal_periods f ON f.id=b.fiscal_id WHERE b.world_id=$1 AND b.id=$2", s.World, budget).Scan(&region, &status, &existing); err != nil {
			return nil, err
		}
		if err := s.check(ctx, tx, actor, region, "budget.draft", now); err != nil {
			return nil, err
		}
		if status != "draft" || existing != nil {
			return nil, ErrState
		}
		proposal, err := s.propose(ctx, tx, actor, ProposalRequest{region, "BUDGET", Params{BudgetID: budget}}, id(budget+":approval"), now)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.budgets SET proposal_id=$2 WHERE id=$1", budget, proposal); err != nil {
			return nil, err
		}
		return map[string]string{"proposal_id": proposal, "status": "deliberation"}, nil
	})
}
func (s *Service) approveBudget(ctx context.Context, tx pgx.Tx, budget, region string, now time.Time) error {
	var base, fiscal string
	if err := tx.QueryRow(ctx, "SELECT base_budget_id::text,fiscal_id::text FROM governance.budgets WHERE world_id=$1 AND id=$2 AND status='draft'", s.World, budget).Scan(&base, &fiscal); err != nil {
		return err
	}
	var current string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM governance.budgets WHERE fiscal_id=$1 AND status='approved'", fiscal).Scan(&current); err != nil {
		return err
	}
	if base != current {
		return ErrState
	}
	type row struct {
		category               string
		auth, spent, committed int64
	}
	rows, err := tx.Query(ctx, "SELECT n.category,n.authorized_minor,o.spent_minor,o.committed_minor FROM governance.budget_lines n JOIN governance.budget_lines o ON o.budget_id=$2 AND o.category=n.category WHERE n.budget_id=$1 ORDER BY n.category", budget, base)
	if err != nil {
		return err
	}
	lines := []row{}
	total := int64(0)
	for rows.Next() {
		var r row
		if err = rows.Scan(&r.category, &r.auth, &r.spent, &r.committed); err != nil {
			rows.Close()
			return err
		}
		lines = append(lines, r)
		total += r.auth
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, r := range lines {
		if r.auth < r.spent+r.committed {
			return ErrFunds
		}
	}
	if err = s.Economy.SetPublicAuthorization(ctx, tx, region, total); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.budgets SET status='superseded' WHERE id=$1", base); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.budgets SET status='approved' WHERE id=$1", budget); err != nil {
		return err
	}
	for _, r := range lines {
		line := id(budget + ":" + r.category)
		if _, err = tx.Exec(ctx, "UPDATE governance.budget_lines SET spent_minor=$2,committed_minor=$3 WHERE id=$1", line, r.spent, r.committed); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE governance.budget_commitments SET line_id=$1 WHERE line_id=$2 AND status='active'", line, id(base+":"+r.category)); err != nil {
			return err
		}
	}
	return s.audit(ctx, tx, "budget-approved:"+budget, "governance.budget.approved", region, "", budget, map[string]any{"revision_preserves_obligations": true, "authorized_minor": total}, "public", now)
}
