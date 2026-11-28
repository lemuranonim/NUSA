package economy

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// These methods are in-process services. No corresponding arbitrary treasury
// mutation endpoint is exposed; governance supplies its checked authorization.
func (s *Store) WithWorldTransaction(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.transaction(ctx, fn)
}

type PublicFunds struct {
	Actor                              string
	Cash, Authorized, Spent, Committed int64
}

func (s *Store) PublicFunds(ctx context.Context, tx pgx.Tx, region string) (PublicFunds, error) {
	f := PublicFunds{Actor: treasury(s.World, region)}
	err := tx.QueryRow(ctx, `SELECT m.balance_minor,b.allocated_minor,b.spent_minor,b.committed_minor FROM economy.government_budgets b JOIN economy.money_accounts m ON m.actor_id=$3 AND m.purpose='cash' WHERE b.world_id=$1 AND b.region_id=$2`, s.World, region, f.Actor).Scan(&f.Cash, &f.Authorized, &f.Spent, &f.Committed)
	return f, err
}
func (s *Store) CommitPublicFunds(ctx context.Context, tx pgx.Tx, ref, region string, amount int64) error {
	if amount < 1 {
		return ErrInvalid
	}
	f, err := s.PublicFunds(ctx, tx, region)
	if err != nil {
		return err
	}
	if f.Cash < amount || f.Authorized-f.Spent-f.Committed < amount {
		return ErrFunds
	}
	esc, err := s.ensureEscrow(ctx, tx, f.Actor, ref)
	if err != nil {
		return err
	}
	if err = s.transfer(ctx, tx, "gov-fund:"+ref, "PUBLIC_PROJECT_COMMITMENT", account(f.Actor), esc, amount); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE economy.government_budgets SET committed_minor=committed_minor+$3 WHERE world_id=$1 AND region_id=$2", s.World, region, amount)
	return err
}
func (s *Store) SpendPublicFunds(ctx context.Context, tx pgx.Tx, ref, region, payee, invoice string, amount int64) error {
	if amount < 1 {
		return ErrInvalid
	}
	var kind string
	if err := tx.QueryRow(ctx, "SELECT kind FROM economy.actors WHERE world_id=$1 AND id=$2", s.World, payee).Scan(&kind); err != nil {
		return err
	}
	if kind == "control" || kind == "reserve" {
		return ErrForbidden
	}
	if err := s.transfer(ctx, tx, "gov-pay:"+invoice, "PUBLIC_CONTRACT_PAYMENT", escrow(treasury(s.World, region), ref), account(payee), amount); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "UPDATE economy.government_budgets SET committed_minor=committed_minor-$3,spent_minor=spent_minor+$3 WHERE world_id=$1 AND region_id=$2 AND committed_minor>=$3", s.World, region, amount)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrFunds
	}
	return nil
}
func (s *Store) RefundPublicFunds(ctx context.Context, tx pgx.Tx, ref, region string, amount int64) error {
	if amount == 0 {
		return nil
	}
	if amount < 0 {
		return ErrInvalid
	}
	actor := treasury(s.World, region)
	if err := s.transfer(ctx, tx, "gov-refund:"+ref, "PUBLIC_PROJECT_UNUSED_FUNDS", escrow(actor, ref), account(actor), amount); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "UPDATE economy.government_budgets SET committed_minor=committed_minor-$3 WHERE world_id=$1 AND region_id=$2 AND committed_minor>=$3", s.World, region, amount)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrFunds
	}
	return nil
}
func (s *Store) SetPublicAuthorization(ctx context.Context, tx pgx.Tx, region string, amount int64) error {
	f, err := s.PublicFunds(ctx, tx, region)
	if err != nil {
		return err
	}
	if amount < f.Spent+f.Committed || amount > f.Cash+f.Spent+f.Committed {
		return ErrFunds
	}
	_, err = tx.Exec(ctx, "UPDATE economy.government_budgets SET allocated_minor=$3 WHERE world_id=$1 AND region_id=$2", s.World, region, amount)
	return err
}
func (s *Store) GovernmentHousehold(region string) string { return household(s.World, region) }
func (s *Store) SupplyAvailable(ctx context.Context, tx pgx.Tx, business, region, code string) (int64, error) {
	q, _, err := s.stock(ctx, tx, business, region, code, "available")
	return q, err
}
func (s *Store) ReservePublicSupply(ctx context.Context, tx pgx.Tx, ref, business, region, code string, q int64, npcRelease bool) error {
	if npcRelease {
		var isNPC bool
		if err := tx.QueryRow(ctx, "SELECT npc FROM economy.businesses WHERE actor_id=$1", business).Scan(&isNPC); err != nil {
			return err
		}
		if !isNPC {
			return ErrForbidden
		}
		available, _, err := s.stock(ctx, tx, business, region, code, "available")
		if err != nil {
			return err
		}
		if available < q {
			rows, err := tx.Query(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE world_id=$1 AND actor_id=$2 AND region_id=$3 AND commodity=$4 AND side='sell' AND status='open' ORDER BY sequence", s.World, business, region, code)
			if err != nil {
				return err
			}
			orders := []Order{}
			for rows.Next() {
				o, err := scanOrder(rows)
				if err != nil {
					rows.Close()
					return err
				}
				orders = append(orders, o)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			for i := range orders {
				if err = s.cancelOrder(ctx, tx, &orders[i]); err != nil {
					return err
				}
			}
		}
	}
	if _, err := s.move(ctx, tx, business, business, region, region, code, "available", "reserved", q, "PROCUREMENT_RESERVE", ref); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO economy.inventory_reservations VALUES($1,$2,$3,$4,$5,'procurement',$6)", ref, s.World, business, region, code, q)
	return err
}
func (s *Store) ReleasePublicSupply(ctx context.Context, tx pgx.Tx, ref, business, region, code string) error {
	var q int64
	if err := tx.QueryRow(ctx, "SELECT remaining FROM economy.inventory_reservations WHERE id=$1", ref).Scan(&q); err != nil {
		return err
	}
	if q == 0 {
		return nil
	}
	if _, err := s.move(ctx, tx, business, business, region, region, code, "reserved", "available", q, "PROCUREMENT_RELEASE", ref); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE economy.inventory_reservations SET remaining=0 WHERE id=$1", ref)
	return err
}
func (s *Store) ReceivePublicSupply(ctx context.Context, tx pgx.Tx, ref, business, region, code string, q, cost int64) error {
	if _, err := s.take(ctx, tx, business, region, code, "reserved", q, "PUBLIC_CONTRACT_TRANSFER", ref); err != nil {
		return err
	}
	if err := s.movement(ctx, tx, treasury(s.World, region), region, code, "available", q, cost, "PUBLIC_CONTRACT_TRANSFER", ref); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE economy.inventory_reservations SET remaining=remaining-$2 WHERE id=$1 AND remaining>=$2", ref, q)
	return err
}
func (s *Store) ConsumePublicMaterial(ctx context.Context, tx pgx.Tx, ref, region, code string, q int64) error {
	_, err := s.take(ctx, tx, treasury(s.World, region), region, code, "available", q, "PROJECT_MATERIAL", ref)
	return err
}
func (s *Store) ImprovePublicRoute(ctx context.Context, tx pgx.Tx, route string) error {
	tag, err := tx.Exec(ctx, "UPDATE economy.routes SET infrastructure=LEAST(100,infrastructure+10),version=version+1 WHERE world_id=$1 AND id=$2", s.World, route)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalid
	}
	return nil
}
func (s *Store) PublishGovernanceEvent(ctx context.Context, tx pgx.Tx, key, reference string, payload any) error {
	return s.event(ctx, tx, key, reference, payload)
}
