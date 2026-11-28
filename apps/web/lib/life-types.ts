export type LifeProfile = {
  actor_id: string;
  name: string;
  region_id: string;
  region_code: string;
  region_name: string;
  rt_name: string;
  rw_name: string;
  energy: number;
  energy_at: string;
  xp: number;
  level: number;
  agriculture: number;
  trade: number;
  civic: number;
  wallet_minor: number;
};
export type LifeView = {
  profile: LifeProfile[];
  world_id: string;
  server_time: string;
  busy: boolean;
  rules: {
    version: string;
    energy_per_minute: number;
    pause_energy_during_work?: boolean;
    harvest_seconds: number;
    learn_seconds: number;
    tuition_minor: number;
    harvest_daily_limit: number;
  };
  inventory: {
    region_id: string;
    commodity: string;
    bucket: string;
    quantity: number;
  }[];
  jobs: {
    id: string;
    kind: string;
    skill: string;
    status: string;
    finish_at: string;
    output_quantity: number;
    region_id: string;
  }[];
  work: {
    id: string;
    status: string;
    finish_at: string;
    wage_minor: number;
    employer: string;
  }[];
  volunteering: {
    id: string;
    title: string;
    finish_at: string | null;
    status: string;
    quantity: number;
    event_status: string;
  }[];
  public_work: {
    id: string;
    status: string;
    finish_at: string;
    wage_minor: number;
  }[];
  experience: {
    source_type: string;
    xp: number;
    skill: string;
    skill_delta: number;
    created_at: string;
  }[];
  reputation: { dimension: string; score: number }[];
  organizations: {
    id: string;
    name: string;
    organization_type: string;
    status: string;
    member_role: string;
  }[];
  offices: { code: string; ends_at: string }[];
  events: {
    id: string;
    title: string;
    template: string;
    starts_at: string;
    closes_at: string;
    status: string;
    registered: boolean;
  }[];
  regional_state: {
    population: number;
    infrastructure: number;
    public_services: number;
    welfare: number;
    weather: number;
    social_cohesion: number;
    civic_participation: number;
    community_satisfaction: number;
    local_trust: number;
  }[];
  legacy_available?: { name: string; xp: number };
  legacy_history: { name: string; linked_at: string }[];
};
