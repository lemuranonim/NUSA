package core

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type Query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}
type Actor struct {
	ID     string `json:"id"`
	World  string `json:"world_id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

// Authentication resolution is shared; ownership, institutional authority and
// conflict checks remain with the domain that owns each command.
func Resolve(ctx context.Context, q Query, world, subject string) (Actor, error) {
	var a Actor
	err := q.QueryRow(ctx, "SELECT a.id::text,a.world_id::text,a.kind::text,a.status FROM core.actors a JOIN game.characters c ON c.actor_id=a.id WHERE c.world_id=$1 AND c.auth_user_id=$2 AND c.status='active' AND a.status='active'", world, subject).Scan(&a.ID, &a.World, &a.Kind, &a.Status)
	return a, err
}
func Active(ctx context.Context, q Query, world, actor string) (bool, error) {
	var active bool
	err := q.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM core.actors WHERE world_id=$1 AND id=$2 AND status='active')", world, actor).Scan(&active)
	return active, err
}
