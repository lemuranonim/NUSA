package economy

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Identity provisions the same actor/wallet used by all existing domains. This
// is internal-only; callers must supply a verified Supabase subject.
func (s *Store) ProvisionCharacter(ctx context.Context, tx pgx.Tx, actor, name, region string) error {
	if err := s.leaf(ctx, tx, region); err != nil {
		return err
	}
	if err := s.createActor(ctx, tx, Actor{ID: actor, Kind: "player", Name: name, Region: region}); err != nil {
		return err
	}
	return s.transfer(ctx, tx, "starter:"+actor, "STARTER_RESERVE_TRANSFER", account(reserve(s.World)), account(actor), s.Rules.Starter)
}
func (s *Store) IdentityCommand(ctx context.Context, subject, key, op string, request any, fn func(pgx.Tx) (any, error)) ([]byte, error) {
	return s.Command(ctx, reserve(s.World), key, op+":"+subject, request, fn)
}
