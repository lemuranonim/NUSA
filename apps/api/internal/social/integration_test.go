package social

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"nusa/api/internal/economy"
	"nusa/api/internal/governance"
	"nusa/api/internal/world/domain"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPostgresSocialRelationshipsBlocksAndPrivacy(t *testing.T) {
	f := setup(t)
	a, b, c := f.player(t, "Arga"), f.player(t, "Bima"), f.player(t, "Citra")
	for _, p := range [][2]string{{a, b}, {a, b}, {b, a}} {
		_, err := f.s.Follow(bg, p[0], "follow-"+p[1], p[1], true, f.at)
		must(t, err)
	}
	if f.n(t, "SELECT count(*) FROM social.relationships WHERE kind='follow'") != 2 {
		t.Fatal("SOC-001 duplicate follows")
	}
	var request string
	for i := 0; i < 5; i++ {
		raw, err := f.s.FriendRequest(bg, a, fmt.Sprintf("friend-%d", i), b, f.at)
		must(t, err)
		got := value(t, raw, "id")
		if request != "" && request != got {
			t.Fatal("SOC-002 duplicate requests")
		}
		request = got
	}
	_, err := f.s.AcceptFriend(bg, c, "not-target", request, f.at)
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("friend request BOLA", err)
	}
	_, err = f.s.AcceptFriend(bg, b, "accept", request, f.at)
	must(t, err)
	raw, err := f.s.OpenDM(bg, a, "conversation", b, f.at)
	must(t, err)
	sid := value(t, raw, "space_id")
	message, err := f.s.Send(bg, a, "hello", sid, "Halo Bima, mari berkolaborasi.", "id-ID", f.at)
	must(t, err)
	mid := value(t, message, "id")
	if _, err = f.s.Messages(bg, c, sid, 0); !errors.Is(err, ErrForbidden) {
		t.Fatal("SOC-011 private chat leaked")
	}
	_, err = f.s.Translate(bg, a, "author-translation", mid, "en-US", "Hello Bima, let us collaborate.", f.at)
	must(t, err)
	translated, err := f.s.Translate(bg, b, "request-translation", mid, "en-US", "", f.at)
	must(t, err)
	if value(t, translated, "original") != "Halo Bima, mari berkolaborasi." || value(t, translated, "status") != "author_translation" {
		t.Fatal("SOC-017 original changed")
	}
	_, err = f.s.Block(bg, b, "block", a, true, f.at)
	must(t, err)
	if _, err = f.s.Send(bg, a, "blocked", sid, "halo", "id-ID", f.at); !errors.Is(err, ErrForbidden) {
		t.Fatal("SOC-003 block bypass")
	}
	if _, err = f.s.Messages(bg, a, sid, 0); !errors.Is(err, ErrForbidden) {
		t.Fatal("blocked DM readable")
	}
	f.integrity(t)
}

func TestPostgresSocialResidencyAndNeighborhoodScope(t *testing.T) {
	f := setup(t)
	a := f.player(t, "resident")
	b, c := f.player(t, "neighbor-b"), f.player(t, "neighbor-c")
	org := f.org(t, a, b, c)
	_, err := f.s.Move(bg, a, "too-soon", f.region, id(f.region+":RT002"), f.at)
	if !errors.Is(err, ErrState) {
		t.Fatal("cooldown bypass")
	}
	_, err = f.s.Move(bg, a, "wrong-region", f.region, id(f.other+":RT001"), f.at.Add(25*time.Hour))
	if !errors.Is(err, ErrInvalid) {
		t.Fatal("SOC-005 wrong RT")
	}
	_, err = f.s.Move(bg, a, "move", f.other, "", f.at.Add(25*time.Hour))
	must(t, err)
	if f.n(t, "SELECT count(*) FROM social.residencies WHERE actor_id=$1 AND ended_at IS NULL", a) != 1 || f.n(t, "SELECT count(*) FROM social.residencies WHERE actor_id=$1", a) != 2 {
		t.Fatal("SOC-004 residence history")
	}
	var cache string
	must(t, f.r.Pool.QueryRow(bg, "SELECT region_id::text FROM economy.actors WHERE id=$1", a).Scan(&cache))
	if cache != f.other {
		t.Fatal("residence cache drift")
	}
	if _, err = f.s.Send(bg, a, "old-room", id(id(f.region+":RT001")+":feed"), "old room", "en-US", f.at.Add(25*time.Hour)); !errors.Is(err, ErrForbidden) {
		t.Fatal("old RT access retained")
	}
	if f.n(t, "SELECT count(*) FROM governance.residencies WHERE actor_id=$1", a) != 2 {
		t.Fatal("electoral history not synchronized")
	}
	if f.n(t, "SELECT count(*) FROM social.organization_memberships WHERE member_actor_id=$1 AND status='active'", a) != 0 {
		t.Fatal("local membership survived move to a different region")
	}
	if _, err = f.s.Messages(bg, a, id(org+":chat"), 0); !errors.Is(err, ErrForbidden) {
		t.Fatal("old local organization room retained after move")
	}
	f.integrity(t)
}

