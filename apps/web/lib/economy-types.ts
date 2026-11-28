export type EconActor = {
  id: string;
  kind: string;
  name: string;
  region_id: string;
  owner_id?: string;
  balance_minor: number;
  escrow_minor: number;
};
export type EconOrder = {
  id: string;
  actor_id: string;
  region_id?: string;
  commodity?: string;
  side: string;
  price_minor: number;
  quantity: number;
  remaining: number;
  sequence: number;
  status: string;
};
export type EconRegion = {
  id: string;
  code: string;
  name: string;
  population: number;
  tick_no: number;
  food_demand: number;
  food_consumed: number;
  food_coverage_bp: number;
  wages_minor: number;
  treasury_minor: number;
};
export type EconRecipe = {
  code: string;
  input?: string;
  input_quantity: number;
  output: number;
  duration_seconds: number;
  water: number;
  forest: number;
  capacity: string;
  wage_minor: number;
};
export type EconBusiness = {
  id: string;
  name: string;
  region_id: string;
  owner_id?: string;
  recipe: string;
  facility_capacity: number;
  employee_capacity: number;
  npc: boolean;
  status: string;
};
export type EconRoute = {
  id: string;
  source_id: string;
  destination_id: string;
  distance: number;
  base_cost_minor: number;
  rate_minor: number;
  duration_seconds: number;
  infrastructure: number;
  version: number;
};
export type EconView = {
  identity_provider?: "local" | "supabase";
  public_projects: {
    id: string;
    region_id: string;
    route_id: string;
    status: string;
    ceiling_minor: number;
    spent_minor: number;
    labor_wage_minor: number;
    finish_at: string;
  }[];
  budgets: {
    region_id: string;
    allocated_minor: number;
    committed_minor: number;
    spent_minor: number;
  }[];
  prices: {
    region_id: string;
    commodity: string;
    price_minor: number;
    volume: number;
    stale: boolean;
    tick_no: number;
  }[];
  cpi: { index_bp: number; stale: boolean };
  inspector: {
    unbalanced_journals: number;
    balance_mismatches: number;
    inventory_mismatches: number;
    npc_liquidity_minor: number;
    top_player_cash_share_bp: number;
    trade_velocity_bp: number;
    employed_npcs: number;
    working_age_npcs: number;
    public_committed_minor: number;
    public_spent_minor: number;
    pending_outbox: number;
  };
  authenticated: boolean;
  governance_enabled: boolean;
  local_onboarding: boolean;
  player_id?: string;
  csrf_token?: string;
  server_time: string;
  rules: {
    version: string;
    currency: string;
    market_fee_bp: number;
    starter_minor: number;
    work_wage_minor: number;
    work_seconds: number;
    work_cooldown_seconds: number;
    recipes: EconRecipe[];
  };
  summary: {
    world_id: string;
    ruleset_version: string;
    activation_tick: number;
    last_tick: number;
    state_version: number;
    money_supply_minor: number;
    reserve_minor: number;
    journal_count: number;
    trade_count: number;
    volume_minor: number;
    shipment_count: number;
    in_transit_count: number;
  };
  regions: EconRegion[];
  businesses: EconBusiness[];
  routes: EconRoute[];
  ticks: {
    tick_no: number;
    state_hash: string;
    money_supply_minor: number;
    food_demand: number;
    food_consumed: number;
    produced: number;
    wages_minor: number;
    traded_minor: number;
  }[];
  commodities: {
    commodity: string;
    quantity: number;
    available: number | null;
    reserved: number | null;
    transit: number | null;
  }[];
  orders?: EconOrder[];
  trades?: {
    id: string;
    quantity: number;
    price_minor: number;
    fee_minor: number;
    created_at: string;
  }[];
  actors?: EconActor[];
  inventory?: {
    actor_id: string;
    region_id: string;
    commodity: string;
    bucket: string;
    quantity: number;
    value_minor: number;
  }[];
  my_orders?: EconOrder[];
  jobs?: {
    id: string;
    business_id: string;
    recipe: string;
    batches: number;
    output_quantity: number;
    wage_minor: number;
    status: string;
    finish_at: string;
  }[];
  work?: {
    id: string;
    employer_id: string;
    wage_minor: number;
    starts_at: string;
    ends_at: string;
    status: string;
  }[];
  shipments?: {
    id: string;
    actor_id: string;
    route_id: string;
    source_id: string;
    destination_id: string;
    commodity: string;
    quantity: number;
    cost_minor: number;
    route_version: number;
    road_factor_bp: number;
    status: string;
    arrives_at: string;
  }[];
  ledger?: {
    id: string;
    reason: string;
    created_at: string;
    actor_id: string;
    purpose: string;
    amount_minor: number;
  }[];
  reports?: {
    actor_id: string;
    sales_net_minor: number;
    cogs_minor: number;
    inventory_value_minor: number;
    production_wages_minor: number;
    freight_paid_minor: number;
  }[];
};
