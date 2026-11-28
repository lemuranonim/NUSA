package economy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"nusa/api/internal/world/domain"
	"time"
)

var (
	ErrInvalid   = errors.New("invalid_request")
	ErrFunds     = errors.New("insufficient_funds")
	ErrStock     = errors.New("insufficient_available_stock")
	ErrCapacity  = errors.New("insufficient_capacity_or_labor")
	ErrConflict  = errors.New("idempotency_key_conflict")
	ErrForbidden = errors.New("forbidden")
	ErrNotDue    = errors.New("not_due")
	ErrEnergy    = errors.New("insufficient_energy")
)

type Recipe struct {
	Code          string `json:"code"`
	Input         string `json:"input,omitempty"`
	InputQuantity int64  `json:"input_quantity"`
	Output        int64  `json:"output"`
	Seconds       int64  `json:"duration_seconds"`
	Water         int64  `json:"water"`
	Forest        int64  `json:"forest"`
	Capacity      string `json:"capacity"`
	Wage          int64  `json:"wage_minor"`
}
type Rules struct {
	Version             string   `json:"version"`
	Currency            string   `json:"currency"`
	FeeBP               int64    `json:"market_fee_bp"`
	Starter             int64    `json:"starter_minor"`
	WorkWage            int64    `json:"work_wage_minor"`
	WorkSeconds         int64    `json:"work_seconds"`
	WorkCooldownSeconds int64    `json:"work_cooldown_seconds"`
	MaxOrderQuantity    int64    `json:"max_order_quantity"`
	MaxPrice            int64    `json:"max_price_minor"`
	Recipes             []Recipe `json:"recipes"`
	Assumptions         string   `json:"assumptions"`
}

