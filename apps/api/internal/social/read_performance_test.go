package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type readClientOperations struct{ count atomic.Int64 }

func (c *readClientOperations) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.count.Add(1)
	time.Sleep(5 * time.Millisecond)
	return ctx
}
func (*readClientOperations) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
func (c *readClientOperations) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	c.count.Add(1)
	time.Sleep(5 * time.Millisecond)
	return ctx
}
func (*readClientOperations) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}
func (*readClientOperations) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData)     {}

func TestPostgresSocialViewQueryBudget(t *testing.T) {
	f := setup(t)
	a := f.player(t, "Read budget")
	for i := 0; i < 80; i++ {
		_, err := f.r.Pool.Exec(bg, "INSERT INTO social.communication_spaces(id,world_id,kind,region_id,created_at) VALUES($1,$2,'region',$3,$4)", id(fmt.Sprintf("extra-room-%d", i)), f.s.World, f.region, f.at)
		must(t, err)
	}
	tracer := &readClientOperations{}
	config := f.r.Pool.Config()
	config.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(bg, config)
	must(t, err)
	defer pool.Close()
	store := *f.s.Economy
	store.Pool = pool
	service := *f.s
	service.Economy = &store
	start := time.Now()
	view, err := service.View(bg, a, f.at)
	must(t, err)
	metric, _ := json.Marshal(map[string]any{"client_operations": tracer.count.Load(), "elapsed_ms": time.Since(start).Milliseconds(), "per_operation_delay_ms": 5, "spaces": len(view["spaces"].([]map[string]string))})
	t.Logf("SOCIAL_VIEW_METRIC %s", metric)
	if tracer.count.Load() > 8 {
		t.Fatalf("social reads scale with room count: %d client operations", tracer.count.Load())
	}
	f.integrity(t)
}

func TestPostgresSocialViewSpaceAuthorizationParity(t *testing.T) {
	f := setup(t)
	a, b, c, outsider := f.player(t, "A"), f.player(t, "B"), f.player(t, "C"), f.player(t, "Outsider")
	org := f.org(t, a, b, c)
	raw, err := f.s.FriendRequest(bg, a, "parity-friend", b, f.at)
	must(t, err)
	_, err = f.s.AcceptFriend(bg, b, "parity-accept", value(t, raw, "id"), f.at)
	must(t, err)
	_, err = f.s.OpenDM(bg, a, "parity-dm", b, f.at)
	must(t, err)
	check := func(actor string) {
		t.Helper()
		view, err := f.s.View(bg, actor, f.at)
		must(t, err)
		actual := map[string]bool{}
		for _, room := range view["spaces"].([]map[string]string) {
			actual[room["id"]] = true
		}
		tx, err := f.r.Pool.BeginTx(bg, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		must(t, err)
		defer tx.Rollback(bg)
		rows, err := tx.Query(bg, "SELECT id::text FROM social.communication_spaces WHERE world_id=$1", f.s.World)
		must(t, err)
		ids := []string{}
		for rows.Next() {
			var sid string
			must(t, rows.Scan(&sid))
			ids = append(ids, sid)
		}
		must(t, rows.Err())
		rows.Close()
		for _, sid := range ids {
			_, err = f.s.CanRead(bg, tx, actor, sid)
			if err != nil && !errors.Is(err, ErrForbidden) {
				t.Fatal(err)
			}
			if actual[sid] != (err == nil) {
				t.Fatalf("room authorization differs for actor %s room %s", actor, sid)
			}
		}
	}
	for _, actor := range []string{a, b, c, outsider} {
		check(actor)
	}
	_, err = f.s.Block(bg, b, "parity-block", a, true, f.at)
	must(t, err)
	check(a)
	check(b)
	_, err = f.r.Pool.Exec(bg, "UPDATE social.organization_memberships SET status='pending' WHERE organization_id=$1 AND member_actor_id=$2", org, c)
	must(t, err)
	check(c)
	_, err = f.s.Move(bg, a, "parity-move", f.other, "", f.at.Add(25*time.Hour))
	must(t, err)
	check(a)
	_, err = f.r.Pool.Exec(bg, "UPDATE governance.citizens SET suspended=true WHERE actor_id=$1", outsider)
	must(t, err)
	if _, err = f.s.View(bg, outsider, f.at); !errors.Is(err, ErrForbidden) {
		t.Fatal("suspended actor accessed community view", err)
	}
	f.integrity(t)
}

func TestPostgresFriendReceiptPreservesIncomingDirectionAndReplay(t *testing.T) {
	f := setup(t)
	a, b := f.player(t, "Sender"), f.player(t, "Recipient")
	first, err := f.s.FriendRequest(bg, a, "direction-original", b, f.at)
	must(t, err)
	incoming, err := f.s.FriendRequest(bg, b, "direction-opposite", a, f.at)
	must(t, err)
	for _, raw := range [][]byte{first, incoming} {
		if value(t, raw, "source_id") != a || value(t, raw, "target_id") != b {
			t.Fatal("server receipt reversed incoming request", string(raw))
		}
	}
	_, err = f.s.AcceptFriend(bg, b, "direction-accept", value(t, first, "id"), f.at)
	must(t, err)
	replayed, err := f.s.FriendRequest(bg, a, "direction-original", b, f.at)
	must(t, err)
	if !bytes.Equal(first, replayed) {
		t.Fatal("idempotency receipt changed")
	}
	f.integrity(t)
}
