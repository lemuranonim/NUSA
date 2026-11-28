export type BudgetLine = {
  category: string;
  authorized_minor: number;
  spent_minor: number;
  committed_minor: number;
};
export type GovView = {
  world_id: string;
  region_id: string;
  actor_id: string;
  server_now: string;
  permissions: string[];
  regions: { id: string; name: string; code: string; region_type: string }[];
  citizen: {
    name: string;
    region_id: string;
    level: number;
    reputation: number;
    governance_record: number;
    community: number;
  }[];
  offices: {
    code: string;
    seat_id: string;
    seat_no: number;
    term_id: string;
    holder_id: string;
    name: string;
    kind: string;
    starts_at: string;
    ends_at: string;
    caretaker: boolean;
    warning_at: string | null;
    delegated_at: string | null;
  }[];
  budgets: {
    id: string;
    revision: number;
    status: string;
    proposal_id: string | null;
    lines: BudgetLine[];
  }[];
  treasury: { cash_minor: number; escrow_minor: number };
  performance: {
    governance_index: number;
    trust: number;
    completed_projects: number;
  }[];
  rules: {
    version: string;
    mode: string;
    nomination_seconds: number;
    campaign_seconds: number;
    voting_seconds: number;
    certification_seconds: number;
    term_seconds: number;
    min_account_seconds: number;
    min_residency_seconds: number;
    min_level: number;
    max_terms: number;
    projects: {
      code: string;
      ceiling_minor: number;
      lumber: number;
      tools: number;
      labor: number;
      wage_minor: number;
    }[];
  };
  proposals: {
    id: string;
    author_id: string;
    author_name: string;
    template: string;
    status: string;
    parameters: Record<string, string | number>;
    closes_at: string;
    votes_yes: number;
    votes_total: number;
    my_vote_cast: boolean;
    comments: { body: string; author_name: string; created_at: string }[];
  }[];
  projects: {
    id: string;
    template: string;
    status: string;
    ceiling_minor: number;
    finish_at: string | null;
    procurement_closes_at: string | null;
    verified_by: string | null;
    requirements: { commodity: string; quantity: number }[];
    bids: {
      id: string;
      business_id: string;
      business_name: string;
      commodity: string;
      quantity: number;
      unit_price_minor: number;
      status: string;
      contract_id: string | null;
      paid_at: string | null;
      received_at: string | null;
    }[];
  }[];
  policies: {
    id: string;
    proposal_id: string;
    code: string;
    status: string;
    parameters: { fee_bp?: number; jobs?: number; wage_minor?: number };
    effective_tick: number;
    expires_tick: number;
    jobs_taken: number;
    my_job_taken: boolean;
  }[];
  public_work: {
    id: string;
    status: string;
    wage_minor: number;
    finish_at: string;
  }[];
  elections: {
    election: {
      id: string;
      cycle_no: number;
      round: number;
      status: string;
      nomination_opens_at: string;
      campaign_opens_at: string;
      voting_opens_at: string;
      voting_closes_at: string;
      certification_at: string;
      winner_id: string;
    };
    can_nominate: boolean;
    can_vote: boolean;
    eligibility_reasons: string[];
    my_receipt: string;
    candidates: {
      actor_id: string;
      name: string;
      kind: string;
      manifesto: { focus: string; statement: string };
    }[];
    results?: {
      actor_id: string;
      player_votes: number;
      npc_votes: number;
      score_ppm: number;
    }[];
  }[];
  audit: {
    id: string;
    event_key: string;
    aggregate_id: string;
    payload: Record<string, unknown> | null;
    created_at: string;
  }[];
  routes: {
    id: string;
    destination_id: string;
    infrastructure: number;
    duration_seconds: number;
  }[];
  businesses: { id: string; name: string; recipe: string }[];
  metrics: {
    governance_actions_denied_total: number;
    unresolved_proposals_total: number;
    inactive_offices_total: number;
    completed_projects_total: number;
    projects_total: number;
  };
};
