import type { Section, Strategy } from '~/utils/api';

import { GAME_INFO, num } from './format';

/** The least and the most of each setting, as the server checks them. */
export const LIMITS = {
  everyMinutes: [5, 1_440],
  numbers: [1, 50],
  count: [1, 50],
  stake: [10, 1_000],
  stakePercent: [0, 25],
  hourlyTickets: [0, 24],
  dailyTickets: [0, 5],
  guesses: [0, 1],
  stopLoss: [0, 100],
  takeProfit: [0, 1_000],
  fromHour: [0, 23],
  toHour: [0, 23],
} as const satisfies Partial<Record<keyof Strategy, readonly [number, number]>>;

/** The roulette's sections, as the casino's table has them: 0 is in none. */
export const SECTIONS: Record<Section, { name: string; covers: string; count: number }> = {
  red: { name: 'Red', covers: 'the 50 odd numbers', count: 50 },
  black: { name: 'Black', covers: 'the 49 even numbers, without 0', count: 49 },
  low: { name: '1 to 49', covers: 'the low half, without 0', count: 49 },
  high: { name: '50 to 99', covers: 'the high half', count: 50 },
  first: { name: '1 to 33', covers: 'the first third', count: 33 },
  middle: { name: '34 to 66', covers: 'the middle third', count: 33 },
  last: { name: '67 to 99', covers: 'the last third', count: 33 },
};

const fit = (n: number, [min, max]: readonly [number, number]) => Math.min(max, Math.max(min, Math.round(n) || 0));

/** The settings within their limits. A roulette that plays no number of its own gets a lucky one. */
export function clamp(s: Strategy): Strategy {
  const numbers = [...new Set(s.numbers)]
    .filter((n) => Number.isInteger(n) && n >= 0 && n <= 99)
    .slice(0, LIMITS.numbers[1])
    .sort((a, b) => a - b);
  return {
    ...s,
    everyMinutes: s.everyMinutes > 0 ? fit(s.everyMinutes, LIMITS.everyMinutes) : 0,
    numbers: s.bet === 'numbers' && !numbers.length ? [7] : numbers,
    count: fit(s.count, LIMITS.count),
    stake: fit(s.stake, LIMITS.stake),
    // The one setting that takes a decimal: 2.5% of its chips.
    stakePercent: fit(s.stakePercent * 10, [0, 250]) / 10,
    hourlyTickets: fit(s.hourlyTickets, LIMITS.hourlyTickets),
    dailyTickets: fit(s.dailyTickets, LIMITS.dailyTickets),
    guesses: fit(s.guesses, LIMITS.guesses),
    stopLoss: fit(s.stopLoss, LIMITS.stopLoss),
    takeProfit: fit(s.takeProfit, LIMITS.takeProfit),
    fromHour: fit(s.fromHour, LIMITS.fromHour),
    toHour: fit(s.toHour, LIMITS.toHour),
  };
}

/** It plays nothing at all: the server would send such a cat to the roulette. */
export const idle = (s: Strategy) => !s.everyMinutes && !s.hourlyTickets && !s.dailyTickets && !s.guesses;

/** It plays in this hour of UTC. */
export const awake = ({ fromHour, toHour }: Pick<Strategy, 'fromHour' | 'toHour'>, hour: number) =>
  fromHour === toHour || (hour - fromHour + 24) % 24 < (toHour - fromHour + 24) % 24;

/** `Every 15 minutes`, `Every 2 hours`, `Once a day` */
export function every(minutes: number): string {
  if (minutes === 1_440) return 'Once a day';
  if (minutes % 60) return `Every ${minutes} minutes`;
  return minutes === 60 ? 'Every hour' : `Every ${minutes / 60} hours`;
}

/** What its roulette bets can expect: they win as often as they cover numbers, and pay 98 in all for 100 covered. */
export function odds(s: Strategy): string {
  const covered = s.bet === 'section' ? SECTIONS[s.section].count : s.bet === 'numbers' ? s.numbers.length : s.count;
  return `Wins about ${covered} spin${covered === 1 ? '' : 's'} in 100. A win pays ${+(98 / covered).toFixed(2)} times the stake.`;
}

