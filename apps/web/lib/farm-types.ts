export type FarmPlot = {
  id: string;
  plot_no: number;
  region_id: string;
  region_name: string;
  lease_ends_at: string;
  created_at: string;
  cycle_id: string;
  crop_status: "empty" | "growing" | "ready";
  planted_at: string | null;
  ready_at: string | null;
  output_quantity: number;
  grain_available: number;
};

export type FarmView = {
  actor_id: string;
  world_id: string;
  home_region_id: string;
  server_time: string;
  available_plots: number;
  rules: {
    version: string;
    commodity: string;
    max_plots: number;
    lease_seconds: number;
    lease_minor: number;
    renew_window_seconds: number;
    growth_seconds: number;
    seed_quantity: number;
    water: number;
    plant_energy: number;
    harvest_energy: number;
    harvest_xp: number;
  };
  home: {
    region_id: string;
    region_name: string;
    wallet_minor: number;
    grain_available: number;
    water_available: number;
  }[];
  quotes: { side: "buy" | "sell"; price_minor: number; quantity: number }[];
  plots: FarmPlot[];
  history: {
    id: string;
    plot_id: string;
    plot_no: number;
    region_name: string;
    status: string;
    planted_at: string;
    ready_at: string;
    harvested_at: string | null;
    output_quantity: number;
  }[];
  leases: {
    id: string;
    plot_no: number;
    starts_at: string;
    ends_at: string;
    paid_minor: number;
    journal_id: string;
  }[];
};
