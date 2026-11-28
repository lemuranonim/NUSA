package governance

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

const electionColumns = "e.id::text,e.seat_id::text,o.region_id::text,e.cycle_no,e.round,e.status,e.nomination_at,e.campaign_at,e.voting_at,e.closes_at,e.certification_at,e.frozen_at,e.extended,COALESCE(e.winner_id::text,'')"

func scanElection(row pgx.Row) (Election, error) {
	var e Election
	err := row.Scan(&e.ID, &e.Seat, &e.Region, &e.Cycle, &e.Round, &e.Status, &e.Nomination, &e.Campaign, &e.Voting, &e.Closes, &e.Certify, &e.Frozen, &e.Extended, &e.Winner)
	return e, err
}
func (s *Service) election(ctx context.Context, tx pgx.Tx, eid string) (Election, error) {
	return scanElection(tx.QueryRow(ctx, "SELECT "+electionColumns+" FROM governance.elections e JOIN governance.office_seats s ON s.id=e.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE e.world_id=$1 AND e.id=$2", s.World, eid))
}
func (s *Service) createElection(ctx context.Context, tx pgx.Tx, seat, region string, cycle int64, start time.Time, npcCandidates bool) error {
	var valid bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.office_seats s JOIN governance.offices o ON o.id=s.office_id JOIN world.regions r ON r.id=o.region_id WHERE s.id=$1 AND o.world_id=$2 AND o.region_id=$3 AND o.code='KADES' AND r.region_type='village')", seat, s.World, region).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrInvalid
	}
	eid := id(fmt.Sprintf("%s:election:%d:1", seat, cycle))
	campaign := start.Add(time.Duration(s.Rules.NominationSeconds) * time.Second)
	vote := campaign.Add(time.Duration(s.Rules.CampaignSeconds) * time.Second)
	closeAt := vote.Add(time.Duration(s.Rules.VotingSeconds) * time.Second)
	certify := closeAt.Add(time.Duration(s.Rules.CertificationSeconds) * time.Second)
	if _, err := tx.Exec(ctx, "INSERT INTO governance.elections(id,world_id,seat_id,cycle_no,ruleset_version,status,nomination_at,campaign_at,voting_at,closes_at,certification_at) VALUES($1,$2,$3,$4,$5,'scheduled',$6,$7,$8,$9,$10)", eid, s.World, seat, cycle, s.Rules.Version, start.UTC(), campaign.UTC(), vote.UTC(), closeAt.UTC(), certify.UTC()); err != nil {
		return err
	}
	if npcCandidates {
		for i, focus := range []string{"roads", "irrigation"} {
			actor, err := s.official(ctx, tx, region, "CANDIDATE", i+1)
			if err != nil {
				return err
			}
			manifesto, _ := json.Marshal(Manifesto{focus, ""})
			if _, err = tx.Exec(ctx, "INSERT INTO governance.election_candidates(election_id,actor_id,manifesto,verified_at) VALUES($1,$2,$3,$4)", eid, actor, manifesto, start.UTC()); err != nil {
				return err
			}
		}
	}
	return s.audit(ctx, tx, "election-created:"+eid, "governance.election.scheduled", region, "", eid, map[string]any{"cycle_no": cycle, "nomination_at": start.UTC(), "voting_at": vote.UTC(), "closes_at": closeAt.UTC()}, "public", start)
}
func (s *Service) eligible(ctx context.Context, tx pgx.Tx, actor, region string, at time.Time, candidate bool) (bool, []string, error) {
	var home string
	var created, resident, active time.Time
	var level int
	var suspended bool
	err := tx.QueryRow(ctx, "SELECT a.region_id::text,c.created_at,c.resident_since,c.last_active_at,c.level,c.suspended FROM governance.citizens c JOIN economy.actors a ON a.id=c.actor_id WHERE c.world_id=$1 AND c.actor_id=$2", s.World, actor).Scan(&home, &created, &resident, &active, &level, &suspended)
	if err == nil && s.Economy.CharacterLevel != nil {
		level, err = s.Economy.CharacterLevel(ctx, tx, actor)
	}
	if err != nil {
		return false, nil, err
	}
	reasons := []string{}
	if home != region {
		reasons = append(reasons, "eligibility.residence")
	}
	if at.Sub(created) < time.Duration(s.Rules.MinAccountSeconds)*time.Second {
		reasons = append(reasons, "eligibility.account_age")
	}
	if at.Sub(resident) < time.Duration(s.Rules.MinResidencySeconds)*time.Second {
		reasons = append(reasons, "eligibility.residency_age")
	}
	if suspended || at.Sub(active) > time.Duration(s.Rules.VacancySeconds)*time.Second {
		reasons = append(reasons, "eligibility.inactive_or_suspended")
	}
	if candidate {
		if level < s.Rules.MinLevel {
			reasons = append(reasons, "eligibility.level")
		}
		var terms int64
		var major bool
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE t.world_id=$1 AND t.holder_id=$2 AND o.code='KADES' AND NOT t.caretaker", s.World, actor).Scan(&terms); err != nil {
			return false, nil, err
		}
		if terms >= s.Rules.MaxTerms {
			reasons = append(reasons, "eligibility.term_limit")
		}
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.office_terms t JOIN governance.office_seats st ON st.id=t.seat_id JOIN governance.offices o ON o.id=st.office_id WHERE t.world_id=$1 AND t.holder_id=$2 AND t.status='active' AND t.is_major AND t.ends_at>$3 AND o.region_id<>$4)", s.World, actor, at.UTC(), region).Scan(&major); err != nil {
			return false, nil, err
		}
		if major {
			reasons = append(reasons, "eligibility.major_office")
		}
	}
	return len(reasons) == 0, reasons, nil
}
func (s *Service) Nominate(ctx context.Context, actor, key, eid string, manifesto Manifesto, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "election.nominate", struct {
		Election  string
		Manifesto Manifesto
	}{eid, manifesto}, now, func(tx pgx.Tx) (any, error) {
		if !manifesto.Valid() {
			return nil, ErrInvalid
		}
		e, err := s.election(ctx, tx, eid)
		if err != nil {
			return nil, err
		}
		if now.Before(e.Nomination) || !now.Before(e.Campaign) || (e.Status != "scheduled" && e.Status != "nomination") {
			return nil, ErrState
		}
		ok, _, err := s.eligible(ctx, tx, actor, e.Region, now, true)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrIneligible
		}
		raw, _ := json.Marshal(manifesto)
		if _, err = tx.Exec(ctx, "INSERT INTO governance.election_candidates(election_id,actor_id,manifesto,verified_at) VALUES($1,$2,$3,$4)", eid, actor, raw, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]bool{"verified": true}, s.audit(ctx, tx, "candidate:"+eid+":"+actor, "governance.election.candidate_verified", e.Region, actor, eid, map[string]string{"focus": manifesto.Focus}, "public", now)
	})
}
func (s *Service) freeze(ctx context.Context, tx pgx.Tx, e Election, now time.Time) error {
	if e.Frozen != nil {
		return nil
	}
	// Residency is reconstructed at the published cutoff. A world/cycle register
	// prevents a moved citizen being added to a second regional roll.
	_, err := tx.Exec(ctx, `WITH homes AS(SELECT DISTINCT ON(actor_id) actor_id,region_id,starts_at FROM governance.residencies WHERE world_id=$1 AND starts_at<=$4 ORDER BY actor_id,starts_at DESC,id DESC)
 INSERT INTO governance.electoral_register(world_id,cycle_no,actor_id,region_id)
 SELECT $1,$2,c.actor_id,h.region_id FROM governance.citizens c JOIN homes h ON h.actor_id=c.actor_id WHERE c.world_id=$1 AND h.region_id=$3 AND NOT c.suspended AND c.created_at<=$5 AND h.starts_at<=$6 AND c.last_active_at>=$7 ON CONFLICT(world_id,cycle_no,actor_id) DO NOTHING`, s.World, e.Cycle, e.Region, e.Voting.UTC(), e.Voting.Add(-time.Duration(s.Rules.MinAccountSeconds)*time.Second), e.Voting.Add(-time.Duration(s.Rules.MinResidencySeconds)*time.Second), e.Voting.Add(-time.Duration(s.Rules.VacancySeconds)*time.Second))
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO governance.eligible_voters(election_id,world_id,cycle_no,actor_id,region_id,snapshot) SELECT $1,r.world_id,r.cycle_no,r.actor_id,r.region_id,jsonb_build_object('cutoff',$5::timestamptz,'ruleset_version',$6::text) FROM governance.electoral_register r JOIN governance.citizens c ON c.actor_id=r.actor_id WHERE r.world_id=$2 AND r.cycle_no=$3 AND r.region_id=$4 AND c.created_at<=$5 AND NOT c.suspended ON CONFLICT DO NOTHING`, e.ID, s.World, e.Cycle, e.Region, e.Voting.UTC(), s.Rules.Version); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT c.actor_id::text,COALESCE(p.reputation,50),COALESCE(p.governance_record,50),COALESCE(p.community,50),c.manifesto FROM governance.election_candidates c LEFT JOIN governance.citizens p ON p.actor_id=c.actor_id WHERE c.election_id=$1 ORDER BY c.actor_id`, e.ID)
	if err != nil {
		return err
	}
	candidates := []Candidate{}
	for rows.Next() {
		var c Candidate
		var raw []byte
		if err = rows.Scan(&c.ID, &c.Reputation, &c.Record, &c.Community, &raw); err != nil {
			rows.Close()
			return err
		}
		var m Manifesto
		if err = json.Unmarshal(raw, &m); err != nil {
			rows.Close()
			return err
		}
		c.Focus = m.Focus
		candidates = append(candidates, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(candidates) < 2 {
		return ErrState
	}
	for _, c := range candidates {
		if s.CandidateSocial != nil {
			rep, community, err := s.CandidateSocial(ctx, tx, c.ID)
			if err != nil {
				return err
			}
			c.Reputation = rep
			c.Community = community
			for j := range candidates {
				if candidates[j].ID == c.ID {
					candidates[j] = c
				}
			}
		}
		b, _ := json.Marshal(c)
		if _, err = tx.Exec(ctx, "UPDATE governance.election_candidates SET snapshot=$3 WHERE election_id=$1 AND actor_id=$2", e.ID, c.ID, b); err != nil {
			return err
		}
	}
	rows, err = tx.Query(ctx, "SELECT group_code,headcount FROM world.population_cohorts WHERE region_id=$1 ORDER BY group_code", e.Region)
	if err != nil {
		return err
	}
	cohorts := []Cohort{}
	for rows.Next() {
		var c Cohort
		if err = rows.Scan(&c.Group, &c.Population); err != nil {
			rows.Close()
			return err
		}
		cohorts = append(cohorts, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var seed int64
	var infra, welfare int
	if err = tx.QueryRow(ctx, "SELECT seed FROM world.worlds WHERE id=$1", s.World).Scan(&seed); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT infrastructure,welfare FROM world.region_states WHERE region_id=$1", e.Region).Scan(&infra, &welfare); err != nil {
		return err
	}
	for _, v := range NPCPreferences(seed, e.ID, candidates, cohorts, infra, welfare) {
		if _, err = tx.Exec(ctx, "INSERT INTO governance.npc_vote_results VALUES($1,$2,$3,$4)", e.ID, v.Group, v.Actor, v.Votes); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.elections SET frozen_at=$2,status='voting' WHERE id=$1", e.ID, now.UTC()); err != nil {
		return err
	}
	return s.audit(ctx, tx, "roll-frozen:"+e.ID, "governance.election.roll_frozen", e.Region, "", e.ID, map[string]any{"cutoff": e.Voting.UTC()}, "public", now)
}
func (s *Service) Vote(ctx context.Context, actor, key, eid, candidate string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "election.vote", struct{ Election, Candidate string }{eid, candidate}, now, func(tx pgx.Tx) (any, error) {
		e, err := s.election(ctx, tx, eid)
		if err != nil {
			return nil, err
		}
		if now.Before(e.Voting) || !now.Before(e.Closes) || (e.Status != "campaign" && e.Status != "voting") {
			return nil, ErrState
		}
		if e.Frozen == nil {
			if err = s.freeze(ctx, tx, e, now); err != nil {
				return nil, err
			}
		}
		var eligible bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.eligible_voters v JOIN governance.citizens c ON c.actor_id=v.actor_id WHERE v.election_id=$1 AND v.actor_id=$2 AND NOT c.suspended)", eid, actor).Scan(&eligible); err != nil {
			return nil, err
		}
		if !eligible {
			return nil, ErrIneligible
		}
		var priorCandidate, receipt string
		err = tx.QueryRow(ctx, "SELECT candidate_id::text,receipt FROM governance_private.ballots WHERE election_id=$1 AND voter_id=$2", eid, actor).Scan(&priorCandidate, &receipt)
		if err == nil {
			s.DuplicateBallots.Add(1)
			if priorCandidate != candidate {
				return nil, ErrState
			}
			return map[string]any{"accepted": true, "receipt": receipt}, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
		var valid bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.election_candidates WHERE election_id=$1 AND actor_id=$2 AND snapshot IS NOT NULL)", eid, candidate).Scan(&valid); err != nil {
			return nil, err
		}
		if !valid {
			return nil, ErrInvalid
		}
		receipt = hash(struct{ Election, Actor, Key string }{eid, actor, key})
		if _, err = tx.Exec(ctx, "INSERT INTO governance_private.ballots VALUES($1,$2,$3,$4,$5)", eid, actor, candidate, receipt, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "receipt": receipt}, s.audit(ctx, tx, "ballot:"+receipt, "governance.election.ballot_received", e.Region, "", eid, nil, "ballot", now)
	})
}
func (s *Service) certify(ctx context.Context, tx pgx.Tx, e Election, now time.Time) error {
	players, npcs := map[string]int64{}, map[string]int64{}
	rows, err := tx.Query(ctx, "SELECT candidate_id::text,count(*) FROM governance_private.ballots WHERE election_id=$1 GROUP BY candidate_id ORDER BY candidate_id", e.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var a string
		var v int64
		if err = rows.Scan(&a, &v); err != nil {
			rows.Close()
			return err
		}
		players[a] = v
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, "SELECT candidate_id::text,sum(votes) FROM governance.npc_vote_results WHERE election_id=$1 GROUP BY candidate_id ORDER BY candidate_id", e.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var a string
		var v int64
		if err = rows.Scan(&a, &v); err != nil {
			rows.Close()
			return err
		}
		npcs[a] = v
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	scores, winners, weight := Tally(s.Rules, players, npcs)
	if len(scores) < 2 {
		return ErrState
	}
	for _, v := range scores {
		if _, err = tx.Exec(ctx, "INSERT INTO governance.election_results VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING", e.ID, v.Actor, v.PlayerVotes, v.NPCVotes, v.Numerator, v.Denominator, v.PPM); err != nil {
			return err
		}
	}
	if len(winners) != 1 {
		if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='runoff' WHERE id=$1", e.ID); err != nil {
			return err
		}
		if e.Round == 2 {
			if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='cancelled' WHERE id=$1", e.ID); err != nil {
				return err
			}
			return s.audit(ctx, tx, "tie-cancelled:"+e.ID, "governance.election.unresolved_tie", e.Region, "", e.ID, map[string]string{"resolution": "caretaker_then_next_cycle"}, "public", now)
		}
		child := id(fmt.Sprintf("%s:election:%d:2", e.Seat, e.Cycle))
		if _, err = tx.Exec(ctx, "INSERT INTO governance.elections(id,world_id,seat_id,cycle_no,round,parent_id,ruleset_version,status,nomination_at,campaign_at,voting_at,closes_at,certification_at) VALUES($1,$2,$3,$4,2,$5,$6,'campaign',$7,$8,$9,$10,$11)", child, s.World, e.Seat, e.Cycle, e.ID, s.Rules.Version, now.Add(-2*time.Second).UTC(), now.Add(-time.Second).UTC(), now.Add(time.Second).UTC(), now.Add(time.Duration(s.Rules.VotingSeconds+1)*time.Second).UTC(), now.Add(time.Duration(s.Rules.VotingSeconds+s.Rules.CertificationSeconds+1)*time.Second).UTC()); err != nil {
			return err
		}
		for _, a := range winners {
			if _, err = tx.Exec(ctx, "INSERT INTO governance.election_candidates(election_id,actor_id,manifesto,verified_at) SELECT $1,actor_id,manifesto,$3 FROM governance.election_candidates WHERE election_id=$2 AND actor_id=$4", child, e.ID, now.UTC(), a); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, "runoff:"+e.ID, "governance.election.runoff", e.Region, "", e.ID, map[string]string{"runoff_election_id": child}, "public", now)
	}
	winner := winners[0]
	var suspended, otherMajor bool
	if err = tx.QueryRow(ctx, "SELECT COALESCE((SELECT suspended FROM governance.citizens WHERE actor_id=$1),false),EXISTS(SELECT 1 FROM governance.office_terms WHERE holder_id=$1 AND status='active' AND is_major AND seat_id<>$2 AND ends_at>$3)", winner, e.Seat, now.UTC()).Scan(&suspended, &otherMajor); err != nil {
		return err
	}
	if suspended || otherMajor {
		if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='cancelled' WHERE id=$1", e.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, "invalid-winner:"+e.ID, "governance.election.winner_ineligible", e.Region, "", e.ID, nil, "public", now)
	}
	// Succeeding to chief relinquishes a BPD seat; contracts/budgets are untouched.
	rows, err = tx.Query(ctx, `SELECT t.id::text,t.seat_id::text,o.region_id::text FROM governance.office_terms t JOIN governance.office_seats s ON s.id=t.seat_id JOIN governance.offices o ON o.id=s.office_id WHERE t.holder_id=$1 AND t.status='active' AND t.seat_id<>$2`, winner, e.Seat)
	if err != nil {
		return err
	}
	type held struct{ id, seat, region string }
	heldSeats := []held{}
	for rows.Next() {
		var h held
		if err = rows.Scan(&h.id, &h.seat, &h.region); err != nil {
			rows.Close()
			return err
		}
		heldSeats = append(heldSeats, h)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, h := range heldSeats {
		if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET status='ended' WHERE id=$1", h.id); err != nil {
			return err
		}
		if err = s.caretaker(ctx, tx, h.seat, h.region, now); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET status='ended' WHERE seat_id=$1 AND status='active'", e.Seat); err != nil {
		return err
	}
	if err = s.installTerm(ctx, tx, e.Seat, winner, now, now.Add(time.Duration(s.Rules.TermSeconds)*time.Second), false); err != nil {
		return err
	}
	var term string
	if err = tx.QueryRow(ctx, "SELECT id::text FROM governance.office_terms WHERE seat_id=$1 AND status='active'", e.Seat).Scan(&term); err != nil {
		return err
	}
	stateHash := hash(struct {
		Election, Rules string
		Scores          []Score
		Weight          int64
	}{e.ID, s.Rules.Version, scores, weight})
	if _, err = tx.Exec(ctx, "INSERT INTO governance.election_certifications VALUES($1,$2,$3,$4,$5,$6)", e.ID, winner, weight, stateHash, now.UTC(), term); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='certified',winner_id=$2,certified_at=$3 WHERE id=$1", e.ID, winner, now.UTC()); err != nil {
		return err
	}
	return s.audit(ctx, tx, "certification:"+e.ID, "governance.election.certified", e.Region, "", e.ID, map[string]any{"winner_actor_id": winner, "state_hash": stateHash, "player_weight_bp": weight}, "public", now)
}
func (s *Service) processElections(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, "SELECT e.id::text FROM governance.elections e WHERE e.world_id=$1 AND e.status IN ('scheduled','nomination','campaign','voting','tally') ORDER BY e.nomination_at,e.id", s.World)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var e string
		if err = rows.Scan(&e); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, eid := range ids {
		e, err := s.election(ctx, tx, eid)
		if err != nil {
			return err
		}
		if now.Before(e.Nomination) {
			continue
		}
		if now.Before(e.Campaign) {
			if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='nomination' WHERE id=$1", eid); err != nil {
				return err
			}
			continue
		}
		var candidates int64
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM governance.election_candidates WHERE election_id=$1", eid).Scan(&candidates); err != nil {
			return err
		}
		if candidates < 2 {
			if !e.Extended {
				d := time.Duration(s.Rules.NominationSeconds) * time.Second
				if _, err = tx.Exec(ctx, "UPDATE governance.elections SET extended=true,status='nomination',campaign_at=$2,voting_at=$3,closes_at=$4,certification_at=$5 WHERE id=$1", eid, now.Add(d), now.Add(d+time.Duration(s.Rules.CampaignSeconds)*time.Second), now.Add(d+time.Duration(s.Rules.CampaignSeconds+s.Rules.VotingSeconds)*time.Second), now.Add(d+time.Duration(s.Rules.CampaignSeconds+s.Rules.VotingSeconds+s.Rules.CertificationSeconds)*time.Second)); err != nil {
					return err
				}
				if err = s.audit(ctx, tx, "extension:"+eid, "governance.election.nomination_extended", e.Region, "", eid, nil, "public", now); err != nil {
					return err
				}
			} else {
				if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='cancelled' WHERE id=$1", eid); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "UPDATE governance.office_terms SET status='ended' WHERE seat_id=$1 AND status='active'", e.Seat); err != nil {
					return err
				}
				if err = s.caretaker(ctx, tx, e.Seat, e.Region, now); err != nil {
					return err
				}
				if err = s.audit(ctx, tx, "no-candidates:"+eid, "governance.election.caretaker", e.Region, "", eid, nil, "public", now); err != nil {
					return err
				}
			}
			continue
		}
		if now.Before(e.Voting) {
			if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='campaign' WHERE id=$1", eid); err != nil {
				return err
			}
			continue
		}
		if e.Frozen == nil {
			if err = s.freeze(ctx, tx, e, now); err != nil {
				return err
			}
		}
		if now.Before(e.Closes) {
			continue
		}
		if now.Before(e.Certify) {
			if _, err = tx.Exec(ctx, "UPDATE governance.elections SET status='tally' WHERE id=$1", eid); err != nil {
				return err
			}
			continue
		}
		if err = s.certify(ctx, tx, e, now); err != nil {
			return err
		}
	}
	// Only Sumberjati is electorally enabled in this alpha. Other offices are
	// seeded and governed, with NPC heads until their elections are enabled.
	var seat, region string
	var ends time.Time
	err = tx.QueryRow(ctx, `SELECT s.id::text,o.region_id::text,t.ends_at FROM governance.offices o JOIN world.regions r ON r.id=o.region_id JOIN governance.office_seats s ON s.office_id=o.id JOIN governance.office_terms t ON t.seat_id=s.id AND t.status='active' WHERE o.world_id=$1 AND o.code='KADES' AND r.code='SUMBERJATI' AND NOT EXISTS(SELECT 1 FROM governance.elections e WHERE e.seat_id=s.id AND e.status IN ('scheduled','nomination','campaign','voting','tally'))`, s.World).Scan(&seat, &region, &ends)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var cycle int64
	if err = tx.QueryRow(ctx, "SELECT COALESCE(max(cycle_no),0)+1 FROM governance.elections WHERE seat_id=$1", seat).Scan(&cycle); err != nil {
		return err
	}
	start := ends.Add(-s.Rules.ElectionWindow())
	if start.Before(now) {
		start = now.Add(time.Duration(s.Rules.RetrySeconds) * time.Second)
	}
	return s.createElection(ctx, tx, seat, region, cycle, start, true)
}
func (s *Service) MoveResidence(ctx context.Context, actor, region string, now time.Time) error {
	if s.ResidenceMover != nil {
		return s.ResidenceMover(ctx, actor, region, now)
	}
	return s.Economy.WithWorldTransaction(ctx, func(tx pgx.Tx) error {
		var valid, busy bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM world.regions WHERE world_id=$1 AND id=$2 AND region_type IN ('village','urban_village'))", s.World, region).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return ErrInvalid
		}
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM governance.office_terms WHERE holder_id=$1 AND status='active' AND ends_at>$2)", actor, now.UTC()).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return ErrForbidden
		}
		if _, err := tx.Exec(ctx, "UPDATE economy.actors SET region_id=$3 WHERE world_id=$1 AND id=$2 AND kind='player'", s.World, actor, region); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE governance.citizens SET resident_since=$2 WHERE actor_id=$1", actor, now.UTC()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO governance.residency_history_legacy(world_id,actor_id,region_id,starts_at) VALUES($1,$2,$3,$4)", s.World, actor, region, now.UTC())
		return err
	})
}
