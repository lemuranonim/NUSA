export type Region = {
  id: string;
  name: string;
  type: string;
  parentId: string;
  population: number;
  infrastructure: number;
  happiness: number;
  weather: number;
  specialty: string;
  treasury: number;
};
export type Player = {
  id: string;
  name: string;
  regionId: string;
  energy: number;
  xp: number;
  level: number;
  reputation: number;
  skills: Record<string, number>;
  inventory: Record<string, number>;
  balance: number;
  joinedDay: number;
  cooperative: boolean;
};
export type Order = {
  id: string;
  seller: string;
  item: string;
  quantity: number;
  price: number;
  npc: boolean;
  own: boolean;
};
export type Project = {
  id: string;
  kind: string;
  cost: number;
  status: string;
  votes: number;
  voted: boolean;
  npcSupport: number;
  progress: number;
};
export type Feed = {
  id: string;
  regionId: string;
  actor: string;
  kind: string;
  text: string;
  at: number;
};
export type Ledger = {
  id: string;
  from: string;
  to: string;
  amount: number;
  kind: string;
  at: number;
};
export type Election = {
  id: string;
  endDay: number;
  voted: boolean;
  votedFor: string;
  winner: string;
  candidates: {
    id: string;
    name: string;
    program: string;
    npcVotes: number;
    playerVotes: number;
  }[];
};
export type World = {
  day: number;
  lastTick: number;
  tickSeconds: number;
  nextTickAt: number;
  serverTime: number;
  mode: string;
  regions: Region[];
  me: Player | null;
  orders?: Order[];
  projects?: Project[];
  feed?: Feed[];
  ledger?: Ledger[];
  election?: Election;
  cooperative?: { members: number; balance: number };
  economy?: {
    supply: number;
    sunk: number;
    minted: number;
    transactions: number;
  };
};
export type Action = {
  kind: string;
  target?: string;
  item?: string;
  quantity?: number;
  price?: number;
  text?: string;
};
export type Section =
  | "dashboard"
  | "character"
  | "world"
  | "economy"
  | "community"
  | "governance";
