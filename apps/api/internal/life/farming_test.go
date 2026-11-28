package life

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
)

func farmReceipt(t *testing.T, raw []byte, err error) map[string]any {
	t.Helper()
	must(t, err)
	var result map[string]any
	must(t, json.Unmarshal(raw, &result))
	return result
}

func (f fixture) farmLease(t *testing.T, actor, key string, at time.Time) string {
	t.Helper()
	raw, err := f.s.LeaseFarmPlot(ctx, actor, key, "", at)
	return farmReceipt(t, raw, err)["plot_id"].(string)
}

func (f fixture) farmSeeds(t *testing.T, actor string, quantity int64) {
	t.Helper()
	raw, err := f.s.Economy.PlaceOrder(ctx, actor, "seed-purchase", economy.OrderRequest{
		Actor: actor, Region: f.region, Commodity: "GRAIN", Side: "buy",
		Price:    f.n(t, "SELECT min(price_minor) FROM economy.market_orders WHERE region_id=$1 AND commodity='GRAIN' AND side='sell' AND status='open'", f.region),
		Quantity: quantity, IOC: true,
	}, f.at)
	must(t, err)
	var order economy.Order
	must(t, json.Unmarshal(raw, &order))
	if order.Remaining != 0 {
		t.Fatal("seed purchase did not fill")
	}
}

func TestPostgresFarmOfflineHarvestReplayAndMarket(t *testing.T) {
	f := setup(t)
	actor, _ := f.player(t, "farm-owner")
	plot := f.farmLease(t, actor, "lease", f.at)
	f.farmSeeds(t, actor, 2)
	var planted []byte
	var err error
	planted, err = f.s.PlantFarm(ctx, actor, "plant-once", plot, f.at)
	cycle := farmReceipt(t, planted, err)["cycle_id"].(string)
	var group sync.WaitGroup
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			replayed, err := f.s.PlantFarm(ctx, actor, "plant-once", plot, f.at.Add(time.Second))
			if err != nil || !bytes.Equal(planted, replayed) {
				t.Errorf("plant replay failed: %v", err)
			}
		}()
	}
	group.Wait()
	_, err = f.s.HarvestFarm(ctx, actor, "early", cycle, f.at.Add(299*time.Second))
	if !errors.Is(err, ErrCropNotReady) {
		t.Fatal("early harvest accepted", err)
	}
	// A fresh service reads persisted timestamps. No timer or worker state is needed.
	fresh := &Service{Economy: f.s.Economy, World: f.s.World}
	view, err := fresh.FarmView(ctx, actor, f.at.Add(300*time.Second))
	must(t, err)
	var plots []struct {
		CropStatus string `json:"crop_status"`
	}
	must(t, json.Unmarshal(view["plots"].(json.RawMessage), &plots))
	if len(plots) != 1 || plots[0].CropStatus != "ready" {
		t.Fatal("offline crop was not ready")
	}
	errorsChannel := make(chan error, 6)
	for i := 0; i < 6; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			_, err := fresh.HarvestFarm(ctx, actor, fmt.Sprintf("harvest-%d", i), cycle, f.at.Add(301*time.Second))
			errorsChannel <- err
		}(i)
	}
	group.Wait()
	close(errorsChannel)
	successes := 0
	for err := range errorsChannel {
		if err == nil {
			successes++
		} else if !errors.Is(err, economy.ErrConflict) {
			t.Fatal(err)
		}
	}
	if successes != 1 || f.n(t, "SELECT xp FROM life.profiles WHERE actor_id=$1", actor) != 15 ||
		f.n(t, "SELECT count(*) FROM economy.inventory_movements WHERE actor_id=$1 AND reason='FARM_HARVEST'", actor) != 1 ||
		f.n(t, "SELECT count(*) FROM life.activity_costs WHERE actor_id=$1 AND source_type='farm_plant'", actor) != 1 {
		t.Fatal("farm reward or cost duplicated")
	}
	quantity := f.n(t, "SELECT output_quantity FROM life.crop_cycles WHERE id=$1", cycle)
	buyer, _ := f.player(t, "farm-crop-buyer")
	_, err = f.s.Economy.PlaceOrder(ctx, buyer, "crop-demand", economy.OrderRequest{
		Actor: buyer, Region: f.region, Commodity: "GRAIN", Side: "buy", Price: 1, Quantity: quantity,
	}, f.at.Add(302*time.Second))
	must(t, err)
	raw, err := f.s.Economy.PlaceOrder(ctx, actor, "sell-crop", economy.OrderRequest{
		Actor: actor, Region: f.region, Commodity: "GRAIN", Side: "sell", Price: 1, Quantity: quantity, IOC: true,
	}, f.at.Add(302*time.Second))
	must(t, err)
	var sold economy.Order
	must(t, json.Unmarshal(raw, &sold))
	if sold.Remaining != 0 {
		t.Fatal("harvest could not be sold in the shared market")
	}
	must(t, f.r.Migrate(ctx))
	if f.n(t, "SELECT count(*) FROM life.crop_cycles WHERE actor_id=$1", actor) != 1 {
		t.Fatal("repeat migration changed farm state")
	}
	f.integrity(t)
}

