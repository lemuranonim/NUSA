package governance

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// Community proposals retain the resident's identity. Organization membership
// never grants permission to authorize a project or spend a public budget.
func (s *Service) CommunityProposal(ctx context.Context, tx pgx.Tx, author, organization, ref, region, template, route string, now time.Time) (string, error) {
	p, err := s.propose(ctx, tx, author, ProposalRequest{Region: region, Template: template, Parameters: Params{Route: route}}, id("community:"+ref), now)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, "UPDATE governance.proposals SET source_organization_id=$2 WHERE id=$1", p, organization)
	return p, err
}