func (f fixture) decision(t *testing.T, a, b, c, org string, r DecisionRequest, key string) string {
	t.Helper()
	raw, err := f.s.Decision(bg, a, key, org, r, f.at)
	must(t, err)
	did := value(t, raw, "id")
	_, err = f.s.VoteDecision(bg, a, key+"-vote-a", did, true, f.at.Add(time.Second))
	must(t, err)
	_, err = f.s.VoteDecision(bg, b, key+"-vote-b", did, true, f.at.Add(time.Second))
	must(t, err)
	return did
}
func TestPostgresSocialOrganizationMandatesAndCooperative(t *testing.T) {
	f := setup(t)
	a, b, c, d := f.player(t, "chair"), f.player(t, "treasurer"), f.player(t, "member"), f.player(t, "outsider")
	org := f.org(t, a, b, c)
	if f.n(t, "SELECT count(*) FROM social.organizations WHERE id=$1 AND status='active'", org) != 1 {
		t.Fatal("SOC-006 activation")
	}
	raw, err := f.s.OrganizationView(bg, d, org, f.at)
	must(t, err)
	if raw["member"] != false || raw["cash_minor"] != nil {
		t.Fatal("treasury leaked")
	}
	did := f.decision(t, a, b, c, org, DecisionRequest{Kind: "APPOINT", Parameters: DecisionParams{Member: b, Role: "treasurer"}}, "appoint")
	_, err = f.s.Execute(bg, c, "execute-appoint", did, f.at.Add(2*time.Second))
	must(t, err)
	_, err = f.s.Deposit(bg, a, "capital", org, "", "", 500, f.at)
	must(t, err)
	_, err = f.s.Execute(bg, b, "without-mandate", id("nonexistent"), f.at)
	if err == nil {
		t.Fatal("SOC-007 treasury without mandate")
	}
	var orgActor string
	must(t, f.r.Pool.QueryRow(bg, "SELECT economic_actor_id::text FROM social.organizations WHERE id=$1", org).Scan(&orgActor))
	_, err = f.s.Economy.Capital(bg, b, "bypass-economy", economy.TransferRequest{From: orgActor, To: b, Amount: 100})
	if !errors.Is(err, economy.ErrForbidden) {
		t.Fatal("SOC-007 direct economy bypass", err)
	}
	did = f.decision(t, a, b, c, org, DecisionRequest{Kind: "SPEND", Parameters: DecisionParams{Payee: d, Amount: 100}}, "pay")
	_, err = f.s.Execute(bg, a, "chair-cannot-pay", did, f.at.Add(2*time.Second))
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("chair paying")
	}
	_, err = f.s.Execute(bg, b, "pay-once", did, f.at.Add(2*time.Second))
	must(t, err)
	journals := f.n(t, "SELECT count(*) FROM economy.journals")
	_, err = f.s.Execute(bg, b, "pay-retry", did, f.at.Add(3*time.Second))
	must(t, err)
	if f.n(t, "SELECT count(*) FROM economy.journals") != journals {
		t.Fatal("duplicate mandate payment")
	}
	did = f.decision(t, a, b, c, org, DecisionRequest{Kind: "MARKET_ORDER", Parameters: DecisionParams{Side: "buy", Commodity: "FOOD", Region: f.region, Price: 30, Quantity: 3}}, "buy-food")
	_, err = f.s.Execute(bg, b, "execute-market", did, f.at.Add(2*time.Second))
	must(t, err)
	if f.n(t, "SELECT quantity FROM economy.inventory_balances WHERE actor_id=$1 AND commodity='FOOD' AND bucket='available'", orgActor) != 3 {
		t.Fatal("cooperative actual stock")
	}
	v, err := f.s.OrganizationView(bg, a, org, f.at)
	must(t, err)
	if v["ledger"] == nil || v["warehouse"] == nil {
		t.Fatal("cooperative financial report")
	}
	did = f.decision(t, a, b, c, org, DecisionRequest{Kind: "GOVERNANCE_PROPOSAL", Parameters: DecisionParams{Template: "MARKET_FACILITY"}}, "community-proposal")
	_, err = f.s.Execute(bg, c, "forward-proposal", did, f.at.Add(2*time.Second))
	must(t, err)
	var proposal string
	must(t, f.r.Pool.QueryRow(bg, "SELECT id::text FROM governance.proposals WHERE source_organization_id=$1", org).Scan(&proposal))
	must(t, f.s.Governance.Run(bg, f.at.Add(33*time.Second)))
	var project string
	must(t, f.r.Pool.QueryRow(bg, "SELECT id::text FROM governance.projects WHERE proposal_id=$1", proposal).Scan(&project))
	_, err = f.s.Governance.AuthorizeProject(bg, a, "organization-is-not-government", project, f.at.Add(34*time.Second))
	if err == nil {
		t.Fatal("SOC-018 organization bypass")
	}
	var supplier string
	must(t, f.r.Pool.QueryRow(bg, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.recipe='LUMBER' LIMIT 1", f.region).Scan(&supplier))
	f.exec(t, "UPDATE economy.actors SET owner_id=$2 WHERE id=$1", supplier, b)
	_, err = f.s.Governance.Bid(bg, b, "member-conflict", project, governance.BidRequest{Business: supplier, Commodity: "LUMBER", Price: 1}, f.at.Add(34*time.Second))
	if !errors.Is(err, governance.ErrForbidden) {
		t.Fatal("organization member procurement conflict", err)
	}
	var route string
	var version int64
	must(t, f.r.Pool.QueryRow(bg, "SELECT id::text,version FROM economy.routes WHERE source_id=$1 ORDER BY id LIMIT 1", f.region).Scan(&route, &version))
	did = f.decision(t, a, b, c, org, DecisionRequest{Kind: "SHIPMENT", Parameters: DecisionParams{Route: route, RouteVersion: version, Commodity: "FOOD", Quantity: 1}}, "coop-shipping")
	_, err = f.s.Execute(bg, b, "ship", did, f.at.Add(34*time.Second))
	must(t, err)
	must(t, f.s.Economy.CompleteDue(bg, f.at.Add(4000*time.Second)))
	if f.n(t, "SELECT count(*) FROM economy.shipments WHERE actor_id=$1 AND status='delivered'", orgActor) != 1 {
		t.Fatal("cooperative shipment not delivered")
	}
	f.integrity(t)
}

func TestPostgresSocialVerifiedGoodsAndOrganizationObligation(t *testing.T) {
	f := setup(t)
	a, b, c := f.player(t, "chair"), f.player(t, "volunteer"), f.player(t, "member")
	org := f.org(t, a, b, c)
	for _, item := range []struct {
		code string
		q    int64
	}{{"LUMBER", 2}, {"TOOLS", 1}} {
		_, err := f.s.Economy.PlaceOrder(bg, a, "buy-"+item.code, economy.OrderRequest{Actor: a, Region: f.region, Commodity: item.code, Side: "buy", Price: 100, Quantity: item.q, IOC: true}, f.at)
		must(t, err)
	}
	raw, err := f.s.CreateEvent(bg, a, "work-party", EventRequest{Organization: org, Template: "GOTONG_ROYONG", Title: "Gotong Royong Koperasi", Starts: f.at.Add(30 * time.Second).Format(time.RFC3339), Capacity: 10}, f.at)
	must(t, err)
	eid := value(t, raw, "id")
	for _, person := range []string{a, b} {
		_, err = f.s.Register(bg, person, "register", eid, f.at)
		must(t, err)
	}
	must(t, f.s.Run(bg, f.at.Add(30*time.Second)))
	_, err = f.s.Contribute(bg, a, "funds", eid, ContributionRequest{Kind: "currency", Amount: 100}, f.at.Add(31*time.Second))
	must(t, err)
	for _, item := range []struct {
		code string
		q    int64
	}{{"LUMBER", 2}, {"TOOLS", 1}} {
		_, err = f.s.Contribute(bg, a, "supply-"+item.code, eid, ContributionRequest{Kind: "commodity", Commodity: item.code, Quantity: item.q}, f.at.Add(31*time.Second))
		must(t, err)
	}
	for _, person := range []string{a, b} {
		_, err = f.s.Contribute(bg, person, "labor", eid, ContributionRequest{Kind: "labor"}, f.at.Add(31*time.Second))
		must(t, err)
	}
	before := f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region)
	must(t, f.s.Run(bg, f.at.Add(152*time.Second)))
	journals := f.n(t, "SELECT count(*) FROM economy.journals")
	must(t, f.s.Run(bg, f.at.Add(153*time.Second)))
	if f.n(t, "SELECT public_services FROM world.region_states WHERE region_id=$1", f.region) != before+1 || f.n(t, "SELECT count(*) FROM economy.journals") != journals {
		t.Fatal("event benefits/payments duplicated")
	}
	if f.n(t, "SELECT count(*) FROM social.contributions WHERE kind='commodity' AND inventory_movement_id IS NOT NULL") != 2 {
		t.Fatal("SOC-005 missing inventory proof")
	}
	if f.n(t, "SELECT score FROM social.reputation_scores WHERE actor_id=$1 AND dimension='social_trust'", b) != 51 {
		t.Fatal("organization obligation not credited")
	}
	raw, err = f.s.Send(bg, a, "immutable-original", id(org+":chat"), "Original community message", "en-US", f.at)
	must(t, err)
	_, err = f.r.Pool.Exec(bg, "UPDATE social.messages SET body='tamper' WHERE id=$1", value(t, raw, "id"))
	if err == nil {
		t.Fatal("message original must be immutable")
	}
	f.integrity(t)
}

