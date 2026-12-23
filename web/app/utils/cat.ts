import type { Cat, Risk } from './api';

/** What a cat shows: `happy` and `sad` last a moment, after a play. */
export type Mood = 'idle' | 'happy' | 'sad' | 'sleep';

/** Asleep while it does not play. */
export const moodOf = ({ status, restingUntil }: Cat): Mood =>
  ['broke', 'paused', 'new', 'retired'].includes(status) || restingUntil * 1000 > Date.now() ? 'sleep' : 'idle';

/** Numbers from 0 to 1 that look random: a seed always gives the same ones. */
export function mulberry32(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const SNOW = '#fff8ef';
const COAL = '#38344a';
/** The lines of a face, and the red of a lucky cat's ears and paws. */
export const CAT_INK = '#2c2438';
export const CAT_RED = '#e4304a';

/** Each coat's fur: the base, its markings, and a calico's second patches. */
const FURS = {
  solid: [
    [SNOW],
    [COAL],
    ['#f3a257'],
    ['#a3aec4'],
    ['#fbdcab'],
    ['#f9a9c9'],
    ['#96e0ca'],
    ['#93cbf5'],
    ['#bda8f5'],
    ['#e8505b'],
  ],
  tabby: [
    ['#f6ab62', '#cc6420'],
    ['#c3c9d8', '#626b85'],
    ['#c2956a', '#64402a'],
    ['#fbe3bd', '#d3a263'],
    ['#8d9dbd', '#404a6b'],
    ['#fbb6d0', '#dd6d9b'],
  ],
  calico: [
    [SNOW, '#f2933c', COAL],
    [SNOW, '#f6cb95', '#93a0ba'],
    [SNOW, '#c58757', '#54392e'],
  ],
  tuxedo: [
    [COAL, SNOW],
    ['#8b97b3', SNOW],
    ['#6d4a3b', '#fdeed8'],
    ['#3b4a80', SNOW],
  ],
  tortoiseshell: [
    [COAL, '#e0812f'],
    ['#7f8ba6', '#f3c899'],
    ['#5a3b2c', '#e5a552'],
  ],
  spotted: [
    ['#ecb76b', '#74452a'],
    ['#d6dbe8', '#505872'],
    ['#fbead2', '#96634a'],
  ],
  points: [
    ['#faebd5', '#64463a'],
    ['#f3eff0', '#7e8cab'],
    ['#fdf0dd', '#ec8f48'],
    ['#f8eef5', '#ac92c6'],
  ],
  van: [
    [SNOW, '#f2933c'],
    [SNOW, COAL],
    [SNOW, '#93a0ba'],
    [SNOW, '#b1784f'],
  ],
} as const satisfies Record<string, readonly (readonly string[])[]>;

export type Coat = keyof typeof FURS;
export const COATS = Object.keys(FURS) as Coat[];

/** Rare looks: one cat in `odds` has each, and none has two. */
export const EXTRAS = [
  { extra: 'gold', odds: 100, label: 'Solid gold' },
  { extra: 'galaxy', odds: 60, label: 'Galaxy coat' },
  { extra: 'odd', odds: 40, label: 'Odd eyes' },
  { extra: 'nick', odds: 60, label: 'Nicked ear' },
  { extra: 'patch', odds: 60, label: 'Eye patch' },
] as const;

const EYES = ['#5fd08a', '#f7bd2f', '#48aef5', '#e58432', '#45d6cf', '#a5d84b'] as const;
const COLLARS = ['#e02440', '#e02440', '#e02440', '#8a3ffc', '#f0308f', '#12a5c4', '#1f9d63'] as const;

/** What a seed looks like. Sizes are against a plain cat's. */
export interface Traits {
  coat: Coat;
  fur: { base: string; mark: string; patch: string };
  /** The eye on the left of a picture, then the right one. */
  eyes: [string, string];
  eyeShape: 'round' | 'almond' | 'sleepy' | 'bead';
  ear: number;
  girth: number;
  head: number;
  size: number;
  tail: 'up' | 'curl' | 'fluffy' | 'bob';
  collar: string;
  /** Where the raised paw is in a picture: 1 on the right, -1 on the left. */
  side: 1 | -1;
  extra: (typeof EXTRAS)[number]['extra'] | '';
}

export function traits(seed: number): Traits {
  const next = mulberry32(seed);
  const pick = <T>(from: readonly T[]) => from[Math.floor(next() * from.length)]!;
  const between = (low: number, high: number) => low + (high - low) * next();

  let roll = next();
  const extra = EXTRAS.find(({ odds }) => (roll -= 1 / odds) < 0)?.extra ?? '';
  const coat = pick(COATS);
  const [base, mark = base, patch = mark] = pick<readonly string[]>(FURS[coat]) as [string, string?, string?];
  // Siamese-like cats have blue eyes; a cat with odd ones has a blue one.
  const eye = coat === 'points' ? EYES[2] : pick(EYES);
  return {
    coat,
    fur: { base, mark, patch },
    eyes: extra === 'odd' ? ['#48aef5', eye === '#48aef5' ? '#f7bd2f' : eye] : [eye, eye],
    eyeShape: pick(['round', 'round', 'almond', 'sleepy', 'bead'] as const),
    ear: between(0.82, 1.2),
    girth: between(0.9, 1.16),
    head: between(0.95, 1.07),
    size: between(0.86, 1.04),
    tail: pick(['up', 'curl', 'fluffy', 'bob'] as const),
    collar: pick(COLLARS),
    side: next() < 0.5 ? 1 : -1,
    extra,
  };
}

/** What makes a cat rare, or nothing. */
export function rarity(seed: number): string {
  const { extra } = traits(seed);
  return EXTRAS.find((rare) => rare.extra === extra)?.label ?? '';
}

/** The square a cat's picture shows, in the cat's units: the height of its middle, and its side. */
export const CAT_FRAME: Record<Risk, [middle: number, side: number]> = {
  couch: [1.24, 2.88],
  lucky: [1.13, 2.74],
  alley: [1.12, 2.74],
  moon: [1.18, 2.84],
  tom: [1.12, 2.74],
};

/**
 * The same cat drawn flat, as an image's address: for tiny sizes, while the 3D
 * one loads, and without WebGL. In hundredths of the cat's units, y up, with
 * the raised paw on the right (turned over for the others).
 */
export function catSvg(seed: number, risk: Risk): string {
  const { coat, fur, eyes, eyeShape, ear, girth, tail, collar, side: s, extra } = traits(seed);
  const [middle, side] = CAT_FRAME[risk];
  const plain = extra !== 'gold' && extra !== 'galaxy';
  const base = extra === 'gold' ? '#f3b224' : extra === 'galaxy' ? 'url(#g)' : fur.base;
  const tips = plain && (coat === 'points' || coat === 'van') ? fur.mark : base;
  const paws = plain && (coat === 'points' || coat === 'tuxedo') ? fur.mark : base;

  const oval = (x: number, y: number, rx: number, ry: number, fill: string) =>
    `<ellipse cx="${x}" cy="${y}" rx="${rx}" ry="${ry}" fill="${fill}"/>`;
  const shape = (d: string, fill: string) => `<path d="${d}" fill="${fill}"/>`;
  const line = (d: string, color: string, width: number) =>
    `<path d="${d}" fill="none" stroke="${color}" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round"/>`;
  const both = (draw: (x: 1 | -1) => string) => draw(-1) + draw(1);

  const markings = !plain
    ? ''
    : {
        solid: '',
        tabby:
          line('M0 193V172M-18 190l3-17M18 190l-3-17', fur.mark, 8) +
          both((x) =>
            line(
              `M${x * 63} 142l${-x * 17}-3M${x * 60} 124l${-x * 15} 0M${x * 60} 60l${-x * 22}-6M${x * 66} 36l${-x * 20}-4`,
              fur.mark,
              8,
            ),
          ),
        calico:
          oval(34, 176, 34, 26, fur.mark) +
          oval(-44, 160, 24, 32, fur.patch) +
          oval(42, 52, 26, 24, fur.patch) +
          oval(-46, 34, 26, 30, fur.mark),
        tuxedo: oval(0, 52, 34, 58, fur.mark) + oval(0, 118, 28, 22, fur.mark),
        tortoiseshell:
          oval(-30, 170, 30, 20, fur.mark) +
          oval(38, 128, 26, 16, fur.mark) +
          oval(40, 66, 20, 26, fur.mark) +
          oval(-42, 34, 24, 22, fur.mark),
        spotted: (
          [
            [-34, 182],
            [4, 186],
            [36, 174],
            [54, 148],
            [-55, 142],
            [48, 66],
            [58, 40],
            [-48, 62],
            [-60, 34],
          ] as const
        )
          .map(([x, y]) => oval(x, y, 7, 6, fur.mark))
          .join(''),
        points: oval(0, 127, 36, 28, fur.mark),
        van: both((x) => shape(`M${x * 5} 194Q${x * 10} 166 ${x * 58} 166Q${x * 42} 194 ${x * 5} 194`, fur.mark)),
      }[coat];

  const eye = (x: 1 | -1) => {
    // Turned over, the picture's left eye is on the right.
    const color = eyes[x * s < 0 ? 0 : 1];
    const shut =
      eyeShape === 'sleepy' ? shape(`M${x * 24 - 18} 146a18 18 0 0 1 36 0z`, plain ? fur.base : '#6b4ab8') : '';
    if (extra === 'patch' && x < 0) return line('M-64 140L52 178', CAT_INK, 4) + oval(-24, 145, 19, 18, CAT_INK);
    const flat = eyeShape === 'almond' ? 0.78 : 1;
    const glint = oval(x * 24 - 4, 150, 4, 4, '#fff');
    return eyeShape === 'bead'
      ? oval(x * 24, 145, 10, 10, CAT_INK) + glint
      : oval(x * 24, 145, 16, 16 * flat, CAT_INK) +
          oval(x * 24, 145, 14, 14 * flat, color) +
          oval(x * 24, 145, 6, 10 * flat, CAT_INK) +
          glint +
          shut;
  };

  const tailWay = {
    up: 'M-30 16C-90 0-112 34-96 66S-104 92-102 102',
    fluffy: 'M-30 16C-90 4-112 50-88 98',
    curl: 'M-30 16C-80 0-112 8-92 20',
    bob: 'M-40 20L-66 36',
  }[tail];
  const collarLine = (color: string) => line(`M${-40 * girth} 92Q0 78 ${40 * girth} 92`, color, 10);
  const bell = oval(0, 82, 10, 10, '#f5b820') + line('M-6 79H6', '#7a4508', 2);
  const sofa = '#1297ad';
  const wears = {
    couch: {
      behind: `<rect x="-98" y="-10" width="196" height="116" rx="16" fill="${sofa}"/><rect x="-82" y="18" width="164" height="68" rx="10" fill="#35c3d1"/><rect x="-96" y="-22" width="192" height="30" rx="8" fill="${sofa}"/>`,
      over: collarLine(collar) + bell,
      front: both((x) => `<rect x="${x * 98 - 16}" y="-22" width="32" height="66" rx="13" fill="#0f8398"/>`),
    },
    lucky: {
      behind: '',
      over: collarLine(collar) + bell,
      front:
        oval(-42, 40, 27, 36, '#f5b820') +
        oval(-42, 40, 21, 29, '#e09c12') +
        line('M-42 32a8 8 0 1 0 .1 0', '#b4530a', 3) +
        [30, 120, 210, 300]
          .map(
            (a) =>
              `<path d="M0 0C-5 8-16 13-12 23C-9 30-1 29 0 23C1 29 9 30 12 23C16 13 5 8 0 0" fill="#23b866" transform="translate(2 205)rotate(${a})"/>`,
          )
          .join(''),
    },
    alley: {
      behind: '',
      over:
        shape(`M${-44 * girth} 100Q0 84 ${44 * girth} 100L2 46Z`, '#2f6df0') +
        oval(-14, 82, 3, 3, '#fff') +
        oval(14, 82, 3, 3, '#fff') +
        oval(0, 66, 3, 3, '#fff'),
      front:
        line('M2 118L58 128M24 131L27 114M35 133L38 116M46 134L49 119', '#fff', 4) +
        shape('M58 128l13 9-2-18z', '#fff') +
        oval(3, 190, 46, 18, '#46507a') +
        oval(3, 178, 34, 7, '#39426a'),
    },
    moon: {
      behind: line('M-79 145L-90 218', '#c9d3e6', 3) + oval(-90, 222, 7, 7, '#ff5fc0'),
      over:
        '<rect x="-20" y="54" width="40" height="26" rx="5" fill="#f1f3fb"/>' +
        oval(-11, 68, 3.5, 3.5, CAT_RED) +
        oval(0, 68, 3.5, 3.5, '#ffc531') +
        oval(11, 68, 3.5, 3.5, '#35c3d1'),
      front:
        `<path d="M-77 145a77 77 0 1 0 154 0a77 77 0 1 0-154 0M-58 145a58 58 0 1 1 116 0a58 58 0 1 1-116 0" fill="#f1f3fb"/>` +
        line('M-60 145a60 60 0 1 0 120 0a60 60 0 1 0-120 0', '#ff8a2b', 8) +
        line('M-46 160A48 48 0 0 1-22 188', '#fff', 4),
    },
    tom: {
      behind: '',
      over: line(`M${-46 * girth} 98Q0 54 ${46 * girth} 98`, '#f5b820', 7) + oval(0, 60, 12, 12, '#f5b820'),
      front:
        shape('M-60 162H60V154H50V140H43V133H14V140H7V154H-7V140H-14V133H-43V140H-50V154H-60Z', '#120e1c') +
        shape('M-43 154h7v-7h7v7h7v7h-21zM14 154h7v-7h7v7h7v7H14z', '#fff'),
    },
  }[risk];
  const helmet = risk === 'moon';
  const [earFur, earIn] = helmet ? ['#f1f3fb', '#ff8a2b'] : [tips, CAT_RED];
  const k = helmet ? 1 : ear;
  const up = helmet ? 14 : 0;

  const cat = `
${line(tailWay, tips, { up: 18, curl: 18, fluffy: 30, bob: 28 }[tail])}
${shape(`M${-65 * girth} 12C${-76 * girth} 50-46 84-36 112H36C46 84 ${76 * girth} 50 ${65 * girth} 12Q40 0 0 0T${-65 * girth} 12`, base)}
<g clip-path="url(#b)">${markings}</g>
${wears.over}
${line('M-40 80L-25 48', coat === 'points' ? base : paws, 26)}${line('M46 84L84 143', base, 26)}${oval(88, 150, 18, 18, paws)}${oval(88, 147, 8, 7, CAT_RED)}
${both((x) => oval(x * 40, 20, 20, 22, paws) + oval(x * 43, 16, 9, 8, CAT_RED) + oval(x * 36, 30, 3.5, 3.5, CAT_RED) + oval(x * 48, 30, 3.5, 3.5, CAT_RED))}
${both((x) => line(`M${x * 14} ${176 + up}L${x * (40 + 8 * k)} ${182 + 34 * k + up}L${x * 58} ${166 + up}Z`, earFur, 8) + shape(`M${x * 10} ${176 + up}L${x * (40 + 8 * k)} ${184 + 34 * k + up}L${x * 60} ${164 + up}Z`, earFur) + shape(`M${x * 24} ${180 + up}L${x * (39 + 7 * k)} ${180 + 25 * k + up}L${x * 54} ${168 + up}Z`, earIn))}
${oval(0, 142, 65, 52, base)}
<g clip-path="url(#h)">${markings}${both((x) => oval(x * 44, 125, 12, 9, '#ff7f9f'))}</g>
${both((x) => eye(x) + line(`M${x * 26} 124l${x * 38} 6M${x * 26} 119l${x * 38}-3`, coat === 'solid' && fur.base === COAL ? '#e9e4f5' : '#6b6078', 1.5))}
${oval(0, 132, 6, 4, '#ef5f7f')}${line('M-10 123q5-6 10 0q5-6 10 0', CAT_INK, 3)}
${wears.front}`;
  const shift = risk === 'couch' ? 'translate(0 22)' : '';
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${-side * 50} ${-(middle + side / 2) * 100} ${side * 100} ${side * 100}">
<defs><clipPath id="h"><ellipse cy="142" rx="65" ry="52"/></clipPath><clipPath id="b"><rect x="-80" width="160" height="104"/></clipPath>${extra === 'galaxy' ? '<linearGradient id="g" x2="1" y2="1"><stop stop-color="#4cc8f2"/><stop offset=".35" stop-color="#3a22a0"/><stop offset=".7" stop-color="#5a2fc0"/><stop offset="1" stop-color="#ec4bb0"/></linearGradient>' : ''}</defs>
<g transform="scale(${s} -1)${shift}">${wears.behind}${cat}</g></svg>`;
  return `data:image/svg+xml,${svg.replaceAll('\n', '').replace(/[#%<>]/g, encodeURIComponent)}`;
}
