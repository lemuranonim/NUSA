package social

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"nusa/api/internal/world/domain"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	ErrForbidden = errors.New("social_forbidden")
	ErrInvalid   = errors.New("invalid_social_request")
	ErrState     = errors.New("social_state_conflict")
	ErrRate      = errors.New("social_rate_limit")
)

type Rules struct {
	Version                  string `json:"version"`
	MinimumMembers           int    `json:"minimum_members"`
	MaxOrganizations         int    `json:"max_organizations"`
	OfficerDays              int    `json:"officer_days"`
	DecisionSeconds          int    `json:"decision_seconds"`
	MandateSeconds           int    `json:"mandate_seconds"`
	LaborSeconds             int    `json:"labor_seconds"`
	ResidencyCooldownSeconds int    `json:"residency_cooldown_seconds"`
	DailyReputationCap       int    `json:"daily_reputation_cap"`
	PairWeeklyCap            int    `json:"pair_weekly_cap"`
}

func DefaultRules() Rules { return Rules{"0.5.0-alpha.1", 3, 5, 90, 120, 86400, 120, 86400, 10, 2} }
func id(v string) string  { return domain.StableID("social:" + v) }
func hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func pair(a, b string) string { v := []string{a, b}; sort.Strings(v); return strings.Join(v, ":") }
func textOK(v string, n int) bool {
	return utf8.ValidString(v) && len(strings.TrimSpace(v)) > 0 && utf8.RuneCountInString(v) <= n
}
func safeText(v string, n int) bool {
	if !textOK(v, n) {
		return false
	}
	l := strings.ToLower(v)
	for _, bad := range []string{"<script", "<iframe", "javascript:", "\x00"} {
		if strings.Contains(l, bad) {
			return false
		}
	}
	return true
}

type OrganizationRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"organization_type"`
	Scope       string `json:"scope"`
	Capacity    int    `json:"capacity"`
}
type DecisionParams struct {
	Payee        string `json:"payee_id,omitempty"`
	Amount       int64  `json:"amount_minor,omitempty"`
	Member       string `json:"member_id,omitempty"`
	Role         string `json:"role,omitempty"`
	Commodity    string `json:"commodity,omitempty"`
	Side         string `json:"side,omitempty"`
	Price        int64  `json:"price_minor,omitempty"`
	Quantity     int64  `json:"quantity,omitempty"`
	Region       string `json:"region_id,omitempty"`
	Route        string `json:"route_id,omitempty"`
	RouteVersion int64  `json:"route_version,omitempty"`
	Template     string `json:"template_code,omitempty"`
}
type DecisionRequest struct {
	Kind       string         `json:"kind"`
	Parameters DecisionParams `json:"parameters"`
}
type EventRequest struct {
	Organization string `json:"organization_id,omitempty"`
	Neighborhood string `json:"neighborhood_id,omitempty"`
	Template     string `json:"template_code"`
	Title        string `json:"title"`
	Starts       string `json:"starts_at"`
	Capacity     int    `json:"capacity"`
}
type ContributionRequest struct {
	Kind      string `json:"contribution_type"`
	Amount    int64  `json:"amount_minor,omitempty"`
	Commodity string `json:"commodity,omitempty"`
	Quantity  int64  `json:"quantity,omitempty"`
}
type EventSpec struct {
	Code         string           `json:"code"`
	Currency     int64            `json:"currency_minor"`
	Goods        map[string]int64 `json:"goods"`
	Labor        int64            `json:"labor"`
	Participants int              `json:"minimum_participants"`
	Seconds      int              `json:"duration_seconds"`
}

func Templates() []EventSpec {
	return []EventSpec{{"GOTONG_ROYONG", 100, map[string]int64{"LUMBER": 2, "TOOLS": 1}, 10, 2, 300}, {"COMMUNITY_MEETING", 0, map[string]int64{}, 10, 2, 300}, {"TRAINING", 100, map[string]int64{"FOOD": 2}, 10, 2, 300}, {"FESTIVAL", 200, map[string]int64{"FOOD": 5}, 15, 3, 600}, {"RELIEF", 200, map[string]int64{"FOOD": 5, "TOOLS": 1}, 10, 2, 300}}
}
func eventSpec(code string) (EventSpec, bool) {
	for _, t := range Templates() {
		if t.Code == code {
			return t, true
		}
	}
	return EventSpec{}, false
}
func Smooth(old, target int) int {
	value := (old*80 + target*20) / 100
	if value == old && target > old {
		value++
	}
	if value == old && target < old {
		value--
	}
	return max(0, min(100, max(old-5, min(old+5, value))))
}
func Cohesion(trust, participation, satisfaction, success int) int {
	return (35*trust + 30*participation + 20*satisfaction + 15*success) / 100
}