func (f fixture) meeting(t *testing.T, a string) string {
	t.Helper()
	raw, err := f.s.CreateEvent(bg, a, "meeting", EventRequest{Template: "COMMUNITY_MEETING", Title: "Musyawarah lingkungan", Neighborhood: id(f.region + ":RT001"), Starts: f.at.Add(30 * time.Second).Format(time.RFC3339), Capacity: 10}, f.at)
	must(t, err)
	return value(t, raw, "id")
}
func TestPostgresSocialEventsContributionsAndReputationOnce(t *testing.T) {
	f := setup(t)
	a, b := f.player(t, "volunteer-a"), f.player(t, "volunteer-b")
	eid := f.meeting(t, a)
	for _, a := range []string{a, b} {
		_, err := f.s.Register(bg, a, "register", eid, f.at)
		must(t, err)
	}
	must(t, f.s.Run(bg, f.at.Add(30*time.Second)))
	for _, a := range []string{a, b} {
		_, err := f.s.Contribute(bg, a, "labor", eid, ContributionRequest{Kind: "labor"}, f.at.Add(31*time.Second))
		must(t, err)
	}
	if f.n(t, "SELECT score FROM social.reputation_scores WHERE actor_id=$1 AND dimension='civic_contribution'", a) != 50 {
		t.Fatal("premature reputation")
	}
	must(t, f.s.Run(bg, f.at.Add(152*time.Second)))
	must(t, f.s.Run(bg, f.at.Add(153*time.Second)))
	if f.n(t, "SELECT count(*) FROM social.community_events WHERE status='completed'") != 1 || f.n(t, "SELECT count(*) FROM social.reputation_events") != 2 {
		t.Fatal("SOC-009 reward duplicate")
	}
	must(t, f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		return f.s.reward(bg, tx, a, "civic_contribution", "community_event", eid, a, 2, f.at.Add(153*time.Second))
	}))
	if f.n(t, "SELECT score FROM social.reputation_scores WHERE actor_id=$1 AND dimension='civic_contribution'", a) != 52 {
		t.Fatal("SOC-016 duplicate source")
	}
	f.integrity(t)
}

