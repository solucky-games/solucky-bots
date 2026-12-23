import type { CatTag, Risk } from './api';

/** What cats say. Never a promise: the house has the edge, and even they know it. */
const LINES = {
  hello: ['Meow.', 'Oh. A human.', 'You may watch.'],
  won: ['I meant to do that.'],
  lost: ['The table moved.'],
  sleep: ['Zzz… ten on red… zzz…'],
} as const;

const CLICKS: Record<Risk, readonly string[]> = {
  couch: ['I would get up, but the couch would miss me.'],
  lucky: ['I wave. That is the whole strategy.'],
  alley: ['I know a guy. The guy is a pigeon.'],
  moon: ['One number. One dream. No plan B.'],
  tom: ['I never look at the odds. They look at me.'],
};

let last = '';

/** Something for a cat to say, never the same thing twice in a row. */
export function catLine({ risk }: CatTag, about: 'click' | keyof typeof LINES): string {
  const lines = (about === 'click' ? CLICKS[risk] : LINES[about]).filter((line) => line !== last);
  last = lines[Math.floor(Math.random() * lines.length)] ?? last;
  return last;
}
