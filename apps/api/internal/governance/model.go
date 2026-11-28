package governance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"nusa/api/internal/world/domain"
	"sort"
	"time"
)

var (
	ErrForbidden  = errors.New("governance_forbidden")
	ErrInvalid    = errors.New("invalid_governance_request")
	ErrState      = errors.New("governance_state_conflict")
	ErrIneligible = errors.New("not_eligible")
	ErrFunds      = errors.New("insufficient_public_budget")
	ErrPrivate    = errors.New("private_ballot_data")
)

type ProjectSpec struct {
	Code    string `json:"code"`
	Ceiling int64  `json:"ceiling_minor"`
	Lumber  int64  `json:"lumber"`
	Tools   int64  `json:"tools"`
	Labor   int64  `json:"labor"`
	Wage    int64  `json:"wage_minor"`
}
type Rules struct {
	Version                  string        `json:"version"`
	Mode                     string        `json:"mode"`
	NominationSeconds        int64         `json:"nomination_seconds"`
	CampaignSeconds          int64         `json:"campaign_seconds"`
	VotingSeconds            int64         `json:"voting_seconds"`
	CertificationSeconds     int64         `json:"certification_seconds"`
	TermSeconds              int64         `json:"term_seconds"`
	RetrySeconds             int64         `json:"retry_seconds"`
	DeliberationSeconds      int64         `json:"deliberation_seconds"`
	ProcurementSeconds       int64         `json:"procurement_seconds"`
	ConstructionSeconds      int64         `json:"construction_seconds"`
	PublicWorkSeconds        int64         `json:"public_work_seconds"`
	MinAccountSeconds        int64         `json:"min_account_seconds"`
	MinResidencySeconds      int64         `json:"min_residency_seconds"`
	MinLevel                 int           `json:"min_level"`
	MaxTerms                 int64         `json:"max_terms"`
	PlayerWeightCap          int64         `json:"player_weight_cap_bp"`
	FullWeightVoters         int64         `json:"full_weight_voters"`
	WarningSeconds           int64         `json:"inactivity_warning_seconds"`
	DelegationSeconds        int64         `json:"inactivity_delegation_seconds"`
	VacancySeconds           int64         `json:"inactivity_vacancy_seconds"`
	EmergencyLimit           int64         `json:"caretaker_emergency_limit_minor"`
	OwnershipLookbackSeconds int64         `json:"ownership_lookback_seconds"`
	FeeMin                   int64         `json:"fee_min_bp"`
	FeeMax                   int64         `json:"fee_max_bp"`
	PolicyMinTicks           int64         `json:"policy_min_ticks"`
	PolicyMaxTicks           int64         `json:"policy_max_ticks"`
	PolicyCooldown           int64         `json:"policy_cooldown_ticks"`
	Projects                 []ProjectSpec `json:"projects"`
}

