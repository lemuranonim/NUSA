package game

import (
	"sort"
	"time"
)

func View(w *World, id string, tickSeconds int64, now time.Time, mode string) map[string]any {
	regions := []map[string]any{}
	for _, r := range w.Regions {
		regions = append(regions, map[string]any{"id": r.ID, "name": r.Name, "type": r.Type, "parentId": r.ParentID, "population": r.Population, "infrastructure": r.Infrastructure, "happiness": r.Happiness, "weather": r.Weather, "specialty": r.Specialty, "treasury": w.Wallets[Treasury(r.ID)]})
	}
	result := map[string]any{"day": w.Day, "lastTick": w.LastTick, "tickSeconds": tickSeconds, "nextTickAt": (w.LastTick + 1) * tickSeconds, "regions": regions, "me": nil, "mode": mode, "serverTime": now.Unix()}
	p := w.Players[id]
	if p == nil {
		return result
	}
	regenerate(p, now.Unix())
	result["me"] = map[string]any{"id": p.ID, "name": p.Name, "regionId": p.RegionID, "energy": p.Energy, "xp": p.XP, "level": 1 + p.XP/100, "reputation": p.Reputation, "skills": p.Skills, "inventory": p.Inventory, "balance": w.Wallets[Wallet(id)], "joinedDay": p.JoinedDay, "cooperative": p.Cooperative}
	orders := []map[string]any{}
	for _, o := range w.Orders {
		if o.RegionID != p.RegionID || o.Quantity == 0 {
			continue
		}
		seller := "npc"
		if !o.NPC {
			seller = w.Players[o.SellerID].Name
		}
		orders = append(orders, map[string]any{"id": o.ID, "seller": seller, "item": o.Item, "quantity": o.Quantity, "price": o.Price, "npc": o.NPC, "own": o.SellerID == id})
	}
	sort.Slice(orders, func(i, j int) bool {
		a, b := orders[i], orders[j]
		if a["item"] == b["item"] {
			return a["price"].(int64) < b["price"].(int64)
		}
		return a["item"].(string) < b["item"].(string)
	})
	result["orders"] = orders
	projects := []map[string]any{}
	for _, pjt := range w.Projects {
		if pjt.RegionID != p.RegionID {
			continue
		}
		projects = append(projects, map[string]any{"id": pjt.ID, "kind": pjt.Kind, "cost": pjt.Cost, "status": pjt.Status, "votes": len(pjt.Votes), "voted": pjt.Votes[id], "npcSupport": pjt.NPCSupport, "progress": clamp((w.Day-pjt.StartedDay)*100/3, 0, 100)})
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i]["id"].(string) < projects[j]["id"].(string) })
	result["projects"] = projects
	feed := []Feed{}
	for i := len(w.Feed) - 1; i >= 0 && len(feed) < 30; i-- {
		if w.Feed[i].RegionID == p.RegionID {
			feed = append(feed, w.Feed[i])
		}
	}
	result["feed"] = feed
	ledger := []Entry{}
	for i := len(w.Ledger) - 1; i >= 0 && len(ledger) < 12; i-- {
		entry := w.Ledger[i]
		if entry.From == Wallet(id) || entry.To == Wallet(id) {
			ledger = append(ledger, entry)
		}
	}
	result["ledger"] = ledger
	election := w.Elections[p.RegionID]
	if election != nil {
		candidates := []map[string]any{}
		for _, c := range election.Candidates {
			votes := 0
			for _, v := range election.Votes {
				if v == c.ID {
					votes++
				}
			}
			candidates = append(candidates, map[string]any{"id": c.ID, "name": c.Name, "program": c.Program, "npcVotes": c.NPCVotes, "playerVotes": votes})
		}
		result["election"] = map[string]any{"id": election.ID, "endDay": election.EndDay, "candidates": candidates, "voted": election.Votes[id] != "", "votedFor": election.Votes[id], "winner": election.Winner}
	}
	var supply int64
	for wallet, b := range w.Wallets {
		if wallet != "mint" && wallet != "sink" {
			supply += b
		}
	}
	result["economy"] = map[string]any{"supply": supply, "sunk": w.Wallets["sink"], "minted": -w.Wallets["mint"], "transactions": len(w.Ledger)}
	members := 0
	for _, other := range w.Players {
		if other.RegionID == p.RegionID && other.Cooperative {
			members++
		}
	}
	result["cooperative"] = map[string]any{"members": members, "balance": w.Wallets["cooperative:"+p.RegionID]}
	return result
}