func TestPostgresSocialHundredContributionsAndCrashRollback(t *testing.T) {
	f := setup(t)
	a := f.player(t, "donor")
	raw, err := f.s.CreateEvent(bg, a, "fundraiser", EventRequest{Template: "TRAINING", Title: "Pelatihan tani", Starts: f.at.Add(30 * time.Second).Format(time.RFC3339), Capacity: 10}, f.at)
	must(t, err)
	eid := value(t, raw, "id")
	_, err = f.s.Register(bg, a, "register", eid, f.at)
	must(t, err)
	must(t, f.s.Run(bg, f.at.Add(30*time.Second)))
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.s.Contribute(bg, a, "same-contribution", eid, ContributionRequest{Kind: "currency", Amount: 10}, f.at.Add(31*time.Second))
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(t, err)
	}
	if f.n(t, "SELECT count(*) FROM social.contributions") != 1 {
		t.Fatal("SOC-008 duplicate contribution")
	}
	var fund string
	must(t, f.r.Pool.QueryRow(bg, "SELECT fund_actor_id::text FROM social.community_events WHERE id=$1", eid).Scan(&fund))
	before := f.n(t, "SELECT count(*) FROM economy.journals")
	injected := errors.New("crash after ledger transfer")
	err = f.s.Economy.WithWorldTransaction(bg, func(tx pgx.Tx) error {
		if _, err := f.s.Economy.SocialTransfer(bg, tx, "crash", "COMMUNITY_CONTRIBUTION", a, fund, 20); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) || f.n(t, "SELECT count(*) FROM economy.journals") != before {
		t.Fatal("SOC-015 failed transfer persisted")
	}
	must(t, f.s.Run(bg, f.at.Add(331*time.Second)))
	if f.n(t, "SELECT balance_minor FROM economy.money_accounts WHERE actor_id=$1 AND purpose='cash'", a) != 2000 {
		t.Fatal("failed event did not refund")
	}
	f.integrity(t)
}

