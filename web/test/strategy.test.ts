import { expect, test } from 'vitest';

import type { Strategy } from '../app/utils/api';
import { clamp, describe } from '../app/utils/strategy';

const calm: Strategy = {
  everyMinutes: 15,
  bet: 'random',
  numbers: [],
  count: 10,
  section: 'red',
  stake: 10,
  stakePercent: 0,
  progression: 'flat',
  hourlyTickets: 0,
  dailyTickets: 0,
  guesses: 0,
  stopLoss: 0,
  takeProfit: 0,
  fromHour: 0,
  toHour: 0,
};
const words = (s: Partial<Strategy>) =>
  Object.fromEntries(describe({ ...calm, ...s }).map(({ label, value }) => [label, value]));

test('clamp leaves settings within the limits alone', () => {
  expect(clamp(calm)).toEqual(calm);
  expect(clamp({ ...calm, stakePercent: 2.5 }).stakePercent).toBe(2.5);
  expect(clamp({ ...calm, everyMinutes: 0 }).everyMinutes).toBe(0);
});

test('clamp brings every setting back within its limits', () => {
  const wild = {
    everyMinutes: 2,
    count: 80,
    stake: 5,
    stakePercent: 90,
    hourlyTickets: 30,
    dailyTickets: -1,
    guesses: 7,
    stopLoss: 140,
    takeProfit: 5_000,
    fromHour: 24,
    toHour: -3,
  };
  expect(clamp({ ...calm, ...wild })).toMatchObject({
    everyMinutes: 5,
    count: 50,
    stake: 10,
    stakePercent: 25,
    hourlyTickets: 24,
    dailyTickets: 0,
    guesses: 1,
    stopLoss: 100,
    takeProfit: 1_000,
    fromHour: 23,
    toHour: 0,
  });
  expect(clamp({ ...calm, everyMinutes: 9_999, stake: Number.NaN, count: 2.6 })).toMatchObject({
    everyMinutes: 1_440,
    stake: 10,
    count: 3,
  });
});

test('clamp keeps up to 50 different numbers of the wheel, in order, and never none', () => {
  expect(clamp({ ...calm, bet: 'numbers', numbers: [21, 7, 7, 100, -1, 0] }).numbers).toEqual([0, 7, 21]);
  expect(clamp({ ...calm, bet: 'numbers', numbers: Array.from({ length: 99 }, (_, i) => i) }).numbers).toHaveLength(50);
  expect(clamp({ ...calm, bet: 'numbers', numbers: [] }).numbers).toHaveLength(1);
});

test('describe tells the roulette in words', () => {
  expect(words({})).toEqual({
    Roulette: 'Every 15 minutes',
    'Bets on': '10 random numbers, new ones each time',
    Odds: 'Wins about 10 spins in 100. A win pays 9.8 times the stake.',
    Stake: '10 chips',
    Hours: 'All day and night',
  });
  expect(words({ everyMinutes: 120, bet: 'numbers', numbers: [7, 13, 21], stakePercent: 2, stake: 50 })).toMatchObject({
    Roulette: 'Every 2 hours',
    'Bets on': '7, 13 and 21',
    Stake: '2% of its chips, at least 50',
  });
  expect(words({ bet: 'section', section: 'black', progression: 'martingale' })).toMatchObject({
    'Bets on': 'Black: the 49 even numbers, without 0',
    Odds: 'Wins about 49 spins in 100. A win pays 2 times the stake.',
    'After a loss': 'Doubles its stake',
  });
});

test('describe leaves out what does not apply', () => {
  expect(words({ everyMinutes: 0, hourlyTickets: 1, dailyTickets: 2, fromHour: 16, toHour: 2 })).toEqual({
    'Hourly lottery': 'One ticket a day, for the 20:00 UTC draw',
    'Daily lottery': '2 tickets a day',
    Hours: '16:00 to 2:00 UTC',
  });
  expect(words({ everyMinutes: 0 })).toEqual({ Plays: 'Nothing yet. It just naps.' });
});

test('describe names the hourly draws it can make', () => {
  const draws = (s: Partial<Strategy>) => words(s)['Hourly lottery'];
  expect(draws({ hourlyTickets: 6 })).toBe('6 draws spread over the day, ending with the 20:00 UTC one');
  expect(draws({ hourlyTickets: 24 })).toBe('A ticket for every draw, day and night');
  // Asleep at 20:00, its last draw is the last one of its hours.
  expect(draws({ hourlyTickets: 1, fromHour: 8, toHour: 12 })).toBe('One ticket a day, for the 12:00 UTC draw');
  expect(draws({ hourlyTickets: 3, fromHour: 22, toHour: 6 })).toContain('ending with the 6:00 UTC one');
  expect(draws({ hourlyTickets: 9, fromHour: 8, toHour: 12 })).toBe('A ticket for every draw in its hours: 4 a day');
});
