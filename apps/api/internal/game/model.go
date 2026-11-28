package game

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type Region struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	ParentID       string `json:"parentId"`
	Population     int    `json:"population"`
	Infrastructure int    `json:"infrastructure"`
	Happiness      int    `json:"happiness"`
	Weather        int    `json:"weather"`
	Specialty      string `json:"specialty"`
}
type Player struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	RegionID     string         `json:"regionId"`
	Energy       int            `json:"energy"`
	XP           int            `json:"xp"`
	Reputation   int            `json:"reputation"`
	Skills       map[string]int `json:"skills"`
	Inventory    map[string]int `json:"inventory"`
	JoinedDay    int            `json:"joinedDay"`
	Cooperative  bool           `json:"cooperative"`
	LastEnergyAt int64          `json:"lastEnergyAt"`
	CreatedAt    int64          `json:"createdAt"`
	LastPostAt   int64          `json:"lastPostAt"`
}
type Entry struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Kind   string `json:"kind"`
	At     int64  `json:"at"`
}
type Order struct {
	ID       string `json:"id"`
	SellerID string `json:"sellerId"`
	RegionID string `json:"regionId"`
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
	NPC      bool   `json:"npc"`
}
type Project struct {
	ID           string          `json:"id"`
	RegionID     string          `json:"regionId"`
	Kind         string          `json:"kind"`
	AuthorID     string          `json:"authorId"`
	Cost         int64           `json:"cost"`
	Status       string          `json:"status"`
	Votes        map[string]bool `json:"votes"`
	NPCSupport   int             `json:"npcSupport"`
	StartedDay   int             `json:"startedDay"`
	CompletedDay int             `json:"completedDay"`
}
type Feed struct {
	ID       string `json:"id"`
	RegionID string `json:"regionId"`
	Actor    string `json:"actor"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	At       int64  `json:"at"`
}
type Candidate struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Program  string `json:"program"`
	NPCVotes int    `json:"npcVotes"`
}
type Election struct {
	ID         string            `json:"id"`
	RegionID   string            `json:"regionId"`
	EndDay     int               `json:"endDay"`
	Candidates []Candidate       `json:"candidates"`
	Votes      map[string]string `json:"votes"`
	Winner     string            `json:"winner"`
}
type Receipt struct {
	Fingerprint string `json:"fingerprint"`
	Kind        string `json:"kind"`
}
type World struct {
	Schema    int                           `json:"schema"`
	Day       int                           `json:"day"`
	LastTick  int64                         `json:"lastTick"`
	Regions   []Region                      `json:"regions"`
	Players   map[string]*Player            `json:"players"`
	Wallets   map[string]int64              `json:"wallets"`
	Ledger    []Entry                       `json:"ledger"`
	Orders    map[string]*Order             `json:"orders"`
	Projects  map[string]*Project           `json:"projects"`
	Feed      []Feed                        `json:"feed"`
	Elections map[string]*Election          `json:"elections"`
	Receipts  map[string]map[string]Receipt `json:"receipts"`
}
type Fault struct {
	Code   string
	Status int
}

func (e *Fault) Error() string { return e.Code }
func fail(code string) error   { return &Fault{code, 400} }
func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func Wallet(id string) string   { return "player:" + id }
func Treasury(id string) string { return "treasury:" + id }
func clamp(x, lo, hi int) int   { return min(hi, max(lo, x)) }
func (w *World) Region(id string) *Region {
	for i := range w.Regions {
		if w.Regions[i].ID == id {
			return &w.Regions[i]
		}
	}
	return nil
}
func (w *World) AddFeed(region, actor, kind, text string, now int64) {
	w.Feed = append(w.Feed, Feed{ID(), region, actor, kind, text, now})
	if len(w.Feed) > 300 {
		w.Feed = w.Feed[len(w.Feed)-300:]
	}
}
func (w *World) Move(from, to string, amount int64, kind string, now int64) error {
	if amount <= 0 || amount > 1_000_000_000 || from == to {
		return fail("invalid_amount")
	}
	if from != "mint" && w.Wallets[from] < amount {
		return fail("insufficient_funds")
	}
	w.Wallets[from] -= amount
	w.Wallets[to] += amount
	w.Ledger = append(w.Ledger, Entry{ID(), from, to, amount, kind, now})
	return nil
}
func NewWorld(now time.Time, tickSeconds int64) *World {
	w := &World{Schema: 1, Day: 14, LastTick: now.Unix() / tickSeconds,
		Players: map[string]*Player{}, Wallets: map[string]int64{}, Orders: map[string]*Order{},
		Projects: map[string]*Project{}, Elections: map[string]*Election{}, Receipts: map[string]map[string]Receipt{}, Ledger: []Entry{}, Feed: []Feed{},
		Regions: []Region{
			{ID: "nusantara", Name: "Nusantara", Type: "nation"},
			{ID: "arunika", Name: "Arunika", Type: "province", ParentID: "nusantara"},
			{ID: "tirta", Name: "Tirta Kencana", Type: "regency", ParentID: "arunika"},
			{ID: "cendana", Name: "Cendana", Type: "district", ParentID: "tirta"},
			{ID: "pesisir", Name: "Pesisir Timur", Type: "district", ParentID: "tirta"},
			{ID: "sumberjati", Name: "Sumberjati", Type: "village", ParentID: "cendana", Population: 2400, Infrastructure: 64, Happiness: 76, Weather: 86, Specialty: "agriculture"},
			{ID: "wonorejo", Name: "Wonorejo", Type: "village", ParentID: "cendana", Population: 1860, Infrastructure: 58, Happiness: 70, Weather: 82, Specialty: "craft"},
			{ID: "karangwangi", Name: "Karangwangi", Type: "village", ParentID: "pesisir", Population: 2120, Infrastructure: 71, Happiness: 81, Weather: 90, Specialty: "fishing"},
			{ID: "bandarharja", Name: "Bandarharja", Type: "urban", ParentID: "pesisir", Population: 3250, Infrastructure: 78, Happiness: 73, Weather: 84, Specialty: "trade"},
		},
	}
	for _, r := range w.Regions {
		if r.Type != "village" && r.Type != "urban" {
			continue
		}
		_ = w.Move("mint", Treasury(r.ID), 25000, "world_seed", now.Unix())
		_ = w.Move("mint", "npc:"+r.ID, 40000, "world_seed", now.Unix())
		for i, item := range []string{"rice", "wood", "fish"} {
			id := "npc-" + r.ID + "-" + item
			w.Orders[id] = &Order{id, "npc:" + r.ID, r.ID, item, 80, int64(28 + i*12), true}
		}
		projectID := "project-" + r.ID
		w.Projects[projectID] = &Project{ID: projectID, RegionID: r.ID, Kind: "irrigation", AuthorID: "council", Cost: 2400, Status: "discussion", Votes: map[string]bool{}, NPCSupport: 72}
		if r.Type == "village" {
			w.Elections[r.ID] = &Election{ID: "election-" + r.ID, RegionID: r.ID, EndDay: 24, Votes: map[string]string{}, Candidates: []Candidate{{"npc-sari", "Sari Wulandari", "agriculture", 12}, {"npc-bima", "Bima Santosa", "trade", 9}}}
		}
		w.AddFeed(r.ID, "council", "welcome", "", now.Unix())
	}
	return w
}
func (w *World) Join(id, name, region string, now time.Time) (*Player, error) {
	if p := w.Players[id]; p != nil {
		return p, nil
	}
	r := w.Region(region)
	if r == nil || (r.Type != "village" && r.Type != "urban") {
		return nil, fail("invalid_region")
	}
	p := &Player{ID: id, Name: name, RegionID: region, Energy: 100, Skills: map[string]int{"agriculture": 1, "trade": 1, "civic": 1}, Inventory: map[string]int{"rice": 8, "wood": 3}, JoinedDay: w.Day, LastEnergyAt: now.Unix(), CreatedAt: now.Unix()}
	w.Players[id] = p
	if err := w.Move("mint", Wallet(id), 1250, "welcome_grant", now.Unix()); err != nil {
		return nil, err
	}
	w.AddFeed(region, name, "joined", "", now.Unix())
	return p, nil
}
func (w *World) Validate() error {
	var total int64
	for id, b := range w.Wallets {
		if id != "mint" && b < 0 {
			return fmt.Errorf("negative wallet %s", id)
		}
		total += b
	}
	if total != 0 {
		return fmt.Errorf("unbalanced currency: %d", total)
	}
	for _, p := range w.Players {
		if p.Energy < 0 || p.Energy > 100 {
			return fmt.Errorf("invalid energy")
		}
		for _, q := range p.Inventory {
			if q < 0 {
				return fmt.Errorf("negative inventory")
			}
		}
	}
	for _, o := range w.Orders {
		if o.Quantity < 0 || o.Price <= 0 {
			return fmt.Errorf("invalid escrow")
		}
	}
	return nil
}
