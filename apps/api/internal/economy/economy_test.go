package economy

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"nusa/api/internal/world/config"
	"nusa/api/internal/world/postgres"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFixedPointAndProduction(t *testing.T) {
	if Fee(960, 100) != 10 || Fee(49, 100) != 0 || Fee(50, 100) != 1 {
		t.Fatal("half-up fee")
	}
	if ShippingCost(5, 10, 3, 1, 9000) != 32 || RoadFactor(100) != 5000 {
		t.Fatal("shipping ceil")
	}
	r, _ := DefaultRules().Recipe("GRAIN")
	in := ProductionInput{Recipe: r, Capacity: 100, Labor: 20, Cash: 1000, Water: 10, Forest: 100, Soil: 90, Weather: 80, Infrastructure: 45, ModifierBP: 10000}
	plan := PlanProduction(in)
	if plan.Batches != 5 || plan.Water != 10 || plan.Output == 0 {
		t.Fatalf("plan %+v", plan)
	}
	in.Cash = 0
	if PlanProduction(in).Output != 0 {
		t.Fatal("unfunded production")
	}
	in.Cash = 1000
	in.ModifierBP = 7000
	if PlanProduction(in).Output >= plan.Output {
		t.Fatal("shock ignored")
	}
}

type fixture struct {
	repo   *postgres.Repository
	s      *Store
	seed   config.Seed
	epoch  time.Time
	url    string
	region string
}