func TestPostgresFarmOwnershipRollbackAndLeaseLimits(t *testing.T) {
	f := setup(t)
	actor, cookie := f.player(t, "farm-private-owner")
	other, _ := f.player(t, "farm-outsider")
	plot := f.farmLease(t, actor, "first", f.at)
	energy := f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", actor)
	water := f.n(t, "SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='WATER'", f.region)
	_, err := f.s.PlantFarm(ctx, actor, "missing-seed", plot, f.at)
	if !errors.Is(err, economy.ErrStock) {
		t.Fatal(err)
	}
	if f.n(t, "SELECT energy FROM life.profiles WHERE actor_id=$1", actor) != energy ||
		f.n(t, "SELECT quantity FROM world.region_resources WHERE region_id=$1 AND resource_code='WATER'", f.region) != water {
		t.Fatal("failed planting spent resources")
	}
	_, err = f.s.PlantFarm(ctx, other, "foreign", plot, f.at)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("foreign plot exposed", err)
	}
	view, err := f.s.FarmView(ctx, other, f.at)
	must(t, err)
	if string(view["plots"].(json.RawMessage)) != "[]" {
		t.Fatal("foreign plots leaked")
	}
	f.farmLease(t, actor, "second", f.at)
	f.farmLease(t, actor, "third", f.at)
	_, err = f.s.LeaseFarmPlot(ctx, actor, "fourth", "", f.at)
	if !errors.Is(err, economy.ErrCapacity) {
		t.Fatal("plot limit ignored", err)
	}
	_, err = f.s.LeaseFarmPlot(ctx, actor, "early-renew", plot, f.at.Add(time.Hour))
	if !errors.Is(err, economy.ErrConflict) {
		t.Fatal("early renewal accepted", err)
	}
	_, err = f.s.LeaseFarmPlot(ctx, actor, "renew", plot, f.at.Add(6*24*time.Hour))
	must(t, err)
	if f.n(t, "SELECT count(*) FROM life.farm_leases WHERE plot_id=$1", plot) != 2 {
		t.Fatal("lease history missing")
	}
	request := httptest.NewRequest("POST", "/v1/life/farm/plant", strings.NewReader(`{"plot_id":"invalid"}`))
	request.Header.Set("Origin", "http://127.0.0.1:3000")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "invalid-id")
	csrf := sha256.Sum256([]byte("nusa-economy-csrf:" + cookie))
	request.Header.Set("X-CSRF-Token", hex.EncodeToString(csrf[:]))
	request.AddCookie(&http.Cookie{Name: "nusa_economy", Value: cookie})
	response := httptest.NewRecorder()
	(&HTTP{f.s, func() time.Time { return f.at }}).ServeHTTP(response, request)
	if response.Code != 400 {
		t.Fatal("malformed plot ID not rejected", response.Code, response.Body.String())
	}
	f.integrity(t)
}

func TestPostgresFarmCapacitySharedWithProductionAndFundsRollback(t *testing.T) {
	f := setup(t)
	actor, _ := f.player(t, "farm-capacity")
	poor, _ := f.player(t, "farm-poor")
	_, err := f.r.Pool.Exec(ctx, "UPDATE world.region_resources SET quantity=1 WHERE region_id=$1 AND resource_code='FARM_LAND'", f.region)
	must(t, err)
	f.farmLease(t, actor, "last-plot", f.at)
	raw, err := f.s.Economy.CreateBusiness(ctx, poor, "farm-business", economy.BusinessRequest{Name: "Shared land", Region: f.region, Recipe: "GRAIN"})
	must(t, err)
	var business economy.Actor
	must(t, json.Unmarshal(raw, &business))
	_, err = f.s.Economy.StartProduction(ctx, poor, "overlap", economy.ProductionRequest{Business: business.ID, Batches: 1}, f.at)
	if !errors.Is(err, economy.ErrCapacity) {
		t.Fatal("production ignored leased land", err)
	}
	_, err = f.r.Pool.Exec(ctx, "UPDATE world.region_resources SET quantity=10 WHERE region_id=$1 AND resource_code='FARM_LAND'", f.region)
	must(t, err)
	must(t, f.s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		balance, err := f.s.Economy.SocialCash(ctx, tx, poor)
		if err != nil {
			return err
		}
		_, err = f.s.Economy.SocialTransfer(ctx, tx, "fixture-spend", "TEST_TRANSFER", poor, actor, balance)
		return err
	}))
	_, err = f.s.LeaseFarmPlot(ctx, poor, "unfunded", "", f.at)
	if !errors.Is(err, economy.ErrFunds) || f.n(t, "SELECT count(*) FROM life.farm_plots WHERE actor_id=$1", poor) != 0 {
		t.Fatal("unfunded lease left a plot", err)
	}
	f.integrity(t)
}
