import type { Game, Risk } from '~/utils/api';

/** What the pages call each game and each kind of cat. */
export const GAME_INFO: Record<Game, { name: string; icon: string; unit: string }> = {
  roulette: { name: 'Roulette', icon: 'i-lucide-disc-3', unit: 'bet' },
  hourly: { name: 'Hourly lottery', icon: 'i-lucide-clock', unit: 'ticket' },
  daily: { name: 'Daily lottery', icon: 'i-lucide-sun', unit: 'ticket' },
  guess: { name: 'Guess the number', icon: 'i-lucide-target', unit: 'guess' },
};

export const RISK_INFO: Record<
  Risk,
  { name: string; icon: string; color: 'tertiary' | 'success' | 'info' | 'secondary' | 'error' }
> = {
  couch: { name: 'Couch potato', icon: 'i-lucide-sofa', color: 'tertiary' },
  lucky: { name: 'Lucky cat', icon: 'i-lucide-clover', color: 'success' },
  alley: { name: 'Alley cat', icon: 'i-lucide-cat', color: 'info' },
  moon: { name: 'Moon cat', icon: 'i-lucide-moon', color: 'secondary' },
  tom: { name: 'Tomcat', icon: 'i-lucide-flame', color: 'error' },
};

const whole = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 });
const short = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 });

/** `12,345` */
export const num = (n: number) => whole.format(n);
/** `12.3K`, for tight places. */
export const compact = (n: number) => (Math.abs(n) < 10_000 ? whole.format(n) : short.format(n));
/** `+120`, `−45`, `0`, with a real minus sign. */
export const signed = (n: number) => (n > 0 ? `+${num(n)}` : n < 0 ? `−${num(-n)}` : '0');
/** `+4.2%` from 0.042. */
export function signedPercent(x: number, digits = 1): string {
  const text = `${Math.abs(x * 100).toFixed(digits)}%`;
  return Number.parseFloat(text) === 0 ? text : `${x > 0 ? '+' : '−'}${text}`;
}
/** `◎1.234` from lamports. */
export const sol = (lamports: number, digits = 3) => `◎${(lamports / 1e9).toFixed(digits)}`;
/** What came back for each chip staked, less that chip: −0.02 lost 2%. */
export const returnOf = ({ staked, won }: { staked: number; won: number }) => (staked ? won / staked - 1 : 0);

/** `4zMM…9kPq` */
export const shortAddress = (address: string) => `${address.slice(0, 4)}…${address.slice(-4)}`;

/** `just now`, `3 min ago`, `2 h ago`, `5 d ago` */
export function ago(t: number, now = Date.now() / 1000): string {
  const s = Math.max(0, now - t);
  if (s < 45) return 'just now';
  if (s < 3_600) return `${Math.max(1, Math.round(s / 60))} min ago`;
  if (s < 86_400) return `${Math.round(s / 3_600)} h ago`;
  return `${Math.round(s / 86_400)} d ago`;
}

/** `in 4 min`, `in 3 h`; `now` once it is due. */
export function until(t: number, now = Date.now() / 1000): string {
  const s = t - now;
  if (s <= 0) return 'now';
  if (s < 60) return 'in under a minute';
  if (s < 3_600) return `in ${Math.round(s / 60)} min`;
  return `in ${Math.round(s / 3_600)} h`;
}

/** A round in words: its date, its hour or its minute in UTC, or `round 3` of Guess. */
export function roundName(game: Game, period: number): string {
  if (game === 'guess') return `round ${period}`;
  const seconds = { daily: 86_400, hourly: 3_600, roulette: 60 }[game];
  const iso = new Date(period * seconds * 1000).toISOString();
  return game === 'daily' ? iso.slice(0, 10) : `${iso.slice(5, 10)} ${iso.slice(11, 16)} UTC`;
}

/** A transaction or an address on Solana's explorer. */
export const explorer = (kind: 'tx' | 'address', id: string, cluster: 'devnet' | 'localnet' = 'devnet') =>
  `https://explorer.solana.com/${kind}/${id}?cluster=${
    cluster === 'devnet' ? 'devnet' : `custom&customUrl=${encodeURIComponent('http://127.0.0.1:8899')}`
  }`;