func setup(t *testing.T) fixture {
	return setupRules(t, DefaultRules())
}
func setupRules(t *testing.T, economyRules Rules) fixture {
	t.Helper()
	connection := os.Getenv("WORLD_TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("npm run test:world:integration")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, connection)
	if err != nil {
		if pg, ok := err.(*pgconn.PgError); ok {
			t.Fatalf("%s; context: %s", err, pg.Where)
		}
		t.Fatal(err)
	}
	name := fmt.Sprintf("nusa_test_economy_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(connection)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	repo, err := postgres.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		repo.Close()
		if !strings.HasPrefix(name, "nusa_test_economy_") {
			panic("unsafe test cleanup")
		}
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	must(t, repo.Migrate(ctx))
	seed, rules, err := config.Load()
	must(t, err)
	epoch := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	must(t, repo.Initialize(ctx, seed, rules, epoch))
	snapshot, err := repo.Current(ctx, seed.Code)
	must(t, err)
	s := &Store{Pool: repo.Pool, World: snapshot.World.ID, Rules: economyRules}
	must(t, s.Initialize(ctx, snapshot))
	repo.TickHook = s.Tick
	region := ""
	for _, r := range snapshot.Regions {
		if r.Code == "SUMBERJATI" {
			region = r.ID
		}
	}
	return fixture{repo, s, seed, epoch, u.String(), region}
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func scalar(t *testing.T, f fixture, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.s.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}
func assertIntegrity(t *testing.T, f fixture) {
	t.Helper()
	checks := []string{
		`SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries GROUP BY journal_id HAVING sum(amount_minor)<>0 OR count(*)<2) t`,
		`SELECT count(*) FROM economy.money_accounts m WHERE balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries WHERE account_id=m.id)`,
		`SELECT count(*) FROM economy.money_accounts WHERE NOT monetary_control AND balance_minor<0`,
		`SELECT count(*) FROM economy.inventory_balances b WHERE quantity<0 OR value_minor<0 OR quantity<>(SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket) OR value_minor<>(SELECT COALESCE(sum(value_delta_minor),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket)`,
		`SELECT count(*) FROM (SELECT commodity,sum(quantity_delta) q FROM economy.inventory_movements WHERE reason NOT IN ('BOOTSTRAP','PRODUCTION_OUTPUT','PRODUCTION_INPUT','CONSUMPTION','SPOILAGE','PROJECT_MATERIAL') GROUP BY commodity HAVING sum(quantity_delta)<>0) t`,
		`SELECT count(*) FROM economy.inventory_balances b WHERE bucket='reserved' AND quantity<>(SELECT COALESCE(sum(remaining),0) FROM economy.inventory_reservations r WHERE r.actor_id=b.actor_id AND r.region_id=b.region_id AND r.commodity=b.commodity)`,
	}
	for _, sql := range checks {
		if n := scalar(t, f, sql); n != 0 {
			t.Fatalf("integrity violations %d: %s", n, sql)
		}
	}
	if supply := scalar(t, f, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE world_id=$1 AND NOT monetary_control", f.s.World); supply != 10000000 {
		t.Fatalf("supply %d", supply)
	}
}
func TestPostgresHundredConcurrentTransfersAndUnfundedActions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a, b := player(t, f, "limited", 10), player(t, f, "recipient", 1000)
	var wg sync.WaitGroup
	var success atomic.Int64
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := f.s.Transfer(ctx, a, fmt.Sprint(i), TransferRequest{a, b, 1})
			if err == nil {
				success.Add(1)
			} else if err != ErrFunds {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if success.Load() != 10 {
		t.Fatalf("transfers %d", success.Load())
	}
	if scalar(t, f, "SELECT balance_minor FROM economy.money_accounts WHERE id=$1", account(a)) != 0 {
		t.Fatal("overdraft")
	}
	before := scalar(t, f, "SELECT count(*) FROM economy.money_accounts")
	_, err := f.s.PlaceOrder(ctx, a, "no-funds", OrderRequest{a, f.region, "FOOD", "buy", 24, 1, false}, f.epoch)
	if err != ErrFunds {
		t.Fatal(err)
	}
	if scalar(t, f, "SELECT count(*) FROM economy.money_accounts") != before {
		t.Fatal("rejected order leaked escrow")
	}
	assertIntegrity(t, f)
}
func TestPostgresPricePriorityFIFOAndPartialCancel(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	buyer := player(t, f, "buyer-fifo", 5000)
	sellers := []string{player(t, f, "s1", 1000), player(t, f, "s2", 1000), player(t, f, "s3", 1000)}
	must(t, f.s.transaction(ctx, func(tx pgx.Tx) error {
		seed, err := scanOrder(tx.QueryRow(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE region_id=$1 AND commodity='TOOLS' AND status='open'", f.region))
		if err != nil {
			return err
		}
		if err = f.s.cancelOrder(ctx, tx, &seed); err != nil {
			return err
		}
		for _, a := range sellers {
			if _, err = f.s.move(ctx, tx, npc(f.s.World, f.region, "TOOLS"), a, f.region, f.region, "TOOLS", "available", "available", 5, "TEST_TRANSFER", "fifo"); err != nil {
				return err
			}
		}
		return nil
	}))
	for i, a := range sellers {
		price := int64(9)
		if i == 0 {
			price = 10
		}
		_, err := f.s.PlaceOrder(ctx, a, "offer", OrderRequest{a, f.region, "TOOLS", "sell", price, 5, false}, f.epoch)
		must(t, err)
	}
	_, err := f.s.PlaceOrder(ctx, buyer, "first", OrderRequest{buyer, f.region, "TOOLS", "buy", 11, 7, false}, f.epoch)
	must(t, err)
	if scalar(t, f, "SELECT remaining FROM economy.market_orders WHERE actor_id=$1", sellers[0]) != 5 || scalar(t, f, "SELECT remaining FROM economy.market_orders WHERE actor_id=$1", sellers[1]) != 0 || scalar(t, f, "SELECT remaining FROM economy.market_orders WHERE actor_id=$1", sellers[2]) != 3 {
		t.Fatal("price/time priority")
	}
	raw, err := f.s.PlaceOrder(ctx, buyer, "partial", OrderRequest{buyer, f.region, "TOOLS", "buy", 10, 15, false}, f.epoch)
	must(t, err)
	var order Order
	must(t, json.Unmarshal(raw, &order))
	if order.Remaining != 7 {
		t.Fatal("partial quantity", order.Remaining)
	}
	_, err = f.s.CancelOrder(ctx, buyer, "cancel-partial", order.ID)
	must(t, err)
	_, err = f.s.CancelOrder(ctx, buyer, "cancel-again", order.ID)
	must(t, err)
	if scalar(t, f, "SELECT count(*) FROM economy.journals WHERE journal_key=$1", "cancel:"+order.ID) != 1 {
		t.Fatal("duplicate refund")
	}
	assertIntegrity(t, f)
}
func TestPostgresMarketSettlementCrashRollsBack(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "crash-buyer", 1000)
	_, err := f.s.Pool.Exec(ctx, `CREATE FUNCTION economy.test_trade_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.event_type='MARKET_TRADE' THEN RAISE EXCEPTION 'injected settlement crash'; END IF; RETURN NEW; END $$; CREATE TRIGGER test_trade_fail BEFORE INSERT ON economy.outbox_events FOR EACH ROW EXECUTE FUNCTION economy.test_trade_fail()`)
	must(t, err)
	req := OrderRequest{a, f.region, "FOOD", "buy", 24, 1, false}
	if _, err = f.s.PlaceOrder(ctx, a, "crash-trade", req, f.epoch); err == nil {
		t.Fatal("missing fault")
	}
	if scalar(t, f, "SELECT count(*) FROM economy.market_trades") != 0 {
		t.Fatal("partial trade commit")
	}
	if scalar(t, f, "SELECT balance_minor FROM economy.money_accounts WHERE id=$1", account(a)) != 1000 {
		t.Fatal("partial debit")
	}
	_, err = f.s.Pool.Exec(ctx, "DROP TRIGGER test_trade_fail ON economy.outbox_events; DROP FUNCTION economy.test_trade_fail()")
	must(t, err)
	_, err = f.s.PlaceOrder(ctx, a, "crash-trade", req, f.epoch)
	must(t, err)
	_, err = f.s.PlaceOrder(ctx, a, "crash-trade", req, f.epoch)
	must(t, err)
	if scalar(t, f, "SELECT count(*) FROM economy.market_trades") != 1 {
		t.Fatal("trade duplicated")
	}
	assertIntegrity(t, f)
}
func TestPostgresFundedPublicProjectAndRoadImpact(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "resident", 2000)
	var route string
	must(t, f.s.Pool.QueryRow(ctx, "SELECT id::text FROM economy.routes WHERE source_id=$1 ORDER BY id LIMIT 1", f.region).Scan(&route))
	raw, err := f.s.ProposeRoad(ctx, a, "road", route, f.epoch)
	must(t, err)
	var project struct {
		ID     string    `json:"id"`
		Finish time.Time `json:"finish_at"`
	}
	must(t, json.Unmarshal(raw, &project))
	if scalar(t, f, "SELECT infrastructure FROM economy.routes WHERE id=$1", route) != 60 {
		t.Fatal("instant road")
	}
	if scalar(t, f, "SELECT committed_minor FROM economy.government_budgets WHERE region_id=$1", f.region) != 20000 {
		t.Fatal("commitment")
	}
	must(t, f.s.CompleteDue(ctx, project.Finish))
	must(t, f.s.CompleteDue(ctx, project.Finish))
	if scalar(t, f, "SELECT infrastructure FROM economy.routes WHERE id=$1", route) != 70 {
		t.Fatal("road effect")
	}
	if scalar(t, f, "SELECT committed_minor FROM economy.government_budgets WHERE region_id=$1", f.region) != 0 || scalar(t, f, "SELECT spent_minor FROM economy.government_budgets WHERE region_id=$1", f.region) <= 400 {
		t.Fatal("budget settlement")
	}
	if scalar(t, f, "SELECT balance_minor FROM economy.money_accounts WHERE id=$1", escrow(treasury(f.s.World, f.region), project.ID)) != 0 {
		t.Fatal("project refund")
	}
	if scalar(t, f, "SELECT count(*) FROM economy.outbox_events WHERE event_type='PUBLIC_PROJECT_COMPLETED'") != 1 {
		t.Fatal("duplicate road completion")
	}
	assertIntegrity(t, f)
}
func TestPostgresUnfundedNPCAndProductionShortfall(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "no-inputs", 5000)
	raw, err := f.s.CreateBusiness(ctx, a, "biz", BusinessRequest{"Unfunded kitchen", f.region, "FOOD"})
	must(t, err)
	var business Actor
	must(t, json.Unmarshal(raw, &business))
	if _, err = f.s.StartProduction(ctx, a, "missing", ProductionRequest{business.ID, 1}, f.epoch); err != ErrStock {
		t.Fatal("missing input accepted", err)
	}
	must(t, f.s.transaction(ctx, func(tx pgx.Tx) error {
		actor := npc(f.s.World, f.region, "GRAIN")
		value, err := f.s.actor(ctx, tx, actor)
		if err != nil {
			return err
		}
		offer, err := scanOrder(tx.QueryRow(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE actor_id=$1", actor))
		if err != nil {
			return err
		}
		if err = f.s.cancelOrder(ctx, tx, &offer); err != nil {
			return err
		}
		q, _, err := f.s.stock(ctx, tx, actor, f.region, "GRAIN", "available")
		if err != nil {
			return err
		}
		if _, err = f.s.take(ctx, tx, actor, f.region, "GRAIN", "available", q, "CONSUMPTION", "unfunded-setup"); err != nil {
			return err
		}
		return f.s.transfer(ctx, tx, "drain", "TEST_TRANSFER", account(actor), account(reserve(f.s.World)), value.Balance)
	}))
	ok, _, err := f.repo.CommitNext(ctx, f.seed.Code, f.epoch.Add(6*time.Hour))
	must(t, err)
	if !ok {
		t.Fatal("tick")
	}
	if scalar(t, f, "SELECT count(*) FROM economy.journals WHERE reason='NPC_WAGE' AND journal_key=$1", fmt.Sprintf("npc-production:%s:1", npc(f.s.World, f.region, "GRAIN"))) != 0 {
		t.Fatal("unfunded wages created")
	}
	assertIntegrity(t, f)
}
func TestPostgresAgriculturalShockRespondsAndExpires(t *testing.T) {
	normal, shock := setup(t), setup(t)
	ctx := context.Background()
	for _, f := range []fixture{normal, shock} {
		must(t, f.s.transaction(ctx, func(tx pgx.Tx) error {
			a := npc(f.s.World, f.region, "GRAIN")
			o, err := scanOrder(tx.QueryRow(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE actor_id=$1", a))
			if err != nil {
				return err
			}
			if err = f.s.cancelOrder(ctx, tx, &o); err != nil {
				return err
			}
			q, _, err := f.s.stock(ctx, tx, a, f.region, "GRAIN", "available")
			if err != nil {
				return err
			}
			_, err = f.s.take(ctx, tx, a, f.region, "GRAIN", "available", q, "CONSUMPTION", "test-shock-setup")
			return err
		}))
	}
	must(t, shock.s.ScheduleEffect(ctx, "crop-shock", shock.region, "GRAIN", 7000, 1, 3, "Agricultural shock scenario"))
	for tick := int64(1); tick <= 5; tick++ {
		for _, f := range []fixture{normal, shock} {
			_, _, err := f.repo.CommitNext(ctx, f.seed.Code, f.epoch.Add(time.Duration(tick*21600)*time.Second))
			must(t, err)
		}
		if tick == 1 {
			sql := `SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements WHERE actor_id=$1 AND commodity='GRAIN' AND reason='PRODUCTION_OUTPUT'`
			if scalar(t, shock, sql, npc(shock.s.World, shock.region, "GRAIN")) >= scalar(t, normal, sql, npc(normal.s.World, normal.region, "GRAIN")) {
				t.Fatal("shock did not reduce actual first-tick output")
			}
			if scalar(t, shock, "SELECT sum(remaining) FROM economy.market_orders WHERE actor_id=$1 AND side='sell' AND status='open'", npc(shock.s.World, shock.region, "GRAIN")) >= scalar(t, normal, "SELECT sum(remaining) FROM economy.market_orders WHERE actor_id=$1 AND side='sell' AND status='open'", npc(normal.s.World, normal.region, "GRAIN")) {
				t.Fatal("market supply ignored shock")
			}
		}
	}
	must(t, shock.s.transaction(ctx, func(tx pgx.Tx) error {
		bp, err := shock.s.modifier(ctx, tx, shock.region, "GRAIN", 4)
		if err != nil {
			return err
		}
		if bp != 10000 {
			t.Fatal("effect did not expire")
		}
		return nil
	}))
	if scalar(t, shock, "SELECT count(*) FROM economy.market_price_history WHERE region_id=$1 AND commodity='GRAIN'", shock.region) != 5 {
		t.Fatal("price history missing")
	}
	assertIntegrity(t, normal)
	assertIntegrity(t, shock)
}
func TestPostgresCrossWorldIsolationAndMonetaryAudit(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "first-world", 1000)
	must(t, f.s.Monetary(ctx, "mint-test", a, 100, true, "Test controlled issuance"))
	must(t, f.s.Monetary(ctx, "burn-test", a, 100, false, "Test controlled retirement"))
	seed, rules, err := config.Load()
	must(t, err)
	seed.Code = "OTHER_WORLD"
	seed.Version = "nusa-other.1"
	must(t, f.repo.Initialize(ctx, seed, rules, f.epoch))
	snapshot, err := f.repo.Current(ctx, seed.Code)
	must(t, err)
	other := &Store{Pool: f.s.Pool, World: snapshot.World.ID, Rules: DefaultRules()}
	must(t, other.Initialize(ctx, snapshot))
	var foreignRegion string
	for _, r := range snapshot.Regions {
		if r.Code == "SUMBERJATI" {
			foreignRegion = r.ID
		}
	}
	_, err = f.s.PlaceOrder(ctx, a, "foreign-region", OrderRequest{a, foreignRegion, "FOOD", "buy", 24, 1, false}, f.epoch)
	if err != ErrInvalid {
		t.Fatal("cross-world order accepted", err)
	}
	_, err = f.s.Pool.Exec(ctx, "INSERT INTO economy.actors(id,world_id,kind,name,region_id) VALUES($1,$2,'player','cross-world',$3)", id("foreign-fk-test"), f.s.World, foreignRegion)
	if err == nil {
		t.Fatal("cross-world FK accepted")
	}
	assertIntegrity(t, f)
}
func player(t *testing.T, f fixture, label string, balance int64) string {
	t.Helper()
	a := id(f.s.World + ":test-player:" + label)
	must(t, f.s.transaction(context.Background(), func(tx pgx.Tx) error {
		if err := f.s.createActor(context.Background(), tx, Actor{ID: a, Kind: "player", Name: label, Region: f.region}); err != nil {
			return err
		}
		return f.s.transfer(context.Background(), tx, "test-starter:"+a, "STARTER_RESERVE_TRANSFER", account(reserve(f.s.World)), account(a), balance)
	}))
	return a
}
func TestPostgresBootstrapAndDatabaseGuards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	assertIntegrity(t, f)
	snapshot, err := f.repo.Current(ctx, f.seed.Code)
	must(t, err)
	must(t, f.s.Initialize(ctx, snapshot))
	if scalar(t, f, "SELECT count(*) FROM economy.journals WHERE reason='MINT_BOOTSTRAP'") != 1 {
		t.Fatal("duplicate bootstrap")
	}
	_, err = f.s.Pool.Exec(ctx, "UPDATE economy.money_accounts SET balance_minor=balance_minor+1 WHERE id=$1", account(reserve(f.s.World)))
	if err == nil {
		t.Fatal("direct balance edit")
	}
	tx, err := f.s.Pool.Begin(ctx)
	must(t, err)
	_, err = tx.Exec(ctx, "INSERT INTO economy.journals(id,world_id,journal_key,reason) VALUES($1,$2,'bad','bad')", id("bad"), f.s.World)
	must(t, err)
	if err = tx.Commit(ctx); err == nil {
		t.Fatal("empty journal committed")
	}
	tx, err = f.s.Pool.Begin(ctx)
	must(t, err)
	_, err = tx.Exec(ctx, "INSERT INTO economy.journals(id,world_id,journal_key,reason) VALUES($1,$2,'bad2','bad')", id("bad2"), f.s.World)
	must(t, err)
	_, err = tx.Exec(ctx, "INSERT INTO economy.ledger_entries(world_id,journal_id,account_id,amount_minor) VALUES($1,$2,$3,1)", f.s.World, id("bad2"), account(reserve(f.s.World)))
	must(t, err)
	if err = tx.Commit(ctx); err == nil {
		t.Fatal("unbalanced journal committed")
	}
	assertIntegrity(t, f)
	_, err = f.s.Pool.Exec(ctx, "INSERT INTO economy.ledger_entries(world_id,journal_id,account_id,amount_minor) SELECT world_id,id,$1,1 FROM economy.journals LIMIT 1", account(reserve(f.s.World)))
	if err == nil {
		t.Fatal("posted journal accepted new entries")
	}
}
func TestPostgresGeneratedCommandSequencesAndOutboxDelivery(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	actors := []string{player(t, f, "property-a", 2000), player(t, f, "property-b", 2000), player(t, f, "property-c", 2000)}
	rng := rand.New(rand.NewPCG(17, 31))
	for i := 0; i < 120; i++ {
		a := actors[rng.IntN(len(actors))]
		code := []string{"GRAIN", "FOOD", "TOOLS"}[rng.IntN(3)]
		side := []string{"buy", "sell"}[rng.IntN(2)]
		price := int64(rng.IntN(45) + 1)
		q := int64(rng.IntN(5) + 1)
		raw, err := f.s.PlaceOrder(ctx, a, fmt.Sprintf("generated-%d", i), OrderRequest{a, f.region, code, side, price, q, rng.IntN(2) == 0}, f.epoch.Add(time.Duration(i)*time.Second))
		if err != nil && err != ErrFunds && err != ErrStock {
			t.Fatal(err)
		}
		if err == nil {
			var o Order
			must(t, json.Unmarshal(raw, &o))
			if o.Status == "open" && rng.IntN(2) == 0 {
				_, err = f.s.CancelOrder(ctx, a, fmt.Sprintf("generated-cancel-%d", i), o.ID)
				must(t, err)
			}
		}
		if i%10 == 0 {
			assertIntegrity(t, f)
		}
	}
	must(t, f.s.PublishEvents(ctx))
	count := scalar(t, f, "SELECT count(*) FROM economy.event_feed")
	must(t, f.s.PublishEvents(ctx))
	if scalar(t, f, "SELECT count(*) FROM economy.event_feed") != count {
		t.Fatal("duplicate published events")
	}
	if scalar(t, f, "SELECT count(*) FROM economy.outbox_events WHERE published_at IS NULL") != 0 {
		t.Fatal("outbox not acknowledged")
	}
	assertIntegrity(t, f)
}
func TestPostgresHundredConcurrentBuyersLimitedStock(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	seller := player(t, f, "seller", 1000)
	// Remove the seed GRAIN ask from this book, then transfer ten genuine seed units.
	must(t, f.s.transaction(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+orderColumns+" FROM economy.market_orders WHERE region_id=$1 AND commodity='GRAIN'", f.region)
		if err != nil {
			return err
		}
		orders := []Order{}
		for rows.Next() {
			o, err := scanOrder(rows)
			if err != nil {
				return err
			}
			orders = append(orders, o)
		}
		rows.Close()
		for i := range orders {
			if err = f.s.cancelOrder(ctx, tx, &orders[i]); err != nil {
				return err
			}
		}
		_, err = f.s.move(ctx, tx, npc(f.s.World, f.region, "GRAIN"), seller, f.region, f.region, "GRAIN", "available", "available", 10, "TEST_TRANSFER", "test")
		return err
	}))
	_, err := f.s.PlaceOrder(ctx, seller, "offer", OrderRequest{seller, f.region, "GRAIN", "sell", 100, 10, false}, f.epoch)
	must(t, err)
	buyers := []string{}
	for i := 0; i < 100; i++ {
		buyers = append(buyers, player(t, f, fmt.Sprint(i), 1000))
	}
	var wg sync.WaitGroup
	var filled atomic.Int64
	errs := make(chan error, 100)
	for _, buyer := range buyers {
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			raw, err := f.s.PlaceOrder(ctx, a, "buy", OrderRequest{a, f.region, "GRAIN", "buy", 100, 1, true}, f.epoch)
			if err != nil {
				errs <- err
				return
			}
			var o Order
			if err = json.Unmarshal(raw, &o); err != nil {
				errs <- err
				return
			}
			if o.Remaining == 0 {
				filled.Add(1)
			}
		}(buyer)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if filled.Load() != 10 {
		t.Fatalf("fills %d", filled.Load())
	}
	if scalar(t, f, "SELECT count(*) FROM economy.market_trades WHERE commodity='GRAIN' AND region_id=$1", f.region) != 10 {
		t.Fatal("trade count")
	}
	if scalar(t, f, "SELECT sum(balance_minor) FROM economy.money_accounts WHERE purpose LIKE 'escrow:%'") != 0 {
		t.Fatal("escrow leaked")
	}
	assertIntegrity(t, f)
}
func TestPostgresPriceTimePartialRefundCancelAndIdempotency(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "buyer", 2000)
	now := f.epoch
	req := OrderRequest{a, f.region, "FOOD", "buy", 30, 3, false}
	first, err := f.s.PlaceOrder(ctx, a, "buy", req, now)
	must(t, err)
	second, err := f.s.PlaceOrder(ctx, a, "buy", req, now.Add(time.Hour))
	must(t, err)
	if string(first) != string(second) {
		t.Fatal("replay response changed")
	}
	req.Quantity = 4
	if _, err = f.s.PlaceOrder(ctx, a, "buy", req, now); err != ErrConflict {
		t.Fatalf("key conflict %v", err)
	}
	if scalar(t, f, "SELECT balance_minor FROM economy.money_accounts WHERE id=$1", account(a)) != 1928 {
		t.Fatal("resting price/refund")
	}
	if scalar(t, f, "SELECT sum(quantity) FROM economy.inventory_balances WHERE actor_id=$1 AND commodity='FOOD'", a) != 3 {
		t.Fatal("duplicate items")
	}
	raw, err := f.s.PlaceOrder(ctx, a, "rest", OrderRequest{a, f.region, "GRAIN", "buy", 1, 5, false}, now)
	must(t, err)
	var o Order
	must(t, json.Unmarshal(raw, &o))
	_, err = f.s.CancelOrder(ctx, a, "cancel", o.ID)
	must(t, err)
	if scalar(t, f, "SELECT balance_minor FROM economy.money_accounts WHERE id=$1", escrow(a, o.ID)) != 0 {
		t.Fatal("cancel refund")
	}
	assertIntegrity(t, f)
}
func TestPostgresProductionJobsPayrollAndCrashRecovery(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "producer", 5000)
	raw, err := f.s.CreateBusiness(ctx, a, "business", BusinessRequest{"Dapur", f.region, "FOOD"})
	must(t, err)
	var b Actor
	must(t, json.Unmarshal(raw, &b))
	_, err = f.s.PlaceOrder(ctx, a, "inputs", OrderRequest{b.ID, f.region, "GRAIN", "buy", 12, 30, true}, f.epoch)
	must(t, err)
	raw, err = f.s.StartProduction(ctx, a, "job", ProductionRequest{b.ID, 2}, f.epoch)
	must(t, err)
	var job Job
	must(t, json.Unmarshal(raw, &job))
	// Simulate worker failure at the outbox boundary: all outputs and wages roll back.
	_, err = f.s.Pool.Exec(ctx, `CREATE FUNCTION economy.test_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.event_type='PRODUCTION_COMPLETED' THEN RAISE EXCEPTION 'injected crash'; END IF; RETURN NEW; END $$; CREATE TRIGGER test_fail BEFORE INSERT ON economy.outbox_events FOR EACH ROW EXECUTE FUNCTION economy.test_fail()`)
	must(t, err)
	if err = f.s.CompleteDue(ctx, job.Finish); err == nil {
		t.Fatal("fault not triggered")
	}
	if scalar(t, f, "SELECT count(*) FROM economy.production_jobs WHERE status='completed'") != 0 {
		t.Fatal("partial completion")
	}
	_, err = f.s.Pool.Exec(ctx, "DROP TRIGGER test_fail ON economy.outbox_events; DROP FUNCTION economy.test_fail()")
	must(t, err)
	replacement, err := postgres.Open(ctx, f.url)
	must(t, err)
	defer replacement.Close()
	restart := &Store{Pool: replacement.Pool, World: f.s.World, Rules: f.s.Rules}
	must(t, restart.CompleteDue(ctx, job.Finish))
	must(t, restart.CompleteDue(ctx, job.Finish))
	if scalar(t, f, "SELECT sum(quantity) FROM economy.inventory_balances WHERE actor_id=$1 AND commodity='FOOD'", b.ID) != job.Output {
		t.Fatal("job duplicated")
	}
	_, err = f.s.CancelProduction(ctx, a, "late-cancel", job.ID, job.Finish.Add(time.Second))
	if err != ErrConflict {
		t.Fatal("completed job cancelled")
	}
	raw, err = f.s.StartProduction(ctx, a, "canceljob", ProductionRequest{b.ID, 1}, job.Finish)
	must(t, err)
	var cancel Job
	must(t, json.Unmarshal(raw, &cancel))
	_, err = f.s.CancelProduction(ctx, a, "canceljob-action", cancel.ID, job.Finish.Add(time.Second))
	must(t, err)
	must(t, f.s.CompleteDue(ctx, job.Finish.Add(time.Hour)))
	if scalar(t, f, "SELECT count(*) FROM economy.production_jobs WHERE status='completed'") != 1 {
		t.Fatal("cancelled job completed")
	}
	_, err = f.s.StartWork(ctx, a, "work", npc(f.s.World, f.region, "GRAIN"), f.epoch)
	must(t, err)
	must(t, f.s.CompleteDue(ctx, f.epoch.Add(time.Hour)))
	must(t, f.s.CompleteDue(ctx, f.epoch.Add(time.Hour)))
	if scalar(t, f, "SELECT count(*) FROM economy.journals WHERE reason='EMPLOYMENT_WAGE'") != 1 {
		t.Fatal("wages duplicated")
	}
	assertIntegrity(t, f)
}
func TestPostgresShipmentRoadSnapshotExactlyOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := player(t, f, "shipper", 5000)
	_, err := f.s.PlaceOrder(ctx, a, "food", OrderRequest{a, f.region, "FOOD", "buy", 24, 10, true}, f.epoch)
	must(t, err)
	var routeID string
	must(t, f.s.Pool.QueryRow(ctx, "SELECT id::text FROM economy.routes WHERE source_id=$1 ORDER BY id LIMIT 1", f.region).Scan(&routeID))
	raw, err := f.s.CreateShipment(ctx, a, "ship", ShipmentRequest{a, routeID, "FOOD", 5, 1}, f.epoch)
	must(t, err)
	var sh Shipment
	must(t, json.Unmarshal(raw, &sh))
	_, err = f.s.Pool.Exec(ctx, "UPDATE economy.routes SET infrastructure=90,version=version+1 WHERE id=$1", routeID)
	must(t, err)
	_, err = f.s.CreateShipment(ctx, a, "stale", ShipmentRequest{a, routeID, "FOOD", 1, 1}, f.epoch)
	if err != ErrConflict {
		t.Fatal("stale quote accepted")
	}
	if scalar(t, f, "SELECT cost_minor FROM economy.shipments WHERE id=$1", sh.ID) != sh.Cost {
		t.Fatal("retroactive freight")
	}
	must(t, f.s.CompleteDue(ctx, sh.Arrival.Add(-time.Second)))
	if scalar(t, f, "SELECT count(*) FROM economy.shipments WHERE status='delivered'") != 0 {
		t.Fatal("early delivery")
	}
	must(t, f.s.CompleteDue(ctx, sh.Arrival))
	must(t, f.s.CompleteDue(ctx, sh.Arrival))
	if scalar(t, f, "SELECT count(*) FROM economy.outbox_events WHERE event_type='SHIPMENT_DELIVERED'") != 1 {
		t.Fatal("delivery duplicated")
	}
	assertIntegrity(t, f)
}
func TestPostgresEconomicReplay120Ticks(t *testing.T) {
	a, b := setup(t), setup(t)
	ctx := context.Background()
	for tick := int64(1); tick <= 120; tick++ {
		now := a.epoch.Add(time.Duration(tick*21600) * time.Second)
		for _, f := range []fixture{a, b} {
			ok, _, err := f.repo.CommitNext(ctx, f.seed.Code, now)
			must(t, err)
			if !ok {
				t.Fatal("tick not committed")
			}
			must(t, f.s.CompleteDue(ctx, now))
		}
		var ah, bh string
		must(t, a.s.Pool.QueryRow(ctx, "SELECT state_hash FROM economy.tick_history WHERE tick_no=$1", tick).Scan(&ah))
		must(t, b.s.Pool.QueryRow(ctx, "SELECT state_hash FROM economy.tick_history WHERE tick_no=$1", tick).Scan(&bh))
		if ah != bh {
			t.Fatalf("economic replay diverged at %d", tick)
		}
	}
	assertIntegrity(t, a)
	assertIntegrity(t, b)
	if scalar(t, a, "SELECT sum(produced) FROM economy.tick_history") <= 0 || scalar(t, a, "SELECT sum(food_consumed) FROM economy.tick_history") <= 0 {
		t.Fatal("idle economy inactive")
	}
}
func TestPostgresHTTPAuthCSRFPrivacyAndOnboardingReplay(t *testing.T) {
	f := setup(t)
	h := NewHTTP(f.s, true)
	ctx := context.Background()
	request := func(method, path, body, key, csrfToken string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", "http://localhost:3000")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", csrfToken)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := request("GET", "/v1/economy?region_id="+f.region+"&commodity=FOOD", "", "", "", nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var view map[string]json.RawMessage
	must(t, json.Unmarshal(w.Body.Bytes(), &view))
	if _, exists := view["actors"]; exists {
		t.Fatal("private data leaked")
	}
	if w = request("POST", "/v1/economy/orders", `{}`, "test", "", nil); w.Code != 401 {
		t.Fatal("anonymous mutation")
	}
	key := strings.Repeat("a", 64)
	payload := fmt.Sprintf(`{"name":"Arga","region_id":%q}`, f.region)
	w = request("POST", "/v1/economy/session", payload, key, "", nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	cookie := w.Result().Cookies()[0]
	w = request("POST", "/v1/economy/session", payload, key, "", nil)
	if w.Code != 201 {
		t.Fatal("onboard replay", w.Body.String())
	}
	if scalar(t, f, "SELECT count(*) FROM economy.journals WHERE reason='STARTER_RESERVE_TRANSFER'") != 1 {
		t.Fatal("starter duplicated")
	}
	w = request("GET", "/v1/economy", "", "", "", cookie)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	must(t, json.Unmarshal(w.Body.Bytes(), &view))
	var csrfToken string
	must(t, json.Unmarshal(view["csrf_token"], &csrfToken))
	for _, path := range []string{"/v1/economy/wallet", "/v1/economy/transactions", "/v1/economy/inventory", "/v1/economy/jobs", "/v1/economy/recipes", "/v1/economy/inspector", "/v1/economy/metrics", "/v1/markets/" + f.region + "/orderbook", "/v1/markets/" + f.region + "/prices"} {
		w = request("GET", path, "", "", "", cookie)
		if w.Code != 200 {
			t.Fatalf("contract %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	w = request("POST", "/v1/economy/businesses", fmt.Sprintf(`{"name":"API Farm","region_id":%q,"recipe":"GRAIN"}`, f.region), "api-business", csrfToken, cookie)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var company Actor
	must(t, json.Unmarshal(w.Body.Bytes(), &company))
	for _, path := range []string{"/v1/economy/businesses/" + company.ID, "/v1/economy/businesses/" + company.ID + "/financials"} {
		w = request("GET", path, "", "", "", cookie)
		if w.Code != 200 {
			t.Fatalf("detail %s %d %s", path, w.Code, w.Body.String())
		}
	}
	payload = `{"commodity_code":"FOOD","side":"buy","limit_price_minor":24,"quantity":1}`
	w = request("POST", "/v1/markets/"+f.region+"/orders", payload, "contract-order", csrfToken, cookie)
	if w.Code != 200 {
		t.Fatal("market contract", w.Code, w.Body.String())
	}
	var apiOrder Order
	must(t, json.Unmarshal(w.Body.Bytes(), &apiOrder))
	w = request("GET", "/v1/markets/orders/"+apiOrder.ID, "", "", "", cookie)
	if w.Code != 200 {
		t.Fatal("order detail", w.Code, w.Body.String())
	}
	if w = request("POST", "/v1/economy/orders", `{}`, "test", "", cookie); w.Code != 403 {
		t.Fatal("csrf bypass")
	}
	payload = fmt.Sprintf(`{"actor_id":%q,"region_id":%q,"commodity":"FOOD","side":"buy","price_minor":24,"quantity":1}`, npc(f.s.World, f.region, "FOOD"), f.region)
	if w = request("POST", "/v1/economy/orders", payload, "attack", csrfToken, cookie); w.Code != 403 {
		t.Fatal("owner bypass", w.Body.String())
	}
	denied := NewHTTP(f.s, false)
	r := httptest.NewRequest("POST", "/v1/economy/session", strings.NewReader(payload))
	r.Header.Set("Origin", "http://localhost:3000")
	w = httptest.NewRecorder()
	denied.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("production local registration enabled")
	}
	snapshot, err := f.repo.Current(ctx, f.seed.Code)
	must(t, err)
	if len(snapshot.Regions) != 9 {
		t.Fatal("world damaged")
	}
	assertIntegrity(t, f)
}
