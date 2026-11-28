package economy

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

type ShipmentRequest struct {
	Actor        string `json:"actor_id"`
	Route        string `json:"route_id"`
	Commodity    string `json:"commodity"`
	Quantity     int64  `json:"quantity"`
	RouteVersion int64  `json:"route_version"`
}

func (s *Store) route(ctx context.Context, tx pgx.Tx, routeID string) (Route, error) {
	var r Route
	err := tx.QueryRow(ctx, "SELECT id::text,source_id::text,destination_id::text,distance,base_cost_minor,rate_minor,duration_seconds,infrastructure,version FROM economy.routes WHERE world_id=$1 AND id=$2", s.World, routeID).Scan(&r.ID, &r.Source, &r.Destination, &r.Distance, &r.Base, &r.Rate, &r.Seconds, &r.Infrastructure, &r.Version)
	return r, err
}
func (s *Store) CreateShipment(ctx context.Context, player, key string, req ShipmentRequest, now time.Time) ([]byte, error) {
	return s.Command(ctx, player, key, "shipment", req, func(tx pgx.Tx) (any, error) {
		if err := s.owned(ctx, tx, player, req.Actor); err != nil {
			return nil, err
		}
		return s.ship(ctx, tx, req, player+":"+key, now)
	})
}
func (s *Store) ship(ctx context.Context, tx pgx.Tx, req ShipmentRequest, ref string, now time.Time) (Shipment, error) {
	var shipment Shipment
	if _, ok := s.Rules.Recipe(req.Commodity); !ok {
		return shipment, ErrInvalid
	}
	if req.Quantity < 1 || req.Quantity > s.Rules.MaxOrderQuantity {
		return shipment, ErrInvalid
	}
	r, err := s.route(ctx, tx, req.Route)
	if err != nil {
		return shipment, err
	}
	if req.RouteVersion != r.Version {
		return shipment, ErrConflict
	}
	road := RoadFactor(r.Infrastructure)
	cost := ShippingCost(r.Base, r.Distance, req.Quantity, r.Rate, road)
	shipment = Shipment{ID: id(s.World + ":shipment:" + ref), Actor: req.Actor, Route: r.ID, Commodity: req.Commodity, Quantity: req.Quantity, Cost: cost, RouteVersion: r.Version, RoadBP: road, Status: "in_transit", Arrival: now.UTC().Add(time.Duration(r.Seconds) * time.Second)}
	value, err := s.move(ctx, tx, req.Actor, req.Actor, r.Source, r.Source, req.Commodity, "available", "transit", req.Quantity, "SHIPMENT_DEPARTURE", shipment.ID)
	if err != nil {
		return shipment, err
	}
	if err = s.transfer(ctx, tx, "freight:"+shipment.ID, "LOGISTICS_FEE", account(req.Actor), account(logistics(s.World)), cost); err != nil {
		return shipment, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO economy.shipments(id,world_id,actor_id,route_id,commodity,quantity,inventory_value_minor,cost_minor,route_version,road_factor_bp,status,departed_at,arrives_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'in_transit',$11,$12)", shipment.ID, s.World, req.Actor, r.ID, req.Commodity, req.Quantity, value, cost, r.Version, road, now.UTC(), shipment.Arrival)
	if err != nil {
		return shipment, err
	}
	return shipment, s.event(ctx, tx, "SHIPMENT_DEPARTED", shipment.ID, map[string]any{"quantity": req.Quantity, "cost_minor": cost})
}
func (s *Store) deliverDue(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT s.id::text,s.actor_id::text,r.source_id::text,r.destination_id::text,s.commodity,s.quantity,s.inventory_value_minor,s.cost_minor FROM economy.shipments s JOIN economy.routes r ON r.id=s.route_id WHERE s.world_id=$1 AND s.status='in_transit' AND s.arrives_at<=$2 ORDER BY s.arrives_at,s.id LIMIT 100 FOR UPDATE OF s", s.World, now.UTC())
	if err != nil {
		return err
	}
	type delivery struct {
		id, a, source, dest, code string
		q, value, cost            int64
	}
	shipments := []delivery{}
	for rows.Next() {
		var d delivery
		if err = rows.Scan(&d.id, &d.a, &d.source, &d.dest, &d.code, &d.q, &d.value, &d.cost); err != nil {
			rows.Close()
			return err
		}
		shipments = append(shipments, d)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, d := range shipments {
		if err = s.movement(ctx, tx, d.a, d.source, d.code, "transit", -d.q, -d.value, "SHIPMENT_ARRIVAL", d.id); err != nil {
			return err
		}
		if err = s.movement(ctx, tx, d.a, d.dest, d.code, "available", d.q, d.value+d.cost, "SHIPMENT_ARRIVAL", d.id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE economy.shipments SET status='delivered',delivered_at=$2 WHERE id=$1", d.id, now.UTC()); err != nil {
			return err
		}
		if err = s.event(ctx, tx, "SHIPMENT_DELIVERED", d.id, map[string]any{"quantity": d.q}); err != nil {
			return err
		}
	}
	return nil
}
