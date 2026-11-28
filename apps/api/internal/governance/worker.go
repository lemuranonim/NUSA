package governance

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// Every phase transition shares the world lock with the ledger, market and ticks.
func (s *Service) Run(ctx context.Context, now time.Time) error {
	err := s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		for _, step := range []func(context.Context, pgx.Tx, time.Time) error{s.processElections, s.continuity, s.processProposals, s.processProjects, s.processPolicies} {
			if err := step(ctx, tx, now.UTC()); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.LastRun.Store(now.UnixMilli())
	}
	return err
}
func (s *Service) Work(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := s.Run(ctx, now); err != nil && ctx.Err() == nil {
				report(err)
			}
		}
	}
}
