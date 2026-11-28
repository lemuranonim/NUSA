package game

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type Store interface {
	Read(context.Context) (*World, error)
	Update(context.Context, func(*World) error) error
}
type Engine struct {
	Store       Store
	TickSeconds int64
	Now         func() time.Time
}
type Action struct {
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
	Text     string `json:"text"`
}

var ProjectCosts = map[string]int64{"irrigation": 2400, "market": 3600, "garden": 1800}

func (e *Engine) Join(ctx context.Context, id, name, region string) error {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) < 3 || utf8.RuneCountInString(name) > 32 {
		return fail("invalid_name")
	}
	return e.Store.Update(ctx, func(w *World) error { _, err := w.Join(id, name, region, e.Now()); return err })
}
func (e *Engine) Act(ctx context.Context, id, key string, a Action) error {
	if len(key) < 8 || len(key) > 128 {
		return fail("idempotency_required")
	}
	b, _ := json.Marshal(a)
	sum := sha256.Sum256(b)
	fingerprint := hex.EncodeToString(sum[:])
	return e.Store.Update(ctx, func(w *World) error {
		p := w.Players[id]
		if p == nil {
			return &Fault{"unauthorized", 401}
		}
		if receipt, ok := w.Receipts[id][key]; ok {
			if receipt.Fingerprint != fingerprint {
				return &Fault{"idempotency_conflict", 409}
			}
			return nil
		}
		now := e.Now().Unix()
		regenerate(p, now)
		if err := execute(w, p, a, now); err != nil {
			return err
		}
		if w.Receipts[id] == nil {
			w.Receipts[id] = map[string]Receipt{}
		}
		// Receipts are kept for this prototype's full lifetime: eviction can replay money actions.
		w.Receipts[id][key] = Receipt{fingerprint, a.Kind}
		return nil
	})
}
func regenerate(p *Player, now int64) {
	elapsed := (now - p.LastEnergyAt) / 60
	if elapsed > 0 {
		p.Energy = min(100, p.Energy+int(min(elapsed, 100))*5)
		p.LastEnergyAt += elapsed * 60
	}
}
func spendEnergy(p *Player, n int) error {
	if p.Energy < n {
		return fail("insufficient_energy")
	}
	p.Energy -= n
	return nil
}
func execute(w *World, p *Player, a Action, now int64) error {
	r := w.Region(p.RegionID)
	switch a.Kind {
	case "harvest":
		if err := spendEnergy(p, 20); err != nil {
			return err
		}
		yield := max(3, 6+r.Infrastructure/25+p.Skills["agriculture"]/5)
		p.Inventory["rice"] += yield
		p.XP += 15
		p.Skills["agriculture"]++
		w.AddFeed(p.RegionID, p.Name, "harvest", "", now)
	case "work":
		if err := spendEnergy(p, 25); err != nil {
			return err
		}
		if err := w.Move("npc:"+p.RegionID, Wallet(p.ID), 120+int64(p.Skills["trade"]*2), "wage", now); err != nil {
			return err
		}
		p.XP += 12
		p.Skills["trade"]++
	case "learn":
		if err := spendEnergy(p, 10); err != nil {
			return err
		}
		if err := w.Move(Wallet(p.ID), "sink", 45, "education", now); err != nil {
			return err
		}
		p.Skills["agriculture"] += 2
		p.XP += 20
	case "volunteer":
		if err := spendEnergy(p, 15); err != nil {
			return err
		}
		p.Reputation += 3
		p.XP += 10
		p.Skills["civic"]++
		r.Happiness = min(100, r.Happiness+1)
		w.AddFeed(p.RegionID, p.Name, "volunteer", "", now)
	case "list":
		if a.Quantity < 1 || a.Quantity > 1000 || a.Price < 1 || a.Price > 10000 || !validItem(a.Item) {
			return fail("invalid_order")
		}
		if p.Inventory[a.Item] < a.Quantity {
			return fail("insufficient_items")
		}
		p.Inventory[a.Item] -= a.Quantity
		id := ID()
		w.Orders[id] = &Order{id, p.ID, p.RegionID, a.Item, a.Quantity, a.Price, false}
	case "buy":
		o := w.Orders[a.Target]
		if o == nil || o.Quantity < a.Quantity || a.Quantity < 1 || a.Quantity > 1000 {
			return fail("order_unavailable")
		}
		if o.RegionID != p.RegionID {
			return fail("wrong_region")
		}
		if o.SellerID == p.ID {
			return fail("own_order")
		}
		cost := o.Price * int64(a.Quantity)
		tax := (cost*2 + 99) / 100
		if w.Wallets[Wallet(p.ID)] < cost+tax {
			return fail("insufficient_funds")
		}
		to := Wallet(o.SellerID)
		if o.NPC {
			to = o.SellerID
		}
		if err := w.Move(Wallet(p.ID), to, cost, "market_trade", now); err != nil {
			return err
		}
		if err := w.Move(Wallet(p.ID), Treasury(p.RegionID), tax, "market_tax", now); err != nil {
			return err
		}
		o.Quantity -= a.Quantity
		p.Inventory[o.Item] += a.Quantity
		p.XP += 2
	case "cancel":
		o := w.Orders[a.Target]
		if o == nil || o.SellerID != p.ID || o.NPC {
			return fail("forbidden")
		}
		p.Inventory[o.Item] += o.Quantity
		delete(w.Orders, a.Target)
	case "post":
		text := strings.TrimSpace(a.Text)
		if utf8.RuneCountInString(text) < 1 || utf8.RuneCountInString(text) > 280 {
			return fail("invalid_message")
		}
		if p.LastPostAt > 0 && now-p.LastPostAt < 10 {
			return &Fault{"rate_limited", 429}
		}
		p.LastPostAt = now
		w.AddFeed(p.RegionID, p.Name, "post", text, now)
	case "cooperative":
		if p.Cooperative {
			return fail("already_joined")
		}
		if err := w.Move(Wallet(p.ID), "cooperative:"+p.RegionID, 100, "membership", now); err != nil {
			return err
		}
		p.Cooperative = true
		p.Reputation += 2
		w.AddFeed(p.RegionID, p.Name, "cooperative", "", now)
	case "propose":
		cost, ok := ProjectCosts[a.Target]
		if !ok {
			return fail("invalid_project")
		}
		for _, project := range w.Projects {
			if project.RegionID == p.RegionID && project.Kind == a.Target && project.Status != "completed" {
				return fail("project_exists")
			}
		}
		id := ID()
		support := 55 + (100-r.Infrastructure)/2
		w.Projects[id] = &Project{ID: id, RegionID: p.RegionID, AuthorID: p.ID, Kind: a.Target, Cost: cost, Status: "discussion", Votes: map[string]bool{}, NPCSupport: support}
		w.AddFeed(p.RegionID, p.Name, "proposal", "", now)
	case "vote_project":
		project := w.Projects[a.Target]
		if project == nil || project.RegionID != p.RegionID || project.Status != "discussion" {
			return fail("invalid_project")
		}
		if w.Day-p.JoinedDay < 1 {
			return fail("residency_required")
		}
		if project.Votes[p.ID] {
			return fail("already_voted")
		}
		project.Votes[p.ID] = true
	case "run":
		election := w.Elections[p.RegionID]
		if election == nil || election.Winner != "" || w.Day >= election.EndDay {
			return fail("election_closed")
		}
		if p.Reputation < 15 || w.Day-p.JoinedDay < 2 {
			return fail("candidate_ineligible")
		}
		for _, c := range election.Candidates {
			if c.ID == p.ID {
				return fail("already_joined")
			}
		}
		if a.Target != "agriculture" && a.Target != "trade" {
			return fail("invalid_program")
		}
		election.Candidates = append(election.Candidates, Candidate{p.ID, p.Name, a.Target, min(18, p.Reputation/3)})
	case "vote_election":
		election := w.Elections[p.RegionID]
		if election == nil || election.Winner != "" || w.Day >= election.EndDay {
			return fail("election_closed")
		}
		if w.Day-p.JoinedDay < 1 {
			return fail("residency_required")
		}
		if election.Votes[p.ID] != "" {
			return fail("already_voted")
		}
		found := false
		for _, c := range election.Candidates {
			if c.ID == a.Target {
				found = true
			}
		}
		if !found {
			return fail("invalid_candidate")
		}
		election.Votes[p.ID] = a.Target
	default:
		return fail("unknown_action")
	}
	return nil
}
func validItem(item string) bool { return item == "rice" || item == "wood" || item == "fish" }
func (e *Engine) Tick(ctx context.Context) error {
	current, err := e.Store.Read(ctx)
	if err != nil {
		return err
	}
	if current.LastTick >= e.Now().Unix()/e.TickSeconds {
		return nil
	}
	return e.Store.Update(ctx, func(w *World) error {
		target := e.Now().Unix() / e.TickSeconds
		for n := 0; w.LastTick < target && n < 96; n++ {
			w.LastTick++
			w.Day++
			at := w.LastTick * e.TickSeconds
			for _, p := range w.Players {
				regenerate(p, at)
			}
			for i := range w.Regions {
				r := &w.Regions[i]
				if r.Type != "village" && r.Type != "urban" {
					continue
				}
				r.Weather = clamp(80+int(14*math.Sin(float64(w.Day+i)*0.8)), 55, 100)
				if w.Wallets["npc:"+r.ID] < 30000 {
					if err := w.Move("mint", "npc:"+r.ID, 1000, "npc_activity", at); err != nil {
						return err
					}
				}
				for _, o := range w.Orders {
					if !o.NPC || o.RegionID != r.ID {
						continue
					}
					production := r.Infrastructure * r.Weather / 500
					demand := r.Population / 200
					o.Quantity = clamp(o.Quantity+production-demand, 0, 150)
					o.Price = int64(clamp(28+(90-o.Quantity)/5, 15, 65))
					if o.Item == "wood" {
						o.Price += 12
					}
					if o.Item == "fish" {
						o.Price += 24
					}
				}
				if w.Day%4 == 0 {
					r.Happiness = clamp(r.Happiness+(r.Infrastructure-60)/20, 20, 100)
				}
			}
			projectIDs := make([]string, 0, len(w.Projects))
			for id := range w.Projects {
				projectIDs = append(projectIDs, id)
			}
			sort.Strings(projectIDs)
			for _, id := range projectIDs {
				project := w.Projects[id]
				if project.Status == "discussion" && len(project.Votes) >= 1 && project.NPCSupport >= 55 && w.Wallets[Treasury(project.RegionID)] >= project.Cost {
					if err := w.Move(Treasury(project.RegionID), "contractor:"+project.RegionID, project.Cost, "public_project", at); err != nil {
						return err
					}
					project.Status = "building"
					project.StartedDay = w.Day
					w.AddFeed(project.RegionID, "council", "project_funded", project.Kind, at)
				} else if project.Status == "building" && w.Day-project.StartedDay >= 3 {
					project.Status = "completed"
					project.CompletedDay = w.Day
					r := w.Region(project.RegionID)
					r.Infrastructure = min(100, r.Infrastructure+8)
					r.Happiness = min(100, r.Happiness+5)
					w.AddFeed(project.RegionID, "council", "project_completed", project.Kind, at)
				}
			}
			for _, election := range w.Elections {
				if election.Winner != "" || w.Day < election.EndDay {
					continue
				}
				best := -1
				for _, c := range election.Candidates {
					count := c.NPCVotes
					for _, vote := range election.Votes {
						if vote == c.ID {
							count++
						}
					}
					if count > best {
						best = count
						election.Winner = c.ID
					}
				}
				w.AddFeed(election.RegionID, "council", "election_result", election.Winner, at)
			}
		}
		return nil
	})
}
