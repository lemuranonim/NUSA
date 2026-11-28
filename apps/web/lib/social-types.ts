export type SocialMessage = {
  id: string;
  sequence: number;
  author_id: string;
  author_name: string;
  body: string;
  locale: string;
  created_at: string;
};
export type SocialOrganization = {
  id: string;
  name: string;
  description: string;
  organization_type: string;
  scope: string;
  status: string;
  capacity: number;
  home_region_id: string;
  region_name: string;
  member_count: number;
  my_status: string | null;
  my_role: string | null;
};
export type SocialEvent = {
  id: string;
  title: string;
  template: string;
  region_id: string;
  neighborhood_id: string | null;
  organization_id: string | null;
  creator_id: string;
  status: string;
  capacity: number;
  starts_at: string;
  closes_at: string;
  currency_required: number;
  currency_contributed: number;
  labor_required: number;
  labor_verified: number;
  minimum_participants: number;
  participant_count: number;
  registered: boolean;
  can_participate: boolean;
  labor_taken: boolean;
  requirements: { commodity: string; quantity: number; contributed: number }[];
};
export type SocialView = {
  actor_id: string;
  server_now: string;
  wallet_minor: number;
  rules: {
    version: string;
    minimum_members: number;
    officer_days: number;
    daily_reputation_cap: number;
    residency_cooldown_seconds: number;
  };
  profile: {
    actor_id: string;
    name: string;
    bio: string;
    allow_dm: boolean;
    region_id: string;
    region_name: string;
    neighborhood_id: string;
    rt_name: string;
    rw_id: string;
    rw_name: string;
    started_at: string;
    holds_office: boolean;
  }[];
  regions: { id: string; name: string; code: string }[];
  neighborhoods: {
    id: string;
    region_id: string;
    parent_id: string;
    name: string;
    unit_type: string;
  }[];
  spaces: { id: string; kind: string; name: string }[];
  reputation: { dimension: string; score: number }[];
  reputation_sources: {
    dimension: string;
    source_type: string;
    delta: number;
    applied_delta: number;
    reason_key: string;
    created_at: string;
  }[];
  relationships: {
    source_id: string;
    target_id: string;
    kind: string;
    source_name: string;
    target_name: string;
  }[];
  friend_requests: {
    id: string;
    source_id: string;
    target_id: string;
    source_name: string;
    target_name: string;
    status: string;
  }[];
  people: { id: string; name: string; region_name: string; bio: string }[];
  organizations: SocialOrganization[];
  events: SocialEvent[];
  templates: {
    code: string;
    currency_minor: number;
    goods: Record<string, number>;
    labor: number;
    minimum_participants: number;
    duration_seconds: number;
  }[];
  labor_jobs: {
    id: string;
    event_id: string;
    quantity: number;
    finish_at: string;
    status: string;
  }[];
  contributions: {
    id: string;
    event_id: string;
    kind: string;
    quantity: number;
    commodity: string | null;
    ledger_journal_id: string | null;
    inventory_movement_id: number | null;
    status: string;
  }[];
  indicators: {
    region_id: string;
    region_name: string;
    social_cohesion: number;
    civic_participation: number;
    community_satisfaction: number;
    local_trust: number;
  }[];
  cohorts: {
    region_id: string;
    group_code: string;
    headcount: number;
    working_age_count: number;
    employed_count: number;
  }[];
  notifications: {
    id: string;
    event_key: string;
    parameters: Record<string, unknown>;
    created_at: string;
    read_at: string | null;
  }[];
  news: {
    event_id: string;
    event_type: string;
    payload: Record<string, unknown>;
    published_at: string;
  }[];
  reports: {
    id: string;
    message_id: string;
    reason: string;
    status: string;
    can_review: boolean;
    created_at: string;
  }[];
  inventory: { commodity: string; quantity: number; region_id: string }[];
  owned_businesses: { id: string; name: string; region_id: string }[];
};
export type OrganizationDetail = {
  id: string;
  member: boolean;
  space_id: string;
  economic_actor_id: string;
  cash_minor: number;
  escrow_minor: number;
  can_manage: boolean;
  can_pay: boolean;
  organization: {
    id: string;
    name: string;
    description: string;
    organization_type: string;
    status: string;
    home_region_id: string;
    capacity: number;
  }[];
  members: {
    member_actor_id: string;
    name: string;
    member_role: string;
    status: string;
    role_ends_at: string | null;
  }[];
  decisions: {
    id: string;
    organization_id: string;
    proposer_id: string;
    kind: string;
    parameters: Record<string, string | number>;
    status: string;
    closes_at: string;
    expires_at: string;
    voted: boolean;
    eligible: boolean;
    yes_votes: number;
    eligible_voters: number;
  }[];
  warehouse: {
    region_id: string;
    commodity: string;
    bucket: string;
    quantity: number;
  }[];
  orders: {
    id: string;
    region_id: string;
    commodity: string;
    side: string;
    price_minor: number;
    remaining: number;
    status: string;
  }[];
  shipments: {
    id: string;
    commodity: string;
    quantity: number;
    cost_minor: number;
    status: string;
    arrives_at: string;
  }[];
  ledger: {
    id: string;
    reason: string;
    created_at: string;
    amount_minor: number;
    purpose: string;
  }[];
  routes: {
    id: string;
    destination_id: string;
    version: number;
    duration_seconds: number;
    base_cost_minor: number;
    rate_minor: number;
    distance: number;
    infrastructure: number;
  }[];
  audit: {
    event_key: string;
    parameters: Record<string, unknown>;
    created_at: string;
  }[];
};