func TestPostgresSocialModerationAndRevokedStream(t *testing.T) {
	f := setup(t)
	a, b, c, d := f.player(t, "chair"), f.player(t, "member"), f.player(t, "third"), f.player(t, "outsider")
	org := f.org(t, a, b, c)
	sid := id(org + ":chat")
	_, err := f.s.Messages(bg, d, sid, 0)
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("SOC-011 organization chat leaked")
	}
	token := strings.Repeat("b", 64)
	sum := sha256.Sum256([]byte(token))
	f.exec(t, "INSERT INTO economy.sessions VALUES($1,$2,$3)", hex.EncodeToString(sum[:]), b, f.at.Add(24*time.Hour))
	handler := &HTTP{f.s, func() time.Time { return f.at }}
	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest("GET", "/v1/social", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatal("anonymous social access", anonymous.Code)
	}
	unsafeWrite := httptest.NewRequest("POST", "/v1/social/profile", strings.NewReader(`{"bio":"changed","allow_dm":true}`))
	unsafeWrite.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
	csrfDenied := httptest.NewRecorder()
	handler.ServeHTTP(csrfDenied, unsafeWrite)
	if csrfDenied.Code != http.StatusForbidden {
		t.Fatal("social mutation without CSRF accepted", csrfDenied.Code)
	}
	reputationRequest := httptest.NewRequest("GET", "/v1/social/me/reputation", nil)
	reputationRequest.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
	reputationResponse := httptest.NewRecorder()
	handler.ServeHTTP(reputationResponse, reputationRequest)
	if reputationResponse.Code != http.StatusOK || !strings.Contains(reputationResponse.Body.String(), `"sources"`) || !strings.Contains(reputationResponse.Body.String(), `"scores"`) {
		t.Fatal("reputation HTTP contract omitted source history", reputationResponse.Body.String())
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(bg, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/v1/social/spaces/"+sid+"/stream", nil)
	must(t, err)
	req.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
	res, err := http.DefaultClient.Do(req)
	must(t, err)
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal("stream status", res.StatusCode)
	}
	scanner := bufio.NewScanner(res.Body)
	if !scanner.Scan() {
		t.Fatal("stream never opened")
	}
	_, err = f.s.Membership(bg, a, "remove", org, b, "remove", f.at.Add(time.Second))
	must(t, err)
	revoked := false
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), "access.revoked") {
			revoked = true
			break
		}
	}
	if !revoked {
		t.Fatal("SOC-012 subscription not revoked", scanner.Err())
	}
	_, err = f.s.Send(bg, b, "removed-send", sid, "leak", "en-US", f.at.Add(2*time.Second))
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("removed member sent message")
	}
	raw, err := f.s.FriendRequest(bg, a, "friend", d, f.at)
	must(t, err)
	_, err = f.s.AcceptFriend(bg, d, "accept", value(t, raw, "id"), f.at)
	must(t, err)
	raw, err = f.s.OpenDM(bg, a, "dm", d, f.at)
	must(t, err)
	dm := value(t, raw, "space_id")
	raw, err = f.s.Send(bg, a, "dm-message", dm, "private original", "en-US", f.at)
	must(t, err)
	mid := value(t, raw, "id")
	raw, err = f.s.Report(bg, d, "report", mid, "Periksa pesan ini", f.at)
	must(t, err)
	rid := value(t, raw, "id")
	f.exec(t, "INSERT INTO social.moderators VALUES($1,$2,false)", f.s.World, c)
	_, err = f.s.Messages(bg, c, dm, 0)
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("SOC-013 moderator read DM")
	}
	_, err = f.s.Review(bg, c, "unauthorized-review", rid, "hide", "review", f.at)
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("DM review bypass")
	}
	f.exec(t, "UPDATE social.moderators SET review_private=true WHERE actor_id=$1", c)
	_, err = f.s.Review(bg, c, "case-review", rid, "hide", "Reported evidence reviewed", f.at)
	must(t, err)
	if f.n(t, "SELECT count(*) FROM social.moderation_actions") != 1 {
		t.Fatal("moderation not audited")
	}
	f.exec(t, "UPDATE governance.citizens SET suspended=true WHERE actor_id=$1", c)
	if _, err = f.s.OrganizationView(bg, c, org, f.at); !errors.Is(err, ErrForbidden) {
		t.Fatal("suspended citizen retained organization treasury access")
	}
	f.exec(t, "UPDATE economy.sessions SET actor_id=$1 WHERE token_hash=$2", c, hex.EncodeToString(sum[:]))
	suspendedRequest := httptest.NewRequest("GET", "/v1/social/organizations/"+org+"/treasury", nil)
	suspendedRequest.AddCookie(&http.Cookie{Name: "nusa_economy", Value: token})
	suspendedResponse := httptest.NewRecorder()
	handler.ServeHTTP(suspendedResponse, suspendedRequest)
	if suspendedResponse.Code != http.StatusForbidden {
		t.Fatal("suspended citizen HTTP access", suspendedResponse.Code)
	}
	f.integrity(t)
}

