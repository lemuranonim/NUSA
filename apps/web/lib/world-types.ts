export type WorldClock = {
  id: string;
  code: string;
  name: string;
  seed: number;
  seed_version: string;
  ruleset_version: string;
  epoch_at: string;
  tick_seconds: number;
  last_tick_no: number;
  state_version: number;
  status: string;
  next_tick_at: string;
  server_time: string;
  due_tick_no: number;
  storage: string;
  simulation_scope: string;
};
export type WorldOverview = {
  world: WorldClock;
  npc_total: number;
  region_count: number;
  settlement_count: number;
  state_hash: string;
  phase: string;
  economy_enabled: boolean;
  governance_enabled: boolean;
};
export type WorldRegion = {
  id: string;
  world_id: string;
  code: string;
  name: string;
  region_type: string;
  parent_region_id?: string;
  specialty?: string;
};
export type RegionOverview = {
  region: WorldRegion;
  state: {
    region_id: string;
    population: number;
    infrastructure: number;
    public_services: number;
    trust: number;
    welfare: number;
    weather: number;
    version: number;
  };
  population: {
    npc_total: number;
    working_age_count: number;
    employed_count: number;
    employment_rate_bp: number;
  };
  cohorts: {
    region_id: string;
    group_code: string;
    headcount: number;
    working_age_count: number;
    employed_count: number;
    skill_index: number;
    income_index: number;
  }[];
  resources: {
    region_id: string;
    resource_code: string;
    kind: string;
    quantity: number;
    max_quantity: number;
    regeneration_per_tick: number;
  }[];
  stocks: {
    region_id: string;
    owner_sector: string;
    commodity_code: string;
    quantity: number;
  }[];
  world_tick: number;
  ruleset_version: string;
  state_version: number;
};
export type TickRecord = {
  tick_no: number;
  ruleset_version: string;
  input_state_version: number;
  input_hash: string;
  state_hash: string;
  committed_at: string;
};
