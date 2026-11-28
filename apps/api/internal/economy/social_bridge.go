package economy

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// Checked in-process boundary. Social commands supply object authorization;
// none of these primitives is exposed as an arbitrary financial HTTP endpoint.
func (s *Store) CreateSocialActor(ctx context.Context, tx pgx.Tx, actor, kind, name, region string) error {
	if kind != "organization" && kind != "community_fund" {
		return ErrForbidden
	}
	return s.createActor(ctx, tx, Actor{ID: actor, Kind: kind, Name: name, Region: region})
}
func (s *Store) SocialTransfer(ctx context.Context, tx pgx.Tx, ref, reason, from, to string, amount int64) (string, error) {
	for _, a := range []string{from, to} {
		var kind string
		if err := tx.QueryRow(ctx, "SELECT kind FROM economy.actors WHERE world_id=$1 AND id=$2", s.World, a).Scan(&kind); err != nil {
			return "", err
		}
		if kind == "control" || kind == "reserve" || kind == "treasury" || kind == "official" {
			return "", ErrForbidden
		}
	}
	err := s.transfer(ctx, tx, "social:"+ref, reason, account(from), account(to), amount)
	return id(s.World + ":journal:social:" + ref), err
}
func (s *Store) SocialCash(ctx context.Context, tx pgx.Tx, actor string) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, "SELECT balance_minor FROM economy.money_accounts WHERE world_id=$1 AND actor_id=$2 AND purpose='cash'", s.World, actor).Scan(&n)
	return n, err
}
func (s *Store) SocialReserveCash(ctx context.Context, tx pgx.Tx, actor, ref string, amount int64) error {
	esc, err := s.ensureEscrow(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	return s.transfer(ctx, tx, "social-reserve:"+ref, "ORGANIZATION_MANDATE_RESERVE", account(actor), esc, amount)
}
func (s *Store) SocialReleaseCash(ctx context.Context, tx pgx.Tx, actor, ref string) error {
	var n int64
	if err := tx.QueryRow(ctx, "SELECT COALESCE((SELECT balance_minor FROM economy.money_accounts WHERE id=$1),0)", escrow(actor, ref)).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	return s.transfer(ctx, tx, "social-release:"+ref, "ORGANIZATION_MANDATE_RELEASE", escrow(actor, ref), account(actor), n)
}
func (s *Store) SocialMoveGoods(ctx context.Context, tx pgx.Tx, ref, from, to, region, code string, q int64) (int64, error) {
	if q <= 0 {
		return 0, ErrInvalid
	}
	if err := s.leaf(ctx, tx, region); err != nil {
		return 0, err
	}
	for _, a := range []string{from, to} {
		var valid bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM economy.actors WHERE world_id=$1 AND id=$2 AND kind IN ('player','business','organization','community_fund'))", s.World, a).Scan(&valid); err != nil {
			return 0, err
		}
		if !valid {
			return 0, ErrForbidden
		}
	}
	if _, err := s.move(ctx, tx, from, to, region, region, code, "available", "available", q, "SOCIAL_TRANSFER", ref); err != nil {
		return 0, err
	}
	var movement int64
	err := tx.QueryRow(ctx, "SELECT id FROM economy.inventory_movements WHERE world_id=$1 AND reference=$2 AND actor_id=$3 AND quantity_delta<0 ORDER BY id LIMIT 1", s.World, ref, from).Scan(&movement)
	return movement, err
}
func (s *Store) SocialReserveGoods(ctx context.Context, tx pgx.Tx, ref, actor, region, code string, q int64) error {
	if _, err := s.move(ctx, tx, actor, actor, region, region, code, "available", "reserved", q, "SOCIAL_RESERVE", ref); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO economy.inventory_reservations VALUES($1,$2,$3,$4,$5,'social',$6)", ref, s.World, actor, region, code, q)
	return err
}
func (s *Store) SocialConsume(ctx context.Context, tx pgx.Tx, ref, actor, region, code string, q int64) error {
	_, err := s.take(ctx, tx, actor, region, code, "available", q, "COMMUNITY_MATERIAL", ref)
	return err
}
func (s *Store) SocialOrder(ctx context.Context, tx pgx.Tx, ref string, r OrderRequest, now time.Time) (Order, error) {
	return s.placeOrder(ctx, tx, r, "social:"+ref, now)
}
func (s *Store) SocialShipment(ctx context.Context, tx pgx.Tx, ref string, r ShipmentRequest, now time.Time) (Shipment, error) {
	return s.ship(ctx, tx, r, "social:"+ref, now)
}
func (s *Store) SocialShippingCost(ctx context.Context, tx pgx.Tx, r ShipmentRequest) (int64, error) {
	route, err := s.route(ctx, tx, r.Route)
	if err != nil {
		return 0, err
	}
	if route.Version != r.RouteVersion || r.Quantity < 1 || r.Quantity > s.Rules.MaxOrderQuantity {
		return 0, ErrInvalid
	}
	return ShippingCost(route.Base, route.Distance, r.Quantity, route.Rate, RoadFactor(route.Infrastructure)), nil
}
func (s *Store) SocialCancelOrder(ctx context.Context, tx pgx.Tx, actor, order string) error {
	o, err := scanOrder(tx.QueryRow(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE world_id=$1 AND id=$2", s.World, order))
	if err != nil {
		return err
	}
	if o.Actor != actor {
		return ErrForbidden
	}
	if o.Status != "open" {
		return nil
	}
	return s.cancelOrder(ctx, tx, &o)
}
