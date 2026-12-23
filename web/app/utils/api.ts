/**
 * The farm's API, as the Go server writes it (internal/server/api.go).
 * Times are Unix seconds, amounts whole chips, and SOL comes in lamports.
 */

export const GAMES = ['roulette', 'hourly', 'daily', 'guess'] as const;
export type Game = (typeof GAMES)[number];

/** How boldly a cat plays, worked out from its settings: it also dresses the cat. */
export const RISKS = ['couch', 'lucky', 'alley', 'moon', 'tom'] as const;
export type Risk = (typeof RISKS)[number];

/** `new` waits for its first chips, `broke` naps until someone tops it up. */
export type CatStatus = 'new' | 'playing' | 'paused' | 'broke' | 'retiring' | 'retired';

export type Section = 'red' | 'black' | 'low' | 'high' | 'first' | 'middle' | 'last';

/** A cat's settings. Every limit here is checked again by the server. */
export interface Strategy {
  /** Minutes between two roulette bets, 5 to 1440; 0 never plays the roulette. */
  everyMinutes: number;
  /** How it picks its roulette numbers (0 to 99). */
  bet: 'numbers' | 'random' | 'section' | 'hot' | 'cold';
  /** For `numbers`: 1 to 50 of them. */
  numbers: number[];
  /** For `random`, `hot` and `cold`: how many, 1 to 50. */
  count: number;
  /** For `section`. */
  section: Section;
  /** Chips on each roulette bet, 10 to 1000: the least it stakes when `stakePercent` is set. */
  stake: number;
  /** Stakes this share of its chips instead, 0 to 25; 0 always stakes `stake`. */
  stakePercent: number;
  /** `martingale` doubles after a loss, `paroli` after a win. */
  progression: 'flat' | 'martingale' | 'paroli';
  /** Hourly lottery tickets a day, 0 to 24. */
  hourlyTickets: number;
  /** Daily lottery tickets a day, 0 to 5. */
  dailyTickets: number;
  /** Guess the number: 0 or 1 guess a day. */
  guesses: number;
  /** Rests until tomorrow (UTC) once it lost this share of the day's first chips, 0 to 100; 0 is off. */
  stopLoss: number;
  /** Rests until tomorrow once it won this share, 0 to 1000; 0 is off. */
  takeProfit: number;
  /** Plays from this hour to that one (UTC, 0 to 23); the same hour twice plays all day. */
  fromHour: number;
  toHour: number;
}

/** Settings ready to review: what the server made of a text or a form. */
export interface Draft {
  strategy: Strategy;
  risk: Risk;
  /** What the settings do, in a sentence or two. This is the cat's public description. */
  about: string;
  /** What the server changed to keep the settings within its limits. */
  notes: string[];
}

export interface Preset extends Draft {
  name: string;
  tagline: string;
  /** From simulating 500-chip cats: the share still playing, and in profit, after 7 days. */
  alive: string;
  profit: string;
}

/** Enough to draw a cat and link to it. */
export interface CatTag {
  id: number;
  name: string;
  /** What it looks like: any whole number from 0 to 4294967295. */
  seed: number;
  risk: Risk;
}

export interface Cat extends CatTag {
  /** Its own wallet. */
  address: string;
  owner: string;
  /** One of the farm's own cats. */
  house: boolean;
  status: CatStatus;
  /** Resting (stop-loss or take-profit) until then; 0 when it is not. */
  restingUntil: number;
  chips: number;
  /** Chips put into it: its starter and every top-up. */
  put: number;
  /** Settled plays, those it won, and the chips staked and won in all. */
  plays: number;
  wins: number;
  staked: number;
  won: number;
  /** Its biggest payout. */
  best: number;
  copies: number;
  /** The cat it was copied from. */
  parent: CatTag | null;
  about: string;
  createdAt: number;
}

export interface CatPage extends Cat {
  strategy: Strategy;
  /** When it plays next; 0 when nothing is planned. */
  nextPlayAt: number;
  /** The visitor owns it. */
  mine: boolean;
  /** What its owner wrote: only ever sent to its owner, empty for everyone else. */
  instructions: string;
  /** Lamports in its wallet, waiting to become chips. */
  lamports: number;
}

/** `sending` is not on-chain yet, `open` waits for its draw, `failed` never took the stake. */
export type PlayStatus = 'sending' | 'open' | 'won' | 'lost' | 'failed';

export interface Play {
  id: number;
  cat: CatTag;
  game: Game;
  /** The round: days, hours or minutes since the Unix epoch, or the Guess round's number. */
  period: number;
  /** In words: `red`, `number 7`, `10 random numbers`, `ticket 12,345,678`. */
  bet: string;
  /** The roulette numbers it covers, or its ticket's numbers. */
  numbers: number[];
  stake: number;
  status: PlayStatus;
  payout: number;
  /** The number drawn; -1 until there is one. */
  drawn: number;
  at: number;
  settledAt: number;
  /** The bet's transaction. */
  signature: string;
}