// dailyWorkRules preserves the immutable rules used before repeatable work.
func dailyWorkRules() Rules {
	return Rules{
		Version: "0.3.0-alpha.1", Currency: "NUS", FeeBP: 100, Starter: 2000, WorkWage: 50, WorkSeconds: 300, WorkCooldownSeconds: 86400, MaxOrderQuantity: 100000, MaxPrice: 1000000,
		Recipes: []Recipe{
			{"GRAIN", "", 0, 5, 1200, 2, 0, "FARM_LAND", 5},
			{"VEGETABLE", "", 0, 4, 1200, 2, 0, "FARM_LAND", 5},
			{"LUMBER", "", 0, 3, 1500, 0, 2, "FOREST", 5},
			{"FOOD", "GRAIN", 3, 2, 900, 0, 0, "INDUSTRIAL_CAPACITY", 5},
			{"TOOLS", "LUMBER", 2, 1, 1800, 0, 0, "INDUSTRIAL_CAPACITY", 5},
		},
		Assumptions: "Integer NUS (1 NUS = 1 minor unit), half-up market fees charged to seller. LUMBER recipe, wages, 5-minute daily work, capacities, bootstrap goods, routes and NPC policy are versioned alpha balancing choices. Food demand is ceil(population/100) units per world day. No real money, banking or shares.",
	}
}
func DefaultRules() Rules {
	r := dailyWorkRules()
	r.Version = "0.5.2-work.1"
	r.WorkCooldownSeconds = 0
	r.Assumptions = "Integer NUS (1 NUS = 1 minor unit), half-up market fees charged to seller. LUMBER recipe, wages, repeatable 5-minute work limited by energy, employer funds/capacity and one active personal activity, bootstrap goods, routes and NPC policy are versioned alpha balancing choices. Food demand is ceil(population/100) units per world day. No real money, banking or shares."
	return r
}
func (r Rules) Recipe(code string) (Recipe, bool) {
	for _, v := range r.Recipes {
		if v.Code == code {
			return v, true
		}
	}
	return Recipe{}, false
}
func hash(v any) string {
	b, _ := json.Marshal(v)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
func id(s string) string                      { return domain.StableID("economy:" + s) }
func account(actor string) string             { return id(actor + ":cash") }
func escrow(actor, reference string) string   { return id(actor + ":escrow:" + reference) }
func npc(world, region, recipe string) string { return id(world + ":" + region + ":npc:" + recipe) }
func household(world, region string) string   { return id(world + ":" + region + ":household") }
func treasury(world, region string) string    { return id(world + ":" + region + ":treasury") }
func reserve(world string) string             { return id(world + ":reserve") }
func control(world string) string             { return id(world + ":control") }
func logistics(world string) string           { return id(world + ":logistics") }

// Limits at the API boundary keep all products and fixed-point arithmetic in int64.
func Fee(gross, bp int64) int64 { return (gross*bp + 5000) / 10000 }
func ShippingCost(base, distance, quantity, rate, roadBP int64) int64 {
	return base + (distance*quantity*rate*roadBP+9999)/10000
}
func RoadFactor(infrastructure int64) int64 { return 15000 - infrastructure*100 }
func Yield(base, batches int64, soil, weather, infrastructure int, agriculture bool) int64 {
	// Sequential integer fixed-point multiplication with floor, explicitly versioned.
	q := base * batches * 10000
	if agriculture {
		q = q * int64(5000+soil*50) / 10000
		q = q * int64(5000+weather*50) / 10000
	}
	q = q * int64(7500+infrastructure*25) / 10000
	return q / 10000
}

type OrderRequest struct {
	Actor     string `json:"actor_id"`
	Region    string `json:"region_id"`
	Commodity string `json:"commodity"`
	Side      string `json:"side"`
	Price     int64  `json:"price_minor"`
	Quantity  int64  `json:"quantity"`
	IOC       bool   `json:"ioc"`
}
type Order struct {
	ID        string    `json:"id"`
	Actor     string    `json:"actor_id"`
	Region    string    `json:"region_id"`
	Commodity string    `json:"commodity"`
	Side      string    `json:"side"`
	Price     int64     `json:"price_minor"`
	Quantity  int64     `json:"quantity"`
	Remaining int64     `json:"remaining"`
	Sequence  int64     `json:"sequence"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
type Actor struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Region  string `json:"region_id"`
	Owner   string `json:"owner_id"`
	Balance int64  `json:"balance_minor"`
}
type Inventory struct {
	Actor     string `json:"actor_id"`
	Region    string `json:"region_id"`
	Commodity string `json:"commodity"`
	Bucket    string `json:"bucket"`
	Quantity  int64  `json:"quantity"`
	Value     int64  `json:"value_minor"`
}
type Business struct {
	Actor
	Recipe    string `json:"recipe"`
	Capacity  int64  `json:"facility_capacity"`
	Employees int64  `json:"employee_capacity"`
	NPC       bool   `json:"npc"`
	Status    string `json:"status"`
}
type Job struct {
	ID       string    `json:"id"`
	Business string    `json:"business_id"`
	Recipe   string    `json:"recipe"`
	Batches  int64     `json:"batches"`
	Output   int64     `json:"output_quantity"`
	Wage     int64     `json:"wage_minor"`
	Status   string    `json:"status"`
	Finish   time.Time `json:"finish_at"`
}
type Shipment struct {
	ID           string    `json:"id"`
	Actor        string    `json:"actor_id"`
	Route        string    `json:"route_id"`
	Commodity    string    `json:"commodity"`
	Quantity     int64     `json:"quantity"`
	Cost         int64     `json:"cost_minor"`
	RouteVersion int64     `json:"route_version"`
	RoadBP       int64     `json:"road_factor_bp"`
	Status       string    `json:"status"`
	Arrival      time.Time `json:"arrives_at"`
}
type Route struct {
	ID             string `json:"id"`
	Source         string `json:"source_id"`
	Destination    string `json:"destination_id"`
	Distance       int64  `json:"distance"`
	Base           int64  `json:"base_cost_minor"`
	Rate           int64  `json:"rate_minor"`
	Seconds        int64  `json:"duration_seconds"`
	Infrastructure int64  `json:"infrastructure"`
	Version        int64  `json:"version"`
}

func validateText(value string, max int) error {
	if len(value) < 1 || len(value) > max {
		return fmt.Errorf("%w: text length", ErrInvalid)
	}
	return nil
}
