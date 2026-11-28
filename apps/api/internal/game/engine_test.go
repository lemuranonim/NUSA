package game

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setup(t *testing.T) (*Engine, *time.Time) {
	t.Helper()
	now := time.Unix(1800000000, 0)
	store, err := NewFileStore("", NewWorld(now, 60))
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: store, TickSeconds: 60, Now: func() time.Time { return now }}
	for _, id := range []string{"seller", "buyer-a", "buyer-b"} {
		if err = e.Join(context.Background(), id, id, "sumberjati"); err != nil {
			t.Fatal(err)
		}
	}
	return e, &now
}
func state(t *testing.T, e *Engine) *World {
	t.Helper()
	w, err := e.Store.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return w
}
func mustAct(t *testing.T, e *Engine, id, key string, a Action) {
	t.Helper()
	if err := e.Act(context.Background(), id, key, a); err != nil {
		t.Fatal(err)
	}
}
func TestReplayDoesNotRepeatPaymentAndConflictingReplayFails(t *testing.T) {
	e, _ := setup(t)
	a := Action{Kind: "work"}
	mustAct(t, e, "seller", "same-key-123", a)
	before := state(t, e)
	mustAct(t, e, "seller", "same-key-123", a)
	after := state(t, e)
	if after.Wallets[Wallet("seller")] != before.Wallets[Wallet("seller")] || after.Players["seller"].Energy != before.Players["seller"].Energy || len(after.Ledger) != len(before.Ledger) {
		t.Fatal("replay changed economic state")
	}
	err := e.Act(context.Background(), "seller", "same-key-123", Action{Kind: "harvest"})
	var f *Fault
	if !errors.As(err, &f) || f.Code != "idempotency_conflict" {
		t.Fatalf("expected conflicting replay, got %v", err)
	}
}
func TestFailedActionRollsBackAllChanges(t *testing.T) {
	e, _ := setup(t)
	if err := e.Store.Update(context.Background(), func(w *World) error { return w.Move(Wallet("seller"), "sink", 1250, "test", e.Now().Unix()) }); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(state(t, e))
	if err := e.Act(context.Background(), "seller", "poor-student", Action{Kind: "learn"}); err == nil {
		t.Fatal("expected failure")
	}
	after, _ := json.Marshal(state(t, e))
	if string(before) != string(after) {
		t.Fatal("failed action mutated state or consumed energy")
	}
}
func TestConcurrentBuyersCannotDoubleSpendEscrow(t *testing.T) {
	e, _ := setup(t)
	mustAct(t, e, "seller", "list-last-unit", Action{Kind: "list", Item: "rice", Quantity: 1, Price: 100})
	var order string
	for id, o := range state(t, e).Orders {
		if o.SellerID == "seller" {
			order = id
		}
	}
	var wg sync.WaitGroup
	var successes atomic.Int32
	for _, id := range []string{"buyer-a", "buyer-b"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if e.Act(context.Background(), id, "buy-once-"+id, Action{Kind: "buy", Target: order, Quantity: 1}) == nil {
				successes.Add(1)
			}
		}(id)
	}
	wg.Wait()
	w := state(t, e)
	if successes.Load() != 1 || w.Orders[order].Quantity != 0 {
		t.Fatalf("oversold order: %d successful purchases", successes.Load())
	}
	if w.Players["buyer-a"].Inventory["rice"]+w.Players["buyer-b"].Inventory["rice"] != 17 {
		t.Fatal("item conservation failed")
	}
	if w.Wallets[Wallet("seller")] != 1350 || w.Wallets[Treasury("sumberjati")] != 25002 {
		t.Fatal("seller payment or tax incorrect")
	}
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
}
func TestCancelReturnsOnlyUnfilledStockAndChecksOwner(t *testing.T) {
	e, _ := setup(t)
	mustAct(t, e, "seller", "list-two-rice", Action{Kind: "list", Item: "rice", Quantity: 2, Price: 25})
	var order string
	for id, o := range state(t, e).Orders {
		if o.SellerID == "seller" {
			order = id
		}
	}
	if err := e.Act(context.Background(), "buyer-a", "steal-cancel", Action{Kind: "cancel", Target: order}); err == nil {
		t.Fatal("non-owner cancelled")
	}
	mustAct(t, e, "buyer-a", "buy-one-rice", Action{Kind: "buy", Target: order, Quantity: 1})
	mustAct(t, e, "seller", "cancel-remaining", Action{Kind: "cancel", Target: order})
	w := state(t, e)
	if w.Players["seller"].Inventory["rice"] != 7 || w.Players["buyer-a"].Inventory["rice"] != 9 {
		t.Fatal("escrow cancellation lost or duplicated items")
	}
}
func TestTickReplayAndRestartAreIdempotent(t *testing.T) {
	e, now := setup(t)
	*now = now.Add(5 * time.Minute)
	if err := e.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(state(t, e))
	if err := e.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(state(t, e))
	if string(before) != string(after) {
		t.Fatal("same tick processed twice")
	}
	path := filepath.Join(t.TempDir(), "world.json")
	fs, err := NewFileStore(path, state(t, e))
	if err != nil {
		t.Fatal(err)
	}
	e.Store = fs
	mustAct(t, e, "seller", "persisted-wage", Action{Kind: "work"})
	expected := state(t, e)
	reopened, err := NewFileStore(path, NewWorld(*now, 60))
	if err != nil {
		t.Fatal(err)
	}
	e.Store = reopened
	mustAct(t, e, "seller", "persisted-wage", Action{Kind: "work"})
	actual := state(t, e)
	if expected.Wallets[Wallet("seller")] != actual.Wallets[Wallet("seller")] || len(expected.Ledger) != len(actual.Ledger) {
		t.Fatal("restart replay duplicated reward")
	}
}
func TestGovernanceResidencyFundingAndCompletion(t *testing.T) {
	e, now := setup(t)
	a := Action{Kind: "vote_project", Target: "project-sumberjati"}
	if err := e.Act(context.Background(), "seller", "too-new-vote", a); err == nil {
		t.Fatal("new resident voted")
	}
	*now = now.Add(time.Minute)
	if err := e.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	mustAct(t, e, "seller", "eligible-vote", a)
	*now = now.Add(time.Minute)
	if err := e.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	w := state(t, e)
	if w.Projects[a.Target].Status != "building" || w.Wallets[Treasury("sumberjati")] != 22600 {
		t.Fatal("project funding incorrect")
	}
	*now = now.Add(3 * time.Minute)
	if err := e.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	w = state(t, e)
	if w.Projects[a.Target].Status != "completed" || w.Region("sumberjati").Infrastructure != 72 {
		t.Fatal("project did not affect region")
	}
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
}
func TestPrivateViewDoesNotExposeOtherPlayerState(t *testing.T) {
	e, _ := setup(t)
	w := state(t, e)
	view := View(w, "seller", 60, e.Now(), "development")
	b, _ := json.Marshal(view)
	var parsed map[string]any
	_ = json.Unmarshal(b, &parsed)
	if _, ok := parsed["players"]; ok {
		t.Fatal("leaked all players")
	}
	if _, ok := parsed["wallets"]; ok {
		t.Fatal("leaked wallet database")
	}
	if _, ok := parsed["receipts"]; ok {
		t.Fatal("leaked idempotency receipts")
	}
	for _, entry := range view["ledger"].([]Entry) {
		if entry.From != Wallet("seller") && entry.To != Wallet("seller") {
			t.Fatal("leaked another wallet ledger")
		}
	}
	public := View(w, "", 60, e.Now(), "development")
	if public["me"] != nil || public["ledger"] != nil {
		t.Fatal("unauthenticated player state exposed")
	}
}
