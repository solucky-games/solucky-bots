import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';

import { areaPath, nearest, scale, spread, stepPath, tickLabel, ticks, timeLabel, timeTicks } from '../app/utils/chart';

const at = (iso: string) => new Date(iso).getTime() / 1000;

describe('scale', () => {
  it('stretches, flips and centers what has no range', () => {
    expect(scale(500, 1_500)(1_000)).toBe(50);
    expect(scale(0, 10, 100, 0)(10)).toBe(0);
    expect(scale(7, 7)(7)).toBe(50);
  });
});

describe('ticks', () => {
  it('steps by 1, 2 or 5 times a power of ten, around both ends', () => {
    expect(ticks(0, 1_000)).toEqual([0, 500, 1_000]);
    expect(ticks(130, 960)).toEqual([0, 500, 1_000]);
    expect(ticks(-140, 610)).toEqual([-200, 0, 200, 400, 600, 800]);
    expect(ticks(0, 7)).toEqual([0, 2, 4, 6, 8]);
  });

  it('keeps whole chips, gives a flat line room, and has nothing for nothing', () => {
    expect(ticks(500, 501)).toEqual([500, 501]);
    expect(ticks(500, 500)).toEqual([499, 500, 501]);
    expect(ticks(0, 0)).toEqual([-1, 0, 1]);
    expect(ticks(Math.min(), Math.max())).toEqual([]);
  });
});

describe('time ticks', () => {
  beforeAll(() => void vi.stubEnv('TZ', 'Europe/Madrid'));
  afterAll(() => void vi.unstubAllEnvs());

  it('marks hours over a day, and the new day at midnight', () => {
    const labels = timeTicks(at('2026-12-22T18:20:00Z'), at('2026-12-23T18:20:00Z')).map(tickLabel);
    expect(labels).toEqual(['20:00', 'Dec 23', '04:00', '08:00', '12:00', '16:00']);
  });

  it('marks midnights over days, through a change of the clocks', () => {
    const labels = timeTicks(at('2026-10-20T09:00:00Z'), at('2026-10-27T09:00:00Z')).map(tickLabel);
    expect(labels).toEqual(['Oct 21', 'Oct 22', 'Oct 23', 'Oct 24', 'Oct 25', 'Oct 26', 'Oct 27']);
  });

  it('never crowds the axis, however long the range', () => {
    for (const range of [60, 5_400, 86_400, 3 * 86_400, 30 * 86_400, 400 * 86_400]) {
      const times = timeTicks(at('2026-01-05T10:07:00Z'), at('2026-01-05T10:07:00Z') + range);
      expect(times.length).toBeLessThanOrEqual(8);
      expect(new Set(times).size).toBe(times.length);
    }
    expect(timeTicks(at('2026-12-23T10:07:00Z'), at('2026-12-23T10:07:00Z'))).toEqual([]);
    expect(timeLabel(at('2026-12-23T08:05:00Z'))).toBe('Dec 23, 09:05');
  });
});

describe('paths', () => {
  it('holds each value until the next', () => {
    expect(stepPath([[0, 50], [40, 20], [100, 33.333]])).toBe('M0,50H40V20H100V33.33');
    expect(areaPath([[0, 50], [100, 20]])).toBe('M0,50H100V20V100H0Z');
  });

  it('draws a point as a point, and nothing for nothing', () => {
    expect(stepPath([[50, 50]])).toBe('M50,50');
    expect(areaPath([[50, 50]])).toBe('M50,50V100H50Z');
    expect(stepPath([])).toBe('');
    expect(areaPath([])).toBe('');
  });
});

describe('nearest', () => {
  it('finds the closest value', () => {
    expect(nearest([0, 10, 40], 24)).toBe(1);
    expect(nearest([0, 10, 40], 99)).toBe(2);
    expect(nearest([5], -100)).toBe(0);
    expect(nearest([], 3)).toBe(-1);
  });
});

describe('spread', () => {
  it('leaves labels that are far enough apart where they are', () => {
    expect(spread([80, 20, 50], 15)).toEqual([80, 20, 50]);
  });

  it('parts the others, in order and inside the plot', () => {
    for (const values of [[50, 50, 50, 50, 50], [100, 99, 98], [0, 0, 1], [3], []]) {
      const placed = spread(values, 15);
      const sorted = [...placed].sort((a, b) => a - b);
      sorted.forEach((y, i) => {
        expect(y).toBeGreaterThanOrEqual(7.5);
        expect(y).toBeLessThanOrEqual(92.5);
        if (i) expect(y - sorted[i - 1]!).toBeGreaterThanOrEqual(15 - 1e-9);
      });
      values.forEach((a, i) => values.forEach((b, j) => a < b && expect(placed[i]!).toBeLessThan(placed[j]!)));
    }
  });
});
