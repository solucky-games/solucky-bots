/**
 * The charts' geometry, with no page in it. Shapes are drawn in a box of 100
 * by 100, y pointing down, that each chart stretches over its plot.
 */
export type XY = readonly [x: number, y: number];

/** Puts `from`…`to` on `a`…`b`. Without a range, everything lands in the middle. */
export const scale =
  (from: number, to: number, a = 0, b = 100) =>
  (value: number) =>
    from === to ? (a + b) / 2 : a + ((value - from) / (to - from)) * (b - a);

/** Round values around `low`…`high`, a step of 1, 2 or 5 times a power of ten apart: about `count` steps, whole chips. */
export function ticks(low: number, high: number, count = 4): number[] {
  // A flat line still needs room around it.
  if (low === high) return ticks(low - 1, high + 1, count);
  const rough = (high - low) / count;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = Math.max(1, power * ([1, 2, 5].find((n) => n * power >= rough) ?? 10));
  const first = Math.floor(low / step);
  const length = Math.ceil(high / step) - first + 1;
  return Array.from({ length }, (_, i) => (first + i) * step);
}

const HOUR = 3_600;
const DAY = 24 * HOUR;
const STEPS = [HOUR / 4, HOUR, 2 * HOUR, 4 * HOUR, 6 * HOUR, 12 * HOUR, DAY, 2 * DAY, 7 * DAY, 14 * DAY, 28 * DAY];

/** Times between `from` and `to` that read well (whole hours, or midnights), `count` steps of them at most, in the visitor's time zone. */
export function timeTicks(from: number, to: number, count = 7): number[] {
  const step = STEPS.find((s) => (to - from) / s <= count) ?? Math.ceil((to - from) / count / DAY) * DAY;
  const midnight = new Date(from * 1000);
  midnight.setHours(0, 0, 0, 0);
  const at = (i: number) => {
    if (step < DAY) return midnight.getTime() / 1000 + i * step;
    // By the calendar: a day is 23 or 25 hours long when the clocks change.
    return new Date(midnight).setDate(midnight.getDate() + (i * step) / DAY) / 1000;
  };
  const times: number[] = [];
  for (let i = 0; at(i) <= to; i++) if (at(i) >= from) times.push(at(i));
  return times;
}

const hours = new Intl.DateTimeFormat('en-US', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
const days = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' });

/** A tick's label: `14:00`, or the new day (`Dec 23`) at midnight. */
export function tickLabel(t: number): string {
  const at = new Date(t * 1000);
  return (at.getHours() || at.getMinutes() ? hours : days).format(at);
}

const utcDays = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });

/** `Dec 23`, for a day that began at midnight UTC. */
export const dayLabel = (t: number) => utcDays.format(t * 1000);

/** `Dec 23, 14:05` */
export const timeLabel = (t: number) => `${days.format(t * 1000)}, ${hours.format(t * 1000)}`;

const round = (n: number) => Math.round(n * 100) / 100;

/** A line that holds each value until the next: a bankroll only moves when a play settles. */
export const stepPath = (points: readonly XY[]) =>
  points.map(([x, y], i) => (i ? `H${round(x)}V${round(y)}` : `M${round(x)},${round(y)}`)).join('');

/** The same line, closed down to `base`. */
export const areaPath = (points: readonly XY[], base = 100) =>
  points.length ? `${stepPath(points)}V${round(base)}H${round(points[0]![0])}Z` : '';

/** The index of the value closest to `x`; -1 when there is none. */
export function nearest(values: readonly number[], x: number): number {
  const far = values.map((value) => Math.abs(value - x));
  return far.indexOf(Math.min(...far));
}

/** Moves labels apart: each keeps `gap` to itself, in the same order, inside 0…100. */
export function spread(values: readonly number[], gap: number): number[] {
  const placed = [...values];
  const order = values.map((_, i) => i).sort((a, b) => values[a]! - values[b]!);
  let edge = gap / 2;
  for (const i of order) {
    placed[i] = Math.max(placed[i]!, edge);
    edge = placed[i]! + gap;
  }
  edge = 100 - gap / 2;
  for (const i of order.reverse()) {
    placed[i] = Math.min(placed[i]!, edge);
    edge = placed[i]! - gap;
  }
  return placed;
}