func DefaultRules() Rules {
	return Rules{Version: "0.4.0-alpha.1", Mode: "local_alpha", NominationSeconds: 300, CampaignSeconds: 300, VotingSeconds: 300, CertificationSeconds: 60, TermSeconds: 90 * 86400, RetrySeconds: 3600, DeliberationSeconds: 30, ProcurementSeconds: 60, ConstructionSeconds: 3600, PublicWorkSeconds: 300, MinAccountSeconds: 0, MinResidencySeconds: 0, MinLevel: 5, MaxTerms: 2, PlayerWeightCap: 4000, FullWeightVoters: 20, WarningSeconds: 3 * 86400, DelegationSeconds: 5 * 86400, VacancySeconds: 7 * 86400, EmergencyLimit: 5000, OwnershipLookbackSeconds: 30 * 86400, FeeMin: 75, FeeMax: 125, PolicyMinTicks: 8, PolicyMaxTicks: 40, PolicyCooldown: 8, Projects: []ProjectSpec{{"ROAD_UPGRADE", 50000, 40, 20, 80, 400}, {"IRRIGATION", 30000, 30, 10, 60, 300}, {"MARKET_FACILITY", 40000, 30, 15, 70, 350}}}
}
func (r Rules) Project(code string) (ProjectSpec, bool) {
	for _, p := range r.Projects {
		if p.Code == code {
			return p, true
		}
	}
	return ProjectSpec{}, false
}
func (r Rules) ElectionWindow() time.Duration {
	return time.Duration(r.NominationSeconds+r.CampaignSeconds+r.VotingSeconds+r.CertificationSeconds) * time.Second
}
func id(value string) string { return domain.StableID("governance:" + value) }
func hash(value any) string {
	b, _ := json.Marshal(value)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func validText(v string, max int) bool { return len(v) > 0 && len(v) <= max }

type Params struct {
	Route         string `json:"route_id,omitempty"`
	FeeBP         int64  `json:"fee_bp,omitempty"`
	DurationTicks int64  `json:"duration_ticks,omitempty"`
	Jobs          int64  `json:"jobs,omitempty"`
	Wage          int64  `json:"wage_minor,omitempty"`
	BudgetID      string `json:"budget_id,omitempty"`
}
type ProposalRequest struct {
	Region     string `json:"region_id"`
	Template   string `json:"template_code"`
	Parameters Params `json:"parameters"`
}
type Manifesto struct {
	Focus     string `json:"focus"`
	Statement string `json:"statement"`
}

func (m Manifesto) Valid() bool {
	return (m.Focus == "roads" || m.Focus == "irrigation" || m.Focus == "market") && len(m.Statement) <= 1500
}

type Election struct {
	ID         string     `json:"id"`
	Seat       string     `json:"seat_id"`
	Region     string     `json:"region_id"`
	Cycle      int64      `json:"cycle_no"`
	Round      int        `json:"round"`
	Status     string     `json:"status"`
	Nomination time.Time  `json:"nomination_opens_at"`
	Campaign   time.Time  `json:"campaign_opens_at"`
	Voting     time.Time  `json:"voting_opens_at"`
	Closes     time.Time  `json:"voting_closes_at"`
	Certify    time.Time  `json:"certification_at"`
	Frozen     *time.Time `json:"frozen_at"`
	Extended   bool       `json:"extended"`
	Winner     string     `json:"winner_id"`
}
type Candidate struct {
	ID         string `json:"actor_id"`
	Reputation int64  `json:"reputation"`
	Record     int64  `json:"governance_record"`
	Community  int64  `json:"community"`
	Focus      string `json:"focus"`
}
type Cohort struct {
	Group      string `json:"group_code"`
	Population int64  `json:"population"`
}
type NPCResult struct {
	Group, Actor string
	Votes        int64
}

// NPCPreferences is pure. Integer largest remainders conserve each cohort exactly.
func NPCPreferences(seed int64, election string, candidates []Candidate, cohorts []Cohort, infra, welfare int) []NPCResult {
	if len(candidates) == 0 {
		return []NPCResult{}
	}
	cs := append([]Candidate{}, candidates...)
	sort.Slice(cs, func(i, j int) bool { return cs[i].ID < cs[j].ID })
	out := []NPCResult{}
	for _, g := range cohorts {
		type share struct {
			actor      string
			votes, rem int64
		}
		parts := []share{}
		weights := []int64{}
		total := int64(0)
		for _, c := range cs {
			alignment := int64(50)
			if c.Focus == "irrigation" && g.Group == "AGRICULTURE" {
				alignment = 75 + int64(100-welfare)/4
			}
			if c.Focus == "roads" {
				alignment = 50 + int64(100-infra)/2
			}
			if c.Focus == "market" && (g.Group == "INDUSTRY" || g.Group == "TRADE_SERVICES") {
				alignment = 80
			}
			noise := sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s:%s", seed, election, g.Group, c.ID)))
			u := (30*c.Reputation+25*c.Record+25*min(int64(100), alignment)+20*c.Community)/100 + int64(noise[0]%5) - 2
			u = max(int64(1), u)
			weights = append(weights, u)
			total += u
		}
		assigned := int64(0)
		for i, c := range cs {
			q := g.Population * weights[i] / total
			r := g.Population * weights[i] % total
			parts = append(parts, share{c.ID, q, r})
			assigned += q
		}
		sort.SliceStable(parts, func(i, j int) bool {
			if parts[i].rem == parts[j].rem {
				return parts[i].actor < parts[j].actor
			}
			return parts[i].rem > parts[j].rem
		})
		for i := int64(0); i < g.Population-assigned; i++ {
			parts[i%int64(len(parts))].votes++
		}
		for _, p := range parts {
			out = append(out, NPCResult{g.Group, p.actor, p.votes})
		}
	}
	return out
}

type Score struct {
	Actor                                              string
	PlayerVotes, NPCVotes, Numerator, Denominator, PPM int64
}

func Tally(r Rules, players, npcs map[string]int64) ([]Score, []string, int64) {
	p, n := int64(0), int64(0)
	for _, v := range players {
		p += v
	}
	for _, v := range npcs {
		n += v
	}
	cap := min(r.PlayerWeightCap, p*r.PlayerWeightCap/r.FullWeightVoters)
	scores := []Score{}
	best := int64(-1)
	winners := []string{}
	keys := []string{}
	for a := range npcs {
		keys = append(keys, a)
	}
	sort.Strings(keys)
	for _, a := range keys {
		den, num := max(int64(1), n), npcs[a]*10000
		if p > 0 {
			den = max(int64(1), p*n)
			num = cap*players[a]*n + (10000-cap)*npcs[a]*p
		}
		score := Score{a, players[a], npcs[a], num, den, num * 100 / den}
		scores = append(scores, score)
		if num > best {
			best = num
			winners = []string{a}
		} else if num == best {
			winners = append(winners, a)
		}
	}
	return scores, winners, cap
}
func GovernancePerformance(welfare, project, budget, integrity int) int {
	return (30*welfare + 25*project + 25*budget + 20*integrity) / 100
}
func NextTrust(old, gpi, penalty int) int {
	target := max(0, min(100, (old*80+gpi*20)/100-penalty))
	return max(old-5, min(old+5, target))
}