/**
 * The hourly draws it buys a ticket for, as the server spreads them: over the
 * hours it plays, the last at 20:00 UTC, where the cats meet, if it is awake.
 */
export function hourly(s: Strategy): string {
  const open = Array.from({ length: 24 }, (_, i) => (21 + i) % 24).filter((draw) => awake(s, (draw + 23) % 24));
  const last = `${open.at(-1)}:00 UTC`;
  if (s.hourlyTickets === 1) return `One ticket a day, for the ${last} draw`;
  if (s.hourlyTickets < open.length) return `${s.hourlyTickets} draws spread over the day, ending with the ${last} one`;
  return open.length === 24 ? 'A ticket for every draw, day and night' : `A ticket for every draw in its hours: ${open.length} a day`;
}

/** `8:00 to 22:00 UTC`, `All day and night` */
export const hours = ({ fromHour, toHour }: Pick<Strategy, 'fromHour' | 'toHour'>) =>
  fromHour === toHour ? 'All day and night' : `${fromHour}:00 to ${toHour}:00 UTC`;

const list = new Intl.ListFormat('en-GB');

function picks(s: Strategy): string {
  const many = s.count > 1;
  switch (s.bet) {
    case 'numbers': {
      const shown = s.numbers.length > 12 ? s.numbers.slice(0, 10) : s.numbers;
      const more = s.numbers.length - shown.length;
      return list.format([...shown.map(String), ...(more ? [`${more} more`] : [])]);
    }
    case 'section':
      return `${SECTIONS[s.section].name}: ${SECTIONS[s.section].covers}`;
    case 'random':
      return many ? `${s.count} random numbers, new ones each time` : '1 random number, a new one each time';
    case 'hot':
      return many ? `The ${s.count} numbers drawn the most lately` : 'The number drawn the most lately';
    case 'cold':
      return many ? `The ${s.count} numbers drawn the least lately` : 'The number drawn the least lately';
  }
}

/** The settings in words, only those that apply, for StrategyList. */
export function describe(s: Strategy): { label: string; value: string; icon: string }[] {
  if (idle(s)) return [{ label: 'Plays', value: 'Nothing yet. It just naps.', icon: 'i-lucide-cat' }];
  const rows: { label: string; value: string; icon: string }[] = [];
  const add = (label: string, value: string, icon: string) => rows.push({ label, value, icon });

  if (s.everyMinutes) {
    add(GAME_INFO.roulette.name, every(s.everyMinutes), GAME_INFO.roulette.icon);
    add('Bets on', picks(s), 'i-lucide-hash');
    add('Odds', odds(s), 'i-lucide-percent');
    const least = num(s.stake);
    add('Stake', s.stakePercent ? `${s.stakePercent}% of its chips, at least ${least}` : `${least} chips`, 'i-lucide-coins');
    if (s.progression !== 'flat')
      add(s.progression === 'martingale' ? 'After a loss' : 'After a win', 'Doubles its stake', 'i-lucide-chevrons-up');
  }
  if (s.hourlyTickets) add(GAME_INFO.hourly.name, hourly(s), GAME_INFO.hourly.icon);
  if (s.dailyTickets)
    add(GAME_INFO.daily.name, `${s.dailyTickets} ticket${s.dailyTickets === 1 ? '' : 's'} a day`, GAME_INFO.daily.icon);
  if (s.guesses) add(GAME_INFO.guess.name, 'One guess a day', GAME_INFO.guess.icon);
  if (s.stopLoss)
    add('Bad day', `Rests until tomorrow once it lost ${s.stopLoss}% of the day’s first chips`, 'i-lucide-shield');
  if (s.takeProfit) add('Good day', `Rests until tomorrow once it won ${s.takeProfit}%`, 'i-lucide-party-popper');
  add('Hours', hours(s), 'i-lucide-moon');
  return rows;
}
