package game

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// FileStore serializes mutations and writes a new snapshot before exposing it.
// Use one process only. PostgreSQL is required for multiple API/worker instances.
type FileStore struct {
	mu    sync.Mutex
	path  string
	world *World
}

func NewFileStore(path string, seed *World) (*FileStore, error) {
	s := &FileStore{path: path, world: seed}
	if path != "" {
		b, err := os.ReadFile(path)
		if err == nil {
			if err = json.Unmarshal(b, &s.world); err != nil {
				return nil, err
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if err := s.world.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}
func clone(w *World) *World {
	b, err := json.Marshal(w)
	if err != nil {
		panic(err)
	}
	var out World
	if err = json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return &out
}
func (s *FileStore) Read(ctx context.Context) (*World, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.world), ctx.Err()
}
func (s *FileStore) Update(ctx context.Context, fn func(*World) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	next := clone(s.world)
	if err := fn(next); err != nil {
		return err
	}
	if err := next.Validate(); err != nil {
		return err
	}
	if s.path != "" {
		if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
			return err
		}
		b, err := json.Marshal(next)
		if err != nil {
			return err
		}
		f, err := os.CreateTemp(filepath.Dir(s.path), ".world-*")
		if err != nil {
			return err
		}
		temp := f.Name()
		defer os.Remove(temp)
		if err = f.Chmod(0600); err == nil {
			_, err = f.Write(b)
		}
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err = os.Rename(temp, s.path); err != nil {
			return err
		}
	}
	s.world = next
	return nil
}

// PostgresStore uses a locked aggregate per world. It is intentionally a small
// vertical-slice implementation, not a high-throughput normalized game database.
type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(ctx context.Context, url string, seed *World) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	var exists bool
	if err = pool.QueryRow(ctx, "SELECT to_regclass('public.nusa_world_state') IS NOT NULL").Scan(&exists); err != nil || !exists {
		pool.Close()
		return nil, fmt.Errorf("apply db/migrations/001_world.sql before startup")
	}
	b, err := json.Marshal(seed)
	if err != nil {
		pool.Close()
		return nil, err
	}
	if _, err = pool.Exec(ctx, "INSERT INTO public.nusa_world_state(id,data) VALUES ('main',$1) ON CONFLICT(id) DO NOTHING", b); err != nil {
		pool.Close()
		return nil, err
	}
	return &PostgresStore{pool}, nil
}
func (s *PostgresStore) Close() { s.pool.Close() }
func (s *PostgresStore) Read(ctx context.Context) (*World, error) {
	var b []byte
	if err := s.pool.QueryRow(ctx, "SELECT data FROM public.nusa_world_state WHERE id='main'").Scan(&b); err != nil {
		return nil, err
	}
	var w World
	err := json.Unmarshal(b, &w)
	return &w, err
}
func (s *PostgresStore) Update(ctx context.Context, fn func(*World) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var b []byte
	if err = tx.QueryRow(ctx, "SELECT data FROM public.nusa_world_state WHERE id='main' FOR UPDATE").Scan(&b); err != nil {
		return err
	}
	var w World
	if err = json.Unmarshal(b, &w); err != nil {
		return err
	}
	if err = fn(&w); err != nil {
		return err
	}
	if err = w.Validate(); err != nil {
		return err
	}
	b, err = json.Marshal(w)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE public.nusa_world_state SET data=$1, version=version+1, updated_at=now() WHERE id='main'", b); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
