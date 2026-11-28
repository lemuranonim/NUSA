package application

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"nusa/api/internal/world/postgres"
)

type Metrics struct {
	Committed  atomic.Int64
	Failed     atomic.Int64
	DurationMS atomic.Int64
}
type Service struct {
	Repo    *postgres.Repository
	Code    string
	Logger  *slog.Logger
	Metrics Metrics
}

func (s *Service) RunDue(ctx context.Context, now time.Time) (int, error) {
	state, err := s.Repo.Current(ctx, s.Code)
	if err != nil {
		s.Metrics.Failed.Add(1)
		return 0, err
	}
	if state.World.DueTicks(now) <= state.World.LastTick {
		return 0, nil
	}
	start := time.Now()
	defer func() { s.Metrics.DurationMS.Store(time.Since(start).Milliseconds()) }()
	rules, err := s.Repo.Rules(ctx, state.World.RulesetVersion)
	if err != nil {
		s.Metrics.Failed.Add(1)
		return 0, err
	}
	n := 0
	for n < rules.MaxCatchup {
		committed, tick, err := s.Repo.CommitNext(ctx, s.Code, now)
		if err != nil {
			s.Metrics.Failed.Add(1)
			return n, err
		}
		if !committed {
			break
		}
		n++
		s.Metrics.Committed.Add(1)
		if s.Logger != nil {
			s.Logger.Info("world_tick_committed", "world_code", s.Code, "tick_no", tick.Number, "state_hash", tick.Hash, "ruleset", tick.Ruleset)
		}
	}
	return n, nil
}
func (s *Service) Work(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	run := func() {
		tickCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if _, err := s.RunDue(tickCtx, time.Now().UTC()); err != nil && ctx.Err() == nil && s.Logger != nil {
			s.Logger.Error("world_tick_failed", "error_type", errType(err))
		}
	}
	run()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
func errType(err error) string {
	if postgres.Retryable(err) {
		return "concurrency_retry_exhausted"
	}
	return "database_or_invariant_error"
}
