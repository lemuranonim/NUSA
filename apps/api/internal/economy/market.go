package economy

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

const orderColumns = "id::text,actor_id::text,region_id::text,commodity,side,price_minor,quantity,remaining,sequence,status,created_at"

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Actor, &o.Region, &o.Commodity, &o.Side, &o.Price, &o.Quantity, &o.Remaining, &o.Sequence, &o.Status, &o.CreatedAt)
	o.CreatedAt = o.CreatedAt.UTC()
	return o, err
}
func (s *Store) PlaceOrder(ctx context.Context, player, key string, req OrderRequest, now time.Time) ([]byte, error) {
	return s.Command(ctx, player, key, "order", req, func(tx pgx.Tx) (any, error) {
		if err := s.owned(ctx, tx, player, req.Actor); err != nil {
			return nil, err
		}
		return s.placeOrder(ctx, tx, req, player+":"+key, now)
	})
}
func (s *Store) placeOrder(ctx context.Context, tx pgx.Tx, req OrderRequest, ref string, now time.Time) (Order, error) {
	return s.placeFundedOrder(ctx, tx, req, ref, now, account(req.Actor))
}
func (s *Store) placeFundedOrder(ctx context.Context, tx pgx.Tx, req OrderRequest, ref string, now time.Time, funding string) (Order, error) {
	if _, ok := s.Rules.Recipe(req.Commodity); !ok {
		return Order{}, ErrInvalid
	}
	if (req.Side != "buy" && req.Side != "sell") || req.Price < 1 || req.Price > s.Rules.MaxPrice || req.Quantity < 1 || req.Quantity > s.Rules.MaxOrderQuantity {
		return Order{}, ErrInvalid
	}
	if err := s.leaf(ctx, tx, req.Region); err != nil {
		return Order{}, err
	}
	sequence, err := s.nextSequence(ctx, tx)
	if err != nil {
		return Order{}, err
	}
	o := Order{id(s.World + ":order:" + ref), req.Actor, req.Region, req.Commodity, req.Side, req.Price, req.Quantity, req.Quantity, sequence, "open", now.UTC()}
	if req.Side == "buy" {
		a, err := s.ensureEscrow(ctx, tx, req.Actor, o.ID)
		if err != nil {
			return o, err
		}
		if err = s.transfer(ctx, tx, "fund:"+o.ID, "ORDER_ESCROW", funding, a, o.Price*o.Quantity); err != nil {
			return o, err
		}
	} else {
		if _, err = s.move(ctx, tx, o.Actor, o.Actor, o.Region, o.Region, o.Commodity, "available", "reserved", o.Quantity, "ORDER_RESERVE", o.ID); err != nil {
			return o, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO economy.inventory_reservations VALUES($1,$2,$3,$4,$5,'order',$6)", o.ID, s.World, o.Actor, o.Region, o.Commodity, o.Quantity); err != nil {
			return o, err
		}
	}
	_, err = tx.Exec(ctx, "INSERT INTO economy.market_orders(id,world_id,actor_id,region_id,commodity,side,price_minor,quantity,remaining,sequence,status,created_at,funding_account_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,'open',$10,$11)", o.ID, s.World, o.Actor, o.Region, o.Commodity, o.Side, o.Price, o.Quantity, o.Sequence, o.CreatedAt, funding)
	if err != nil {
		return o, err
	}
	comparison, ordering, other := "price_minor<=$5", "price_minor ASC,sequence ASC", "sell"
	if o.Side == "sell" {
		comparison, ordering, other = "price_minor>=$5", "price_minor DESC,sequence ASC", "buy"
	}
	// Exclude actors with the same beneficial owner as well as direct self trades.
	rows, err := tx.Query(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE world_id=$1 AND region_id=$2 AND commodity=$3 AND side=$4 AND status='open' AND "+comparison+" AND actor_id<>$6 AND COALESCE((SELECT owner_id FROM economy.actors WHERE id=actor_id),actor_id)<>COALESCE((SELECT owner_id FROM economy.actors WHERE id=$6),$6::uuid) ORDER BY "+ordering+" LIMIT 1000 FOR UPDATE", s.World, o.Region, o.Commodity, other, o.Price, o.Actor)
	if err != nil {
		return o, err
	}
	resting := []Order{}
	for rows.Next() {
		v, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return o, err
		}
		resting = append(resting, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return o, err
	}
	for _, r := range resting {
		if o.Remaining == 0 {
			break
		}
		q := min(o.Remaining, r.Remaining)
		buy, sell := o, r
		if o.Side == "sell" {
			buy, sell = r, o
		}
		gross := q * r.Price
		bp := s.Rules.FeeBP
		if s.FeePolicy != nil {
			bp, err = s.FeePolicy(ctx, tx, o.Region)
			if err != nil {
				return o, err
			}
		}
		fee := Fee(gross, bp)
		refund := (buy.Price - r.Price) * q
		trade := id(s.World + ":trade:" + o.ID + ":" + r.ID)
		var refundAccount string
		if err = tx.QueryRow(ctx, "SELECT funding_account_id::text FROM economy.market_orders WHERE id=$1", buy.ID).Scan(&refundAccount); err != nil {
			return o, err
		}
		entries := []Entry{{escrow(buy.Actor, buy.ID), -(gross + refund)}, {account(sell.Actor), gross - fee}, {account(treasury(s.World, o.Region)), fee}, {refundAccount, refund}}
		if err = s.journal(ctx, tx, "trade:"+trade, "MARKET_SETTLEMENT", entries...); err != nil {
			return o, err
		}
		cost, err := s.take(ctx, tx, sell.Actor, o.Region, o.Commodity, "reserved", q, "MARKET_TRANSFER", trade)
		if err != nil {
			return o, err
		}
		if err = s.movement(ctx, tx, buy.Actor, o.Region, o.Commodity, "available", q, gross, "MARKET_TRANSFER", trade); err != nil {
			return o, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO economy.market_trades(id,world_id,buy_order,sell_order,region_id,commodity,quantity,price_minor,fee_minor,seller_cost_minor,created_at,economic_tick) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,(SELECT last_tick+1 FROM economy.states WHERE world_id=$2))", trade, s.World, buy.ID, sell.ID, o.Region, o.Commodity, q, r.Price, fee, cost, now.UTC()); err != nil {
			return o, err
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.inventory_reservations SET remaining=remaining-$2 WHERE id=$1", sell.ID, q); err != nil {
			return o, err
		}
		r.Remaining -= q
		o.Remaining -= q
		if _, err = tx.Exec(ctx, "UPDATE economy.market_orders SET remaining=$2,status=CASE WHEN $2::bigint=0 THEN 'filled' ELSE 'open' END WHERE id=$1", r.ID, r.Remaining); err != nil {
			return o, err
		}
		if err = s.event(ctx, tx, "MARKET_TRADE", trade, map[string]any{"quantity": q, "price_minor": r.Price, "fee_minor": fee}); err != nil {
			return o, err
		}
	}
	if o.Remaining == 0 {
		o.Status = "filled"
	}
	if _, err = tx.Exec(ctx, "UPDATE economy.market_orders SET remaining=$2,status=$3 WHERE id=$1", o.ID, o.Remaining, o.Status); err != nil {
		return o, err
	}
	if req.IOC && o.Remaining > 0 {
		if err = s.cancelOrder(ctx, tx, &o); err != nil {
			return o, err
		}
	}
	// Bound persisted book size as well as per-command matching work. Otherwise
	// an incoming GTC order could leave an eligible 1001st resting order crossed
	// after the bounded match scan, with no continuation job to settle it.
	var openOrders int64
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM economy.market_orders WHERE world_id=$1 AND region_id=$2 AND commodity=$3 AND status='open'", s.World, o.Region, o.Commodity).Scan(&openOrders); err != nil {
		return o, err
	}
	if openOrders > 1000 {
		return o, ErrCapacity
	}
	return o, nil
}
func (s *Store) cancelOrder(ctx context.Context, tx pgx.Tx, o *Order) error {
	if o.Status != "open" {
		return nil
	}
	if o.Side == "buy" {
		var refundAccount string
		if err := tx.QueryRow(ctx, "SELECT funding_account_id::text FROM economy.market_orders WHERE id=$1", o.ID).Scan(&refundAccount); err != nil {
			return err
		}
		if err := s.transfer(ctx, tx, "cancel:"+o.ID, "ORDER_REFUND", escrow(o.Actor, o.ID), refundAccount, o.Price*o.Remaining); err != nil {
			return err
		}
	} else {
		if _, err := s.move(ctx, tx, o.Actor, o.Actor, o.Region, o.Region, o.Commodity, "reserved", "available", o.Remaining, "ORDER_RELEASE", o.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE economy.inventory_reservations SET remaining=0 WHERE id=$1", o.ID); err != nil {
			return err
		}
	}
	o.Status = "cancelled"
	_, err := tx.Exec(ctx, "UPDATE economy.market_orders SET status='cancelled' WHERE id=$1", o.ID)
	return err
}
func (s *Store) CancelOrder(ctx context.Context, player, key, orderID string) ([]byte, error) {
	return s.Command(ctx, player, key, "cancel_order", orderID, func(tx pgx.Tx) (any, error) {
		o, err := scanOrder(tx.QueryRow(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE world_id=$1 AND id=$2 FOR UPDATE", s.World, orderID))
		if err != nil {
			return nil, err
		}
		if err = s.owned(ctx, tx, player, o.Actor); err != nil {
			return nil, err
		}
		err = s.cancelOrder(ctx, tx, &o)
		return o, err
	})
}
func (s *Store) replaceNPCOffer(ctx context.Context, tx pgx.Tx, actor, region, code string, price, quantity, tick int64, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE actor_id=$1 AND side='sell' AND status='open' ORDER BY sequence", actor)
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
	q, _, err := s.stock(ctx, tx, actor, region, code, "available")
	if err != nil {
		return err
	}
	quantity = min(q*80/100, quantity)
	if quantity == 0 {
		return nil
	}
	_, err = s.placeOrder(ctx, tx, OrderRequest{Actor: actor, Region: region, Commodity: code, Side: "sell", Price: price, Quantity: quantity}, fmt.Sprintf("npc-offer:%s:%d", actor, tick), now)
	return err
}