func TestPostgresSocialContractReputationCapsAndOfflineTick(t *testing.T) {
	f := setup(t)
	a := f.player(t, "worker")
	var employer string
	must(t, f.r.Pool.QueryRow(bg, "SELECT a.id::text FROM economy.actors a JOIN economy.businesses b ON b.actor_id=a.id WHERE a.region_id=$1 AND b.npc ORDER BY a.id LIMIT 1", f.region).Scan(&employer))
	for day := 0; day < 3; day++ {
		at := f.at.Add(time.Duration(day) * 25 * time.Hour)
		_, err := f.s.Economy.StartWork(bg, a, fmt.Sprintf("work-%d", day), employer, at)
		must(t, err)
		must(t, f.s.Economy.CompleteDue(bg, at.Add(301*time.Second)))
	}
	// All three jobs finished while the social worker was offline. Catch-up
	// must apply partner caps in completion order rather than UUID order.
	must(t, f.s.Run(bg, f.at.Add(51*time.Hour)))
	if f.n(t, "SELECT score FROM social.reputation_scores WHERE actor_id=$1 AND dimension='economic_reliability'", a) != 52 {
		t.Fatal("SOC-010 pair farming cap")
	}
	if f.n(t, "SELECT count(*) FROM social.reputation_events") != 3 {
		t.Fatal("source proofs missing")
	}
	f.r.TickHook = func(ctx context.Context, tx pgx.Tx, next *domain.Snapshot) error {
		if err := f.s.Governance.BeforeTick(ctx, tx, next); err != nil {
			return err
		}
		if err := f.s.Economy.Tick(ctx, tx, next); err != nil {
			return err
		}
		if err := f.s.Governance.AfterTick(ctx, tx, next); err != nil {
			return err
		}
		return f.s.Tick(ctx, tx, next)
	}
	for tick := 1; tick <= 4; tick++ {
		_, _, err := f.r.CommitNext(bg, "NUSA_ALPHA", f.at.Add(time.Duration(tick)*6*time.Hour))
		must(t, err)
	}
	if f.n(t, "SELECT count(*) FROM social.indicator_history") != 16 {
		t.Fatal("SOC-014 offline social tick")
	}
	f.integrity(t)
}
