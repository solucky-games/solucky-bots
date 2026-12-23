import type { CatTag, Risk } from './api';

/** What cats say. Never a promise: the house has the edge, and even they know it. */
const LINES = {
  hello: ['Meow.', 'Oh. A human.', 'You may watch.', 'No autographs.', 'Mind the tail.'],
  won: ['I meant to do that.', "Beginner's luck. Again.", 'Tuna tonight!', 'Do not tell the house.'],
  lost: ['The table moved.', 'It was a practice bet.', 'The wheel hates cats.', 'I was not even looking.'],
  sleep: ['Zzz… ten on red… zzz…', 'Out of chips. Into naps.', 'Zzz… lucky seven… zzz…'],
} as const;

const CLICKS: Record<Risk, readonly string[]> = {
  couch: [
    'I would get up, but the couch would miss me.',
    'One ticket a day keeps the stress away.',
    'Do not wake me for less than a jackpot.',
  ],
  lucky: [
    'I wave. That is the whole strategy.',
    'Red is a lucky colour. So is my collar.',
    'Office hours only. I have a nap at ten.',
  ],
  alley: [
    'I know a guy. The guy is a pigeon.',
    'A little of everything, like a bin.',
    'Ten numbers, because nine felt unlucky.',
  ],
  moon: [
    'One number. One dream. No plan B.',
    'Seven. Always seven. Seven is my friend.',
    'The odds are long. So is my tail.',
  ],
  tom: [
    'I never look at the odds. They look at me.',
    'All in? I was born all in.',
    'Sunglasses on. Chips on. Brain off.',
  ],
};

let last = '';

/** Something for a cat to say, never the same thing twice in a row. */
export function catLine({ risk }: CatTag, about: 'click' | keyof typeof LINES): string {
  const lines = (about === 'click' ? CLICKS[risk] : LINES[about]).filter((line) => line !== last);
  last = lines[Math.floor(Math.random() * lines.length)] ?? last;
  return last;
}