export interface Farm {
  /** Cats that are not retired, those playing and those broke. */
  cats: number;
  playing: number;
  broke: number;
  owners: number;
  plays: number;
  staked: number;
  won: number;
  /** The biggest payout of the last 24 hours. */
  best: Play | null;
  /** The farm's own wallet. */
  address: string;
  lamports: number;
  /** Why nobody is betting right now; empty when all is well. */
  halted: string;
  /** Free starters left today, and the chips in one. */
  startersLeft: number;
  starterChips: number;
  /** Whether a text can become a strategy (the server has a Claude key). */
  writer: boolean;
  cluster: 'devnet' | 'localnet';
  /** The casino's site: `${casino}/${cat.address}` is a cat's page there. */
  casino: string;
  /** Settled plays a cat needs to be ranked. */
  minPlays: number;
}

export type Range = '24h' | '7d' | '30d' | 'all';

/** Up to 300 points, oldest first. `expected` is where the house's edge alone would have taken it. */
export interface History {
  points: { t: number; chips: number; expected: number }[];
  events: { t: number; chips: number; kind: 'starter' | 'top-up' | 'sold' }[];
}

export interface Ranked extends Cat {
  /** Its place, from 1; 0 while it has too few plays to rank. */
  rank: number;
  /** The same totals, within the range asked for. */
  period: { plays: number; wins: number; staked: number; won: number };
  /** Its chips over the range, up to 24 points, oldest first. */
  spark: number[];
}

export interface Market {
  ranked: Ranked[];
  /** Cats with too few plays to rank. */
  rookies: Ranked[];
}

/** The best cats of a range: chips won or lost since it began. */
export interface Race {
  cats: { cat: CatTag; points: { t: number; profit: number }[] }[];
}

export interface GameStats {
  game: Game;
  plays: number;
  wins: number;
  staked: number;
  won: number;
  best: Play | null;
  /** The house's edge: 0.02 keeps 2% of what is staked, over time. */
  edge: number;
  /** The smallest bet, or a ticket's price. */
  price: number;
  /** The latest draws the cats played in, newest first. */
  draws: { period: number; number: number; at: number; cats: number; staked: number; won: number }[];
  /** Up to 14 days, oldest first. */
  days: { t: number; staked: number; won: number }[];
}

export interface Session {
  address: string;
  cats: number;
  /** A free starter is left for this wallet today. */
  starter: boolean;
  /** Texts it can still turn into strategies today. */
  texts: number;
}

/** What `/api/live` pushes, one JSON object per message. */
export type LiveEvent =
  | { type: 'play'; play: Play }
  | { type: 'cat'; cat: Cat }
  | { type: 'round'; round: { game: Game; period: number; phase: 'spinning' | 'drawn'; number: number } };

export interface NewCat {
  strategy: Strategy;
  seed: number;
  /** Picks its name from the server's generator (`GET /api/names`). */
  nameSeed: number;
  /** The cat it copies. */
  parent?: number;
  instructions?: string;
  /** Asks for the farm's free chips. */
  starter: boolean;
}

/** The API's own words for what went wrong. */
export function apiError(error: unknown): string {
  const data = (error as { data?: { error?: string } })?.data;
  return data?.error || 'The farm did not answer. Try again in a moment.';
}

/**
 * GET  /api/farm                                    Farm
 * GET  /api/cats?owner=&limit=                      Cat[], the latest to play first
 * GET  /api/cats/:id                                CatPage
 * GET  /api/cats/:id/history?range=                 History
 * GET  /api/plays?cat=&game=&before=&limit=         Play[], newest first; `before` is a play's id
 * GET  /api/market?range=&game=&risk=&sort=         Market; sort is return, profit or wins
 * GET  /api/race?range=                             Race, five cats at most
 * GET  /api/games                                   GameStats[]
 * GET  /api/presets                                 Preset[]
 * GET  /api/names?n=                                { seed: number; name: string }[]
 * GET  /api/live                                    server-sent LiveEvents
 * GET  /api/session                                 Session, or null
 * POST /api/session/nonce  { address }              { message }: the text to sign
 * POST /api/session        { address, signature }   Session; the signature in base64
 * DELETE /api/session
 * POST /api/strategies     { text } or { strategy } Draft; a text needs a session
 * POST /api/cats           NewCat                   CatPage
 * PATCH /api/cats/:id      { paused?, strategy?, instructions? }   CatPage
 * POST /api/cats/:id/retire                         CatPage
 * Errors answer { error } with a 4xx or 5xx status.
 */
export type ApiRoutes = never;
