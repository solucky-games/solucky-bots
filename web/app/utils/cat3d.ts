/**
 * The farm's cats in 3D: glossy porcelain lucky cats, built from primitives
 * with no model and no texture. A cat's seed gives its looks (utils/cat.ts),
 * its risk what it wears, and `pose` its mood and its life.
 *
 * Units: a plain cat is about 2.1 high. It sits at y = 0 and faces +z.
 */
import {
  BoxGeometry,
  BufferAttribute,
  type BufferGeometry,
  CapsuleGeometry,
  CatmullRomCurve3,
  Color,
  CylinderGeometry,
  DirectionalLight,
  Euler,
  ExtrudeGeometry,
  Group,
  InstancedMesh,
  LatheGeometry,
  Matrix4,
  Mesh,
  MeshBasicMaterial,
  MeshPhysicalMaterial,
  NeutralToneMapping,
  OrthographicCamera,
  PerspectiveCamera,
  PlaneGeometry,
  PMREMGenerator,
  Quaternion,
  RingGeometry,
  Scene,
  Shape,
  SphereGeometry,
  SplineCurve,
  TorusGeometry,
  TubeGeometry,
  Vector2,
  Vector3,
  WebGLRenderer,
} from 'three';
import { RoomEnvironment } from 'three/examples/jsm/environments/RoomEnvironment.js';
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js';
import { SimplexNoise } from 'three/examples/jsm/math/SimplexNoise.js';
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js';

import type { CatTag, Risk } from './api';
import { CAT_FRAME, CAT_INK, type Mood, mulberry32, CAT_RED, type Traits, traits } from './cat';

// ---- Painted primitives

type Triple = readonly [x: number, y: number, z: number];
/** A CSS color, or one for each point; `gold` is the metal. */
type Paint = string | ((p: Vector3, out: Color) => void);

/** What a renderer's cats are made of: its owner disposes them. */
export const catSkins = () => ({
  porcelain: new MeshPhysicalMaterial({
    vertexColors: true,
    roughness: 0.45,
    clearcoat: 0.6,
    clearcoatRoughness: 0.15,
  }),
  gold: new MeshPhysicalMaterial({
    vertexColors: true,
    color: '#ffc531',
    metalness: 1,
    roughness: 0.26,
    // Lifts it where the room it mirrors is dark.
    emissive: '#8a5200',
    emissiveIntensity: 0.5,
  }),
});
export type CatSkins = ReturnType<typeof catSkins>;

const QUARTER = Math.PI / 2;
const mix = (a: number, b: number, k: number) => a + (b - a) * k;
/** From 0 at `from` to 1 at `to`, softly. */
const smooth = (from: number, to: number, x: number) => {
  const t = Math.min(1, Math.max(0, (x - from) / (to - from)));
  return t * t * (3 - 2 * t);
};
const turnOf = (axis: Triple, angle: number) => new Quaternion().setFromAxisAngle(new Vector3(...axis), angle);

/** A primitive put in its place and painted, ready to be merged with others. */
export function piece(
  geometry: BufferGeometry,
  paint: Paint,
  at: Triple = [0, 0, 0],
  turn: Triple | Quaternion = [0, 0, 0],
  scale: Triple = [1, 1, 1],
): BufferGeometry {
  const position = geometry.deleteAttribute('uv').getAttribute('position') as BufferAttribute;
  if (!geometry.index) geometry.setIndex(Array.from({ length: position.count }, (_, i) => i));
  const spin = turn instanceof Quaternion ? turn : new Quaternion().setFromEuler(new Euler(...turn));
  geometry.applyMatrix4(new Matrix4().compose(new Vector3(...at), spin, new Vector3(...scale)));
  const colors = new Float32Array(position.count * 3);
  const p = new Vector3();
  const color = new Color(typeof paint !== 'string' || paint === 'gold' ? '#fff' : paint);
  for (let i = 0; i < position.count; i++) {
    if (typeof paint !== 'string') paint(p.fromBufferAttribute(position, i), color);
    color.toArray(colors, i * 3);
  }
  geometry.setAttribute('color', new BufferAttribute(colors, 3));
  geometry.userData.gold = paint === 'gold';
  return geometry;
}

/** The primitives a cat and its farm are made of, as fine as `detail` asks. */
export function shapes(detail: number) {
  const n = (count: number, least = 4) => Math.max(least, Math.round(count * detail));
  type Place = [paint: Paint, at?: Triple, turn?: Triple | Quaternion, scale?: Triple];
  return {
    n,
    ball: (r: number, ...[paint, at, turn, scale]: Place) =>
      piece(new SphereGeometry(r, n(12 + r * 24, 6), n(8 + r * 17)), paint, at, turn, scale),
    /** Half a ball that bulges toward +z. */
    dome: (r: number, ...[paint, at, turn, scale]: Place) =>
      piece(
        new SphereGeometry(r, n(14 + r * 60, 6), n(5, 2), 0, Math.PI * 2, 0, QUARTER).rotateX(QUARTER),
        paint,
        at,
        turn,
        scale,
      ),
    box: ([w, h, d]: Triple, r: number, ...[paint, at, turn, scale]: Place) =>
      piece(r ? new RoundedBoxGeometry(w, h, d, n(3, 1), r) : new BoxGeometry(w, h, d), paint, at, turn, scale),
    /** A ring round the z axis, or a part of one. */
    ring: (r: number, thick: number, arc: number, ...[paint, at, turn, scale]: Place) =>
      piece(new TorusGeometry(r, thick, n(5 + thick * 60), n(4 + arc * (2 + r * 12), 5), arc), paint, at, turn, scale),
    /** A disc, or a column: `top` is its radius up there. */
    disc: (r: number, height: number, ...[paint, at, turn, scale]: Place) =>
      piece(new CylinderGeometry(r, r, height, n(18 + r * 40, 10)), paint, at, turn, scale),
    /** A round bar from one point to another, in as many `rings` as its paint needs. */
    limb(from: Triple, to: Triple, r: number, paint: Paint, rings = 1) {
      const [a, b] = [new Vector3(...from), new Vector3(...to)];
      const way = b.clone().sub(a);
      const [length, middle] = [way.length(), a.add(b).multiplyScalar(0.5)];
      const turn = new Quaternion().setFromUnitVectors(new Vector3(0, 1, 0), way.normalize());
      const sides = n(6 + r * 80);
      return piece(new CapsuleGeometry(r, length, Math.ceil(sides / 5), sides, rings), paint, middle.toArray(), turn);
    },
  };
}
type Shapes = ReturnType<typeof shapes>;

/** Pieces merged by what they are made of: a mesh of porcelain, one of gold, or both. */
export function meshOf(pieces: BufferGeometry[], skins: CatSkins): Mesh[] {
  return (['porcelain', 'gold'] as const).flatMap((skin) => {
    const some = pieces.filter((p) => p.userData.gold === (skin === 'gold'));
    if (!some.length) return [];
    const mesh = new Mesh(mergeGeometries(some), skins[skin]);
    mesh.castShadow = mesh.receiveShadow = true;
    return mesh;
  });
}

// ---- The body, which what it wears follows

/** The body's outline, from its seat to its neck. */
const OUTLINE = new SplineCurve(
  [0, 0, 0.5, 0.01, 0.65, 0.12, 0.68, 0.3, 0.61, 0.55, 0.49, 0.8, 0.4, 1.02, 0.3, 1.12, 0, 1.16].flatMap((x, i, all) =>
    i % 2 ? [] : new Vector2(x, all[i + 1]),
  ),
);
const DEPTH = 0.88;
const NECK: Triple = [0, 1.06, 0];
const HEAD = { at: [0, 1.42, 0.07], radius: [0.65, 0.525, 0.55] } as const;
const EYE = 0.245;

/** A point on the face, and the turn that lays something flat on it. */
function onFace(x: number, y: number, out = 0): [at: Triple, turn: Quaternion] {
  const [a, b, c] = HEAD.radius;
  const [u, v] = [x / a, (y - HEAD.at[1]) / b];
  const w = Math.sqrt(1 - u * u - v * v);
  const normal = new Vector3(u / a, v / b, w / c).normalize();
  const at = new Vector3(x, y, HEAD.at[2] + w * c).addScaledVector(normal, out);
  return [at.toArray(), new Quaternion().setFromUnitVectors(new Vector3(0, 0, 1), normal)];
}

/** The paint of a cat's fur on one of its parts: its coat's pattern, by where a point is on the cat. */
function furOf({ coat, fur, extra, side }: Traits, seed: number) {
  if (extra === 'gold') return () => 'gold';
  const simplex = new SimplexNoise({ random: mulberry32(seed) });
  /** Smooth noise from 0 to 1. */
  const noise = ({ x, y, z }: Vector3, size: number, shift = 0) =>
    simplex.noise3d(x * size + shift, y * size, z * size) / 2 + 0.5;
  const [base, mark, patch] = [new Color(fur.base), new Color(fur.mark), new Color(fur.patch)];
  const [white, blush] = [new Color('#fffaf2'), new Color('#ff7f9f')];
  const [deep, violet, pink, cyan] = [
    new Color('#1b1550'),
    new Color('#5a2fc0'),
    new Color('#ec4bb0'),
    new Color('#4cc8f2'),
  ];

  return (part: 'body' | 'head' | 'ear' | 'arm' | 'tail') => (p: Vector3, out: Color) => {
    const { y, z } = p;
    const x = Math.abs(p.x);
    const [body, head] = [part === 'body', part === 'head'];
    const muzzle = head ? smooth(0.3, 0.22, Math.hypot(x * 0.8, y - 1.19, (z - 0.6) * 0.8)) : 0;
    const belly = body && z > 0.1 && y < 0.98 ? smooth(0.36, 0.26, Math.hypot(x, (y - 0.45) * 0.7)) : 0;
    out.copy(base);
    if (extra === 'galaxy') {
      const cloud = noise(p, 1.4, 9);
      out.lerpColors(deep, violet, smooth(0.3, 0.75, noise(p, 1.1)));
      out.lerp(pink, 0.85 * smooth(0.55, 0.82, cloud)).lerp(cyan, 0.8 * smooth(0.4, 0.16, cloud));
    } else if (coat === 'tabby') {
      let stripe = smooth(0.1, 0.45, Math.sin((1.15 * y + 0.3 * x) * 21 + 3 * noise(p, 1.4)));
      if (head) {
        // Three bars over the forehead and two on each cheek: what makes a tabby a tabby.
        const [over, across] = [Math.max(smooth(1.56, 1.8, y), smooth(0.05, -0.2, z)), smooth(0.38, 0.6, x)];
        const cheek = y + 0.3 * (x - 0.5);
        stripe = Math.max(
          smooth(0.075 * over, 0.05 * over - 0.01, Math.min(x, Math.abs(x - 0.2))),
          smooth(0.06 * across, 0.035 * across - 0.01, Math.min(Math.abs(cheek - 1.43), Math.abs(cheek - 1.23))),
        );
      }
      out.lerp(mark, stripe).lerp(white, 0.75 * Math.max(muzzle, belly));
    } else if (coat === 'calico')
      out.lerp(mark, smooth(0.6, 0.64, noise(p, 1.25))).lerp(patch, smooth(0.62, 0.66, noise(p, 1.15, 40)));
    else if (coat === 'tortoiseshell') out.lerp(mark, smooth(0.5, 0.56, noise(p, 1.9) * 0.6 + noise(p, 5) * 0.4));
    else if (coat === 'spotted') out.lerp(mark, smooth(0.66, 0.72, noise(p, 3.3))).lerp(white, 0.65 * belly);
    else if (coat === 'tuxedo') {
      const chest = body && z > 0.1 ? smooth(0.36, 0.3, x + (y < 0.4 ? 0.12 : 0)) : 0;
      const sock = Math.hypot(p.x - side * 0.88, y - 1.5, z - 0.26) < 0.24 || (z > 0.44 && y < 0.36) ? 1 : 0;
      out.lerp(mark, Math.max(chest, muzzle, sock));
    } else if (part === 'ear' || part === 'tail') out.copy(mark);
    else if (coat === 'points') {
      const mask = head ? smooth(0.52, 0.26, Math.hypot(x, (y - 1.28) * 1.1, z - 0.6)) : 0;
      const sock = part === 'arm' ? smooth(1.1, 1.45, y) : body ? smooth(0.42, 0.62, z) * smooth(0.42, 0.24, y) : 0;
      out.lerp(mark, Math.max(mask, sock));
    } else if (coat === 'van' && head)
      out.lerp(mark, smooth(1.58, 1.66, y + 0.1 * noise(p, 1.5) - 0.05) * smooth(0.05, 0.1, x));

    // Rosy cheeks, and shade where little light gets in: under the chin and at the seat.
    if (head)
      out
        .multiplyScalar(1 - 0.3 * smooth(1.12, 0.92, y))
        .lerp(blush, 0.55 * smooth(0.17, 0.05, Math.hypot(x - 0.43, (y - 1.25) * 1.3, z - 0.42)));
    if (body) out.multiplyScalar(1 - 0.38 * smooth(0.82, 1.06, y) - 0.3 * smooth(0.16, 0, y));
  };
}

// ---- What it wears

const [BLACK, SUIT, ORANGE, BLUE] = ['#120e1c', '#f1f3fb', '#ff8a2b', '#2f6df0'];
/** Where the sunglasses turn: at the ears. */
const HINGE: Triple = [0, 1.575, 0.1];

/** What its risk puts on it: enough to tell it at a glance, even small. */
function outfit(risk: Risk, { girth: g, side: s, collar }: Traits, { n, ball, dome, box, ring, disc, limb }: Shapes) {
  const wears = {
    torso: [] as BufferGeometry[],
    head: [] as BufferGeometry[],
    glasses: [] as BufferGeometry[],
    sofa: [] as BufferGeometry[],
  };
  const { torso, head, glasses, sofa } = wears;
  /** A ring round the neck. */
  const band = (r: number, thick: number, y: number, paint: Paint) =>
    ring(r, thick, Math.PI * 2, paint, [0, y, 0], [QUARTER, 0, 0], [g, DEPTH * g * 1.05, 1.1]);
  /** A point of the chest: `angle` round from the front, `lift` over the fur. */
  const outline = OUTLINE.getPoints(48);
  const chest = (angle: number, y: number, lift: number): Triple => {
    const above = outline.findIndex((p, i) => i > 6 && p.y >= y);
    const [a, b] = [outline[above - 1]!, outline[above]!];
    const r = (mix(a.x, b.x, (y - a.y) / (b.y - a.y)) + lift) * g;
    return [Math.sin(angle) * r, y, Math.cos(angle) * r * DEPTH];
  };

  if (risk === 'couch' || risk === 'lucky')
    torso.push(
      band(0.445, 0.055, 0.93, collar),
      ball(0.105, 'gold', [0, 0.84, 0.49 * g]),
      box([0.13, 0.02, 0.05], 0, '#6b3a12', [0, 0.815, 0.575 * g]),
    );

  if (risk === 'couch') {
    // It never leaves it, not even to go out.
    const [velvet, cushion] = ['#1297ad', '#35c3d1'];
    sofa.push(
      box([1.9, 0.26, 1.36], 0.1, velvet, [0, -0.09, 0.02]),
      box([1.96, 1.3, 0.34], 0.16, velvet, [0, 0.42, -0.68], [-0.1, 0, 0]),
      ...[-1, 1].flatMap((x) => [
        box([0.82, 0.62, 0.2], 0.1, cushion, [x * 0.42, 0.5, -0.5], [-0.12, 0, 0]),
        box([0.3, 0.64, 1.4], 0.14, velvet, [x * 0.97, 0.1, 0.02]),
      ]),
    );
  }

  if (risk === 'lucky') {
    // The house's coin, and a clover with four leaves.
    const [at, front]: Triple[] = [
      [-s * 0.4, 0.42, 0.74 * g],
      [-s * 0.4, 0.423, 0.74 * g + 0.03],
    ] as const;
    torso.push(
      disc(0.27, 0.05, 'gold', at, [QUARTER - 0.12, 0, 0], [1, 1, 1.32]),
      ring(0.275, 0.035, Math.PI * 2, 'gold', at, [-0.12, 0, 0], [1, 1.32, 1.4]),
      ring(0.12, 0.018, Math.PI * 2, '#b4530a', front, [-0.12, 0, 0]),
      ball(0.035, '#b4530a', front),
    );
    const heart = new Shape()
      .bezierCurveTo(-0.05, 0.08, -0.16, 0.13, -0.12, 0.23)
      .bezierCurveTo(-0.09, 0.3, -0.01, 0.29, 0, 0.23)
      .bezierCurveTo(0.01, 0.29, 0.09, 0.3, 0.12, 0.23)
      .bezierCurveTo(0.16, 0.13, 0.05, 0.08, 0, 0);
    const [stem, leaf] = [new Color('#0f9b4c'), new Color('#4fe08d')];
    const middle: Triple = [s * 0.02, 2.05, 0.2];
    for (let i = 0; i < 4; i++)
      head.push(
        piece(
          new ExtrudeGeometry(heart, {
            depth: 0.02,
            bevelSize: 0.018,
            bevelThickness: 0.025,
            bevelSegments: 1,
            curveSegments: n(6, 2),
          }),
          (p, out) => out.lerpColors(stem, leaf, smooth(0.02, 0.24, Math.hypot(p.x - middle[0], p.y - middle[1]))),
          middle,
          [-0.12, 0, i * QUARTER + 0.5],
        ),
      );
    head.push(limb([s * 0.02, 2.05, 0.18], [s * 0.1, 1.84, 0.24], 0.02, '#0f9b4c'));
  }

  if (risk === 'alley') {
    // A neckerchief, a flat cap and what is left of dinner.
    const cloth = new PlaneGeometry(2.6, 1, n(26, 10), n(9));
    const hem = (angle: number, v: number) => 1 - v * (0.1 + 0.52 * Math.max(0, 1 - Math.abs(angle) * 0.8));
    const position = cloth.getAttribute('position');
    for (let i = 0; i < position.count; i++) {
      const angle = position.getX(i);
      position.setXYZ(i, ...chest(angle, hem(angle, 0.5 - position.getY(i)), 0.045));
    }
    cloth.computeVertexNormals();
    torso.push(piece(cloth, BLUE), band(0.43, 0.06, 0.98, BLUE));
    for (const [angle, v] of [
      [0, 0.78],
      [-0.26, 0.5],
      [0.26, 0.5],
      [0, 0.24],
      [-0.52, 0.3],
      [0.52, 0.3],
    ] as const)
      torso.push(dome(0.034, '#fff', chest(angle, hem(angle, v), 0.05), [-0.35, angle, 0], [1, 1, 0.4]));
    head.push(
      ball(0.45, '#46507a', [s * 0.03, 1.9, 0.08], [0.12, 0, -s * 0.14], [1, 0.42, 1.06]),
      ball(0.3, '#39426a', [s * 0.03, 1.8, 0.47], [0.3, 0, -s * 0.14], [1.1, 0.16, 0.75]),
      ball(0.045, '#39426a', [s * 0.07, 2.09, 0.06]),
      limb([s * 0.02, 1.175, 0.72], [s * 0.62, 1.29, 0.74], 0.02, '#fff'),
      ...[0.24, 0.35, 0.46].map((x, i) =>
        limb([s * x, 1.31 + i * 0.012, 0.735], [s * (x + 0.03), 1.13 + i * 0.03, 0.735], 0.016, '#fff'),
      ),
      piece(new CylinderGeometry(0, 0.1, 0.13, 3), '#fff', [s * 0.67, 1.3, 0.74], [0, 0, s * 1.75], [1, 1, 0.3]),
    );
  }

  if (risk === 'moon') {
    // A helmet with room for the ears (buildCat has them), a glint for its glass, and air on its back.
    const [x, y, z]: Triple = [0, 1.45, 0.02];
    const bowl = (r: number) =>
      new SphereGeometry(r, n(40), n(24), 0, Math.PI * 2, 0.94, Math.PI - 0.94).rotateX(QUARTER);
    head.push(
      piece(bowl(0.77), SUIT, [x, y, z]),
      // Its lining: the same bowl turned inside out.
      piece(bowl(0.735), '#2a2340', [x, y, z], [0, 0, 0], [-1, 1, 1]),
      ring(0.62, 0.05, Math.PI * 2, ORANGE, [x, y, z + 0.455]),
      ring(0.5, 0.022, 0.62, '#fff', [x, y, 0.62], [0, 0, 2.2], [1, 1, 0.5]),
      ring(0.5, 0.022, 0.12, '#fff', [x, y, 0.62], [0, 0, 2.95], [1, 1, 0.5]),
      ...[-1, 1].map((side) => disc(0.17, 0.12, ORANGE, [side * 0.76, 1.42, z], [0, 0, QUARTER])),
      limb([-s * 0.8, y, z], [-s * 0.9, 2.2, -0.04], 0.018, '#c9d3e6'),
      ball(0.07, '#ff5fc0', [-s * 0.9, 2.24, -0.04]),
    );
    torso.push(
      band(0.46, 0.085, 0.93, SUIT),
      box([0.4, 0.26, 0.12], 0.05, SUIT, [0, 0.67, 0.52 * g], [-0.25, 0, 0]),
      ...[CAT_RED, '#ffc531', '#35c3d1'].map((color, i) => ball(0.035, color, [(i - 1) * 0.11, 0.68, 0.585 * g])),
      ...[-1, 1].map((side) => limb([side * 0.2, 0.5, -0.62 * g], [side * 0.2, 0.94, -0.62 * g], 0.17, SUIT)),
    );
  }

  if (risk === 'tom') {
    // The sunglasses everybody knows, in pixels, and a chain with the house's coin.
    const dot = 0.072;
    const pixels = (w: number, x: number, y: number, color = BLACK) =>
      box([w * dot, dot, 0.06], 0, color, [x * dot, HINGE[1] - y * dot, color === BLACK ? 0.69 : 0.7]);
    glasses.push(
      pixels(16.4, 0, 0),
      ...[-1, 1].map((x) => box([0.05, dot, 0.62], 0, BLACK, [x * 0.605, HINGE[1], 0.4], [0, -x * 0.06, 0])),
    );
    for (const x of [-3.9, 3.9])
      glasses.push(
        pixels(6, x, 1),
        pixels(6, x, 2),
        pixels(4, x, 3),
        pixels(1, x - 1.5, 1, '#fff'),
        pixels(1, x - 0.5, 2, '#fff'),
        pixels(1, x + 0.5, 1, '#8f86ad'),
      );
    const links = n(22, 12);
    for (let i = 0; i < links; i++) {
      const angle = ((i + 0.5) / links) * Math.PI * 2;
      const at = chest(angle, 0.99 - 0.24 * smooth(-1, 1, Math.cos(angle)), 0.045);
      torso.push(ring(0.075, 0.03, Math.PI * 2, 'gold', at, i % 2 ? [0.3, angle, 0.5] : [1.5, angle, 0], [1.25, 1, 1]));
    }
    torso.push(
      disc(0.13, 0.045, 'gold', [0, 0.58, 0.6 * g], [QUARTER - 0.1, 0, 0]),
      ring(0.07, 0.015, Math.PI * 2, '#a0480a', [0, 0.58, 0.63 * g], [-0.1, 0, 0]),
      ball(0.022, '#a0480a', [0, 0.58, 0.632 * g]),
    );
  }
  return wears;
}

// ---- The cat

/** What a mood moves, and where `pose` eases it. */
interface Stance {
  /** The paw: 1 up, 0 on its knee. */
  arm: number;
  nod: number;
  tilt: number;
  /** The ears: 0 up, 1 down. */
  droop: number;
  /** How far it sinks into itself. */
  slump: number;
  /** The sunglasses, turned about the ears: up on the forehead, or down on the nose. */
  glasses: number;
}
const STANCES: Record<Mood, Stance> = {
  idle: { arm: 1, nod: 0, tilt: 0, droop: 0, slump: 0, glasses: 0 },
  happy: { arm: 1.12, nod: -0.1, tilt: 0.09, droop: -0.12, slump: -0.03, glasses: -0.62 },
  sad: { arm: 0, nod: 0.2, tilt: -0.05, droop: 1, slump: 0.05, glasses: 0.26 },
  sleep: { arm: 0, nod: 0.24, tilt: 0.2, droop: 0.3, slump: 0.08, glasses: 0.26 },
};

export interface Rig {
  /** The whole cat, for its owner to place, turn and scale. */
  group: Group;
  /** Everything in it that is drawn. */
  meshes: Mesh[];
  /** The raised paw's side: 1 is +x. */
  side: 1 | -1;
  /** From 0 to 1, so that cats do not breathe in step. */
  phase: number;
  torso: Group;
  head: Group;
  ears: Group[];
  arm: Group;
  tail: Group;
  glasses: Group;
  faces: Record<Mood, Group>;
  zzz: Group[];
  bubble: Group;
  now: Stance;
}

/** Builds a cat, posed at rest. A `detail` of 0.7 suits a picture of 150 pixels: some 8,000 triangles. */
export function buildCat(seed: number, risk: Risk, skins: CatSkins, detail = 0.7): Rig {
  const look = traits(seed);
  const { side: s, girth: g, ear, extra, coat, eyeShape } = look;
  const fur = furOf(look, seed);
  const kit = shapes(detail);
  const { n, ball, dome, box, ring, limb } = kit;
  const wears = outfit(risk, look, kit);
  const both = (make: (x: 1 | -1) => BufferGeometry[]) => [...make(-1), ...make(1)];

  const meshes: Mesh[] = [];
  /** A part that turns about `pivot`: its pieces, placed in the cat's space, merged by what they are made of. */
  function part(into: Group, pivot: Triple, pieces: BufferGeometry[], from: Triple = [0, 0, 0]): Group {
    const group = new Group();
    group.position.set(pivot[0] - from[0], pivot[1] - from[1], pivot[2] - from[2]);
    into.add(group);
    for (const mesh of meshOf(pieces, skins)) {
      mesh.geometry.translate(-pivot[0], -pivot[1], -pivot[2]);
      meshes.push(mesh);
      group.add(mesh);
    }
    return group;
  }

  const group = new Group();
  // On its sofa it sits higher.
  const inner = part(group, [0, risk === 'couch' ? 0.22 * look.size : 0, 0], []);
  inner.scale.setScalar(look.size);
  part(inner, [0, 0, 0], wears.sofa);

  /** A pad of a paw. */
  const pad = (r: number, at: Triple, turn: Triple) => dome(r, CAT_RED, at, turn, [1, 1, 0.45]);
  const torso = part(
    inner,
    [0, 0, 0],
    [
      piece(new LatheGeometry(OUTLINE.getPoints(n(26)), n(44)), fur('body'), [0, 0, 0], [0, 0, 0], [g, 1, DEPTH * g]),
      limb([-s * 0.42 * g, 0.82, 0.18], [-s * 0.26, 0.48, 0.58 * g], 0.125, fur('body'), n(6)),
      ball(0.15, fur('body'), [-s * 0.24, 0.46, 0.61 * g]),
      ...both((x) => [
        ball(0.31, fur('body'), [x * 0.44 * g, 0.3, 0.16], [0, 0, 0], [0.9, 1, 1.15]),
        ball(0.2, fur('body'), [x * 0.4, 0.2, 0.56 * g], [-0.25, x * 0.25, 0], [1, 1.12, 0.8]),
        pad(0.09, [x * 0.435, 0.155, 0.56 * g + 0.145], [-0.1, x * 0.25, 0]),
        ...[-1, 0, 1].map((t) =>
          pad(
            0.038,
            [x * 0.43 + t * 0.085, 0.3 - Math.abs(t) * 0.03, 0.56 * g + 0.12 - Math.abs(t) * 0.01],
            [-0.5, x * 0.25 + t * 0.3, 0],
          ),
        ),
      ]),
      ...wears.torso,
    ],
  );

  const shoulder: Triple = [s * 0.44 * g, 0.84, 0.14];
  const [px, py, pz]: Triple = [shoulder[0] + s * 0.44, 1.5, 0.27];
  const arm = part(inner, shoulder, [
    limb(shoulder, [px - s * 0.05, py - 0.1, pz - 0.01], 0.125, fur('arm'), n(8)),
    ball(0.175, fur('arm'), [px, py, pz]),
    pad(0.08, [px, py - 0.035, pz + 0.155], [0.1, 0, 0]),
    ...[-1, 0, 1].map((t) =>
      pad(0.04, [px + t * 0.085, py + 0.09 - Math.abs(t) * 0.03, pz + 0.15 - Math.abs(t) * 0.018], [-0.5, t * 0.5, 0]),
    ),
  ]);

  // The tail goes round the other side.
  const root: Triple = [-s * 0.3 * g, 0.16, -0.42];
  const [thick, ...way] = (
    {
      up: [0.09, [0.72, 0.13, -0.42], [1, 0.36, -0.3], [0.94, 0.72, -0.24], [1.02, 1.02, -0.2]],
      curl: [0.09, [0.74, 0.12, -0.3], [0.95, 0.11, 0.1], [0.84, 0.11, 0.5], [0.62, 0.2, 0.72]],
      fluffy: [0.15, [0.74, 0.18, -0.4], [0.98, 0.42, -0.28], [0.96, 0.8, -0.2], [0.84, 1.06, -0.18]],
      bob: [0.14, [0.5, 0.24, -0.46], [0.68, 0.36, -0.42]],
    } satisfies Record<Traits['tail'], [number, ...Triple[]]>
  )[look.tail] as [number, ...Triple[]];
  const points = way.map(([x, y, z]) => new Vector3(-s * x * g, y, z));
  const tail = part(inner, root, [
    piece(
      new TubeGeometry(new CatmullRomCurve3([new Vector3(...root), ...points]), n(26, 6), thick, n(12, 5)),
      fur('tail'),
    ),
    ball(thick, fur('tail'), points.at(-1)!.toArray()),
  ]);

  // The head. On dark fur, thin lines are light.
  const dark =
    extra !== 'gold' && (extra === 'galaxy' || new Color(look.fur.base).getHSL({ h: 0, s: 0, l: 0 }).l < 0.45);
  const head = part(inner, NECK, [
    piece(new SphereGeometry(1, n(44), n(30)), fur('head'), HEAD.at, [0, 0, 0], HEAD.radius),
    ball(0.1, fur('head'), [0, 1.155, 0.52], [0, 0, 0], [1.1, 0.7, 0.8]),
    ball(0.05, dark ? '#ff8fa8' : '#ef5f7f', [0, 1.325, 0.665], [0.2, 0, 0], [1.35, 0.85, 0.8]),
    ...both((x) => [
      ball(0.13, fur('head'), [x * 0.095, 1.245, 0.575], [0, 0, 0], [1.05, 0.85, 0.75]),
      ...[0.12, -0.03, -0.18].map((slope, i) =>
        limb([x * 0.2, 1.255 - i * 0.032, 0.62], [x * 0.66, 1.262 + slope, 0.5], 0.0065, dark ? '#e9e4f5' : '#6b6078'),
      ),
    ]),
    ...wears.head,
  ]);
  head.scale.setScalar(look.head);

  // The ears: a cat may have lost a tip, and a helmet has ears of its own.
  const helmet = risk === 'moon';
  const size = helmet ? 0.86 : ear;
  const ears = [-1, 1].map((x) => {
    const at: Triple = helmet ? [x * 0.42, 1.98, 0.02] : [x * 0.35, 1.76, 0.04];
    const shell = (r: number, height: number) => {
      const outline = new SplineCurve([
        new Vector2(r, 0),
        new Vector2(r * 0.86, height * 0.3),
        new Vector2(r * 0.48, height * 0.72),
        new Vector2(r * 0.17, height * 0.95),
        new Vector2(0, height),
      ]).getPoints(n(12, 5));
      const top = extra === 'nick' && x === -s ? height * 0.62 : height;
      return new LatheGeometry([new Vector2(r, -0.14), ...outline.filter((p) => p.y <= top)], n(20, 6));
    };
    const lean: Triple = [0.05, 0, -x * (helmet ? 0.5 : 0.34)];
    return part(
      head,
      at,
      [
        piece(shell(0.24, 0.48), helmet ? SUIT : fur('ear'), at, lean, [size, size, 0.55 * size]),
        piece(shell(0.15, 0.34), helmet ? ORANGE : CAT_RED, [at[0], at[1] + 0.03, at[2] + 0.085 * size], lean, [
          size,
          size,
          0.42 * size,
        ]),
      ],
      NECK,
    );
  });

  // The faces it makes: the eyes and the mouth of each mood.
  const mouth = (y = 1.236, turn = Math.PI) =>
    both((x) => [ring(0.052, 0.0135, Math.PI, CAT_INK, [x * 0.052, y, 0.695], [0.15, x * 0.12, turn])]);
  /** Closed eyes: happy ones arch up, sleeping ones hang. */
  const closed = (y: number, turn: number) =>
    both((x) => {
      const [at, flat] = onFace(x * EYE, y, 0.012);
      return [
        ring(
          0.12,
          0.024,
          Math.PI,
          dark && coat !== 'points' ? '#fff3e0' : CAT_INK,
          at,
          flat.multiply(turnOf([0, 0, 1], turn)),
        ),
      ];
    });
  const bead = eyeShape === 'bead';
  const almond = eyeShape === 'almond';
  const r = bead ? 0.09 : 0.148;
  const flat = almond ? 0.78 : 1;
  const open = (sad = false) =>
    both((x) => {
      // Each layer stands clear of the one under it.
      const layer = (size: number, paint: string, out: number, deep: number, wide = 1, high = flat, dx = 0, dy = 0) => {
        const [at, turn] = onFace(x * EYE + dx * r, 1.45 + dy * r, out);
        return dome(size * r, paint, at, turn.multiply(turnOf([0, 0, 1], almond ? x * 0.22 : 0)), [wide, high, deep]);
      };
      const layers = [
        layer(1.13, CAT_INK, 0, bead ? 0.34 : 0.16),
        layer(0.3, '#fff', bead ? 0.028 : 0.062, 0.34, 1, 1, -0.3, 0.34 * flat),
        layer(0.16, '#fff', bead ? 0.026 : 0.058, 0.34, 1, 1, 0.34, -0.3 * flat),
      ];
      if (!bead)
        layers.push(
          layer(1, look.eyes[x < 0 ? 0 : 1], 0.012, 0.34),
          layer(0.62, '#17121f', 0.056, 0.1, 0.82, flat * 1.12),
        );
      if (sad || eyeShape === 'sleepy') {
        // An eyelid: level and heavy, or slanting down outwards when sad.
        const [at, turn] = onFace(x * EYE, 1.462, -0.004);
        const lid = new SphereGeometry(r * 1.24, n(16, 7), n(7, 3), 0, Math.PI, 0, QUARTER - 0.12);
        const paint =
          extra === 'gold'
            ? 'gold'
            : extra === 'galaxy'
              ? '#5a2fc0'
              : coat === 'points'
                ? look.fur.mark
                : look.fur.base;
        layers.push(piece(lid, paint, at, turn.multiply(turnOf([0, 0, 1], sad ? -x * 0.42 : 0)), [1, 1, 0.5]));
      }
      return layers;
    });
  const face = (pieces: BufferGeometry[]) => {
    if (extra === 'patch') {
      const [at, turn] = onFace(-s * EYE, 1.45, 0.02);
      pieces.push(
        dome(0.2, '#241d33', at, turn, [1, 0.94, 0.4]),
        ring(0.6, 0.017, Math.PI * 2, '#241d33', [0, 1.45, 0.07], [QUARTER - 0.02, -s * 0.32, 0], [1.1, 0.935, 1]),
      );
    }
    return part(head, NECK, pieces, NECK);
  };
  const faces = {
    idle: face([...open(), ...mouth()]),
    happy: face([
      ...closed(1.42, 0),
      ...mouth(),
      ball(0.075, '#a3213c', [0, 1.17, 0.64], [0.35, 0, 0], [1, 0.95, 0.5]),
    ]),
    sad: face([...open(true), ...mouth(1.165, 0)]),
    sleep: face([...closed(1.47, Math.PI), ...mouth()]),
  };

  const zed = () => [
    box([0.2, 0.05, 0.05], 0, '#9beaff', [0, 0.085, 0]),
    box([0.2, 0.05, 0.05], 0, '#9beaff', [0, -0.085, 0]),
    box([0.22, 0.05, 0.045], 0, '#9beaff', [0, 0, 0], [0, 0, 0.75]),
  ];
  const rig: Rig = {
    group,
    meshes,
    side: s,
    phase: mulberry32(seed + 1)(),
    torso,
    head,
    ears,
    arm,
    tail,
    glasses: part(head, HINGE, wears.glasses, NECK),
    faces,
    zzz: [0, 1, 2].map(() => part(inner, [0, 0, 0], zed())),
    // At its nose, as long as it sleeps.
    bubble: part(head, [s * 0.05, 1.31, 0.78], [ball(0.13, '#c4ecff', [s * 0.05, 1.31, 0.78])], NECK),
    now: { ...STANCES.idle },
  };
  pose(rig, 0, 'idle');
  return rig;
}

/** Gives a cat's geometry back: its skins belong to its renderer. */
export function disposeCat({ meshes }: Rig) {
  for (const mesh of meshes) mesh.geometry.dispose();
}

/** A cat posed in a mood and merged for a crowd: its paw, and the rest of it. */
export interface Baked {
  body: BufferGeometry;
  /** In the paw's own space: it turns about the shoulder. */
  paw: BufferGeometry;
  /** Where the shoulder is in the cat. */
  shoulder: Matrix4;
  /** The paw at rest in this mood, and washing the face. */
  rest: Quaternion;
  wash: Quaternion;
}

/**
 * Two meshes a cat instead of a dozen, for the farm: what is gold stays gold
 * through the `metal` of each point (`bakedSkin` reads it). The rig is left
 * as it was, ready for another mood.
 */
export function bakeCat(rig: Rig, mood: Mood): Baked {
  pose(rig, 0, mood, { wash: 1 });
  const wash = rig.arm.quaternion.clone();
  pose(rig, 0, mood);
  rig.group.updateMatrixWorld(true);
  const toPaw = rig.arm.matrixWorld.clone().invert();
  const parts: Record<'body' | 'paw', BufferGeometry[]> = { body: [], paw: [] };
  rig.group.traverseVisible((node) => {
    if (!(node instanceof Mesh)) return;
    let paw = false;
    node.traverseAncestors((above) => (paw ||= above === rig.arm));
    const geometry = (node.geometry as BufferGeometry)
      .clone()
      .applyMatrix4(paw ? toPaw.clone().multiply(node.matrixWorld) : node.matrixWorld);
    // A clone shares its userData with the original.
    geometry.userData = { gold: (node.material as MeshPhysicalMaterial).metalness > 0.5 };
    parts[paw ? 'paw' : 'body'].push(geometry);
  });
  const [body, paw] = [mergeMetal(parts.body), mergeMetal(parts.paw)];
  const shoulder = rig.arm.parent!.matrixWorld.clone().multiply(new Matrix4().setPosition(rig.arm.position));
  return { body, paw, shoulder, rest: rig.arm.quaternion.clone(), wash };
}

const GOLD = new Color('#ffc531');

/** Painted pieces (`piece`) merged into one geometry for `bakedSkin`: those painted 'gold' are its gold. */
export function mergeMetal(pieces: BufferGeometry[]): BufferGeometry {
  for (const geometry of pieces) {
    const count = geometry.getAttribute('position').count;
    const metal = !!geometry.userData.gold;
    if (metal) {
      const color = geometry.getAttribute('color') as BufferAttribute;
      for (let i = 0; i < count; i++)
        color.setXYZ(i, color.getX(i) * GOLD.r, color.getY(i) * GOLD.g, color.getZ(i) * GOLD.b);
    }
    geometry.setAttribute('metal', new BufferAttribute(new Float32Array(count).fill(metal ? 1 : 0), 1));
  }
  const merged = mergeGeometries(pieces);
  for (const geometry of pieces) geometry.dispose();
  return merged;
}

/** Porcelain where `metal` is 0 and gold where it is 1, in one material, so that a baked cat is one draw. */
export function bakedSkin() {
  const skin = catSkins();
  skin.gold.dispose();
  skin.porcelain.onBeforeCompile = (shader) => {
    shader.vertexShader = `attribute float metal;\nvarying float vMetal;\n${shader.vertexShader.replace(
      '#include <begin_vertex>',
      '#include <begin_vertex>\nvMetal = metal;',
    )}`;
    shader.fragmentShader = `varying float vMetal;\n${shader.fragmentShader
      .replace(
        '#include <roughnessmap_fragment>',
        '#include <roughnessmap_fragment>\nroughnessFactor = mix(roughnessFactor, 0.26, vMetal);',
      )
      .replace(
        '#include <metalnessmap_fragment>',
        '#include <metalnessmap_fragment>\nmetalnessFactor = mix(metalnessFactor, 1.0, vMetal);',
      )
      // The gold's own glow, where the room it mirrors is dark.
      .replace(
        '#include <emissivemap_fragment>',
        '#include <emissivemap_fragment>\ntotalEmissiveRadiance += vec3(0.13, 0.04, 0.0) * vMetal;',
      )}`;
  };
  return skin.porcelain;
}

/** What a cat does on top of its mood. */
export interface Motion {
  /** Seconds since its last pose. Without it, it jumps to its mood and holds still. */
  dt?: number;
  /** Where it looks, in radians: to +x, and down. */
  turn?: number;
  nod?: number;
  /** How much it waves its paw or washes with it, from 0 to 1. */
  wave?: number;
  wash?: number;
}

const [aim, spin, upright] = [new Vector3(), new Quaternion(), new Quaternion()];

/** Poses a cat in its mood, `t` seconds into its life. */
export function pose(rig: Rig, t: number, mood: Mood, { dt, turn = 0, nod = 0, wave = 0, wash = 0 }: Motion = {}) {
  const { now, side: s, phase, torso, head, ears, arm, tail } = rig;
  const alive = dt === undefined ? 0 : 1;
  const k = dt === undefined ? 1 : 1 - Math.exp(-dt * 7);
  for (const key of Object.keys(now) as (keyof Stance)[]) now[key] = mix(now[key], STANCES[mood][key], k);
  const beat = t + phase * 40;
  const asleep = mood === 'sleep';

  const breath = alive * Math.sin(beat * (asleep ? 1.5 : 2.3)) * (asleep ? 0.022 : 0.012);
  const wide = 1 + now.slump / 2 + breath * 0.8;
  torso.scale.set(wide, 1 - now.slump + breath, wide);
  const drop = breath - now.slump * 0.95;
  head.position.y = NECK[1] + drop;
  head.rotation.set(now.nod + nod + breath, turn, s * now.tilt + alive * Math.sin(beat * 0.9) * 0.025, 'YXZ');
  rig.glasses.rotation.x = now.glasses;

  // One ear twitches now and then.
  const twitch = alive * Math.max(0, Math.sin(beat * 1.7) - 0.96) * 2.2 * Math.sin(beat * 38);
  for (const [i, node] of ears.entries())
    node.rotation.set(now.droop * 0.12, 0, (i ? -0.95 : 0.95) * now.droop + (i === Math.round(phase) ? twitch : 0));

  // The paw: up, on its knee, at its mouth, or waving.
  const toward = (x: number, y: number, z: number) =>
    spin.setFromUnitVectors(aim.set(s * 0.44, 0.66, 0.13).normalize(), new Vector3(s * x, y, z).normalize());
  arm.position.y = 0.84 + drop * 0.8;
  arm.quaternion.slerpQuaternions(upright, toward(-0.1, -0.5, 0.52), 1 - now.arm);
  if (wash) arm.quaternion.slerp(toward(-0.2, 0.5 + 0.09 * Math.sin(beat * 9), 0.66), wash);
  if (wave) {
    arm.quaternion.premultiply(spin.setFromAxisAngle(aim.set(0, 0, 1), s * wave * (0.12 + 0.26 * Math.sin(t * 9))));
    arm.quaternion.premultiply(spin.setFromAxisAngle(aim.set(1, 0, 0), wave * (0.2 + 0.22 * Math.sin(t * 9 + 1))));
  }

  const swish = alive * Math.sin(beat * (mood === 'happy' ? 6 : 1.6)) * (asleep ? 0.04 : 0.14);
  tail.rotation.set(0, swish, swish / 2);

  // Awake, it blinks every few seconds.
  const blink = alive && mood === 'idle' && (beat * 0.27) % 1 < 0.035;
  for (const key of Object.keys(rig.faces) as Mood[]) rig.faces[key].visible = key === (blink ? 'sleep' : mood);

  rig.bubble.visible = asleep;
  rig.bubble.scale.setScalar(0.75 + 0.4 * alive * Math.sin(beat * 1.5 - 0.6));
  for (const [i, z] of rig.zzz.entries()) {
    z.visible = asleep;
    const up = (t * 0.32 + i / 3 + 0.18) % 1;
    z.position.set(-s * (0.52 + up * 0.42), 1.74 + up * 0.62, 0.2);
    z.rotation.z = -s * 0.2 + Math.sin(up * 9) * 0.12;
    z.scale.setScalar((0.35 + up) * smooth(1, 0.85, up));
  }
}

// ---- Where cats are drawn

/** Lights a scene with a soft room, again when a lost WebGL context comes back. */
export function roomLight(renderer: WebGLRenderer, scene: Scene, intensity: number) {
  const surround = () => {
    const [pmrem, room] = [new PMREMGenerator(renderer), new RoomEnvironment()];
    scene.environment?.dispose();
    scene.environment = pmrem.fromScene(room, 0.04).texture;
    room.dispose();
    pmrem.dispose();
  };
  surround();
  scene.environmentIntensity = intensity;
  renderer.domElement.addEventListener('webglcontextrestored', surround);
}

let canDraw: boolean | undefined;

/** Whether the browser has WebGL 2, which three.js needs. Asked first, three.js would log errors on the way to failing. */
export function hasWebgl() {
  if (canDraw === undefined) {
    const probe = document.createElement('canvas').getContext('webgl2');
    probe?.getExtension('WEBGL_lose_context')?.loseContext(); // Browsers allow a few contexts at once.
    canDraw = !!probe;
  }
  return canDraw;
}

/** A studio for one cat at a time: its renderer, its light and its camera. Throws without WebGL. */
export function catStudio() {
  if (!hasWebgl()) throw new Error('This browser has no WebGL.');
  const renderer = new WebGLRenderer({ antialias: true, alpha: true });
  renderer.toneMapping = NeutralToneMapping;
  const scene = new Scene();
  roomLight(renderer, scene, 0.58);
  // A warm lamp in front, and the farm's neon on the edges.
  for (const [color, power, at] of [
    ['#fff1dc', 1.6, [-4, 9, 6.5]],
    ['#ff4fc3', 2.2, [6, 3, -5]],
    ['#4fd8ff', 1.6, [-6, 2, -5]],
  ] as const) {
    const lamp = new DirectionalLight(color, power);
    lamp.position.fromArray(at);
    lamp.castShadow = at[2] > 0;
    lamp.shadow.radius = 5;
    lamp.shadow.mapSize.setScalar(1024);
    lamp.shadow.camera = new OrthographicCamera(-2.4, 2.4, 3, -2, 5, 18);
    lamp.shadow.normalBias = 0.03;
    scene.add(lamp);
  }
  return { renderer, scene, skins: catSkins(), camera: new PerspectiveCamera(22, 1, 1, 30) };
}
export type CatStudio = ReturnType<typeof catStudio>;

/** Frames a cat for its picture: as large whatever its size, like its flat drawing. */
export function frameCat(camera: PerspectiveCamera, { seed, risk }: Pick<CatTag, 'seed' | 'risk'>) {
  const { size } = traits(seed);
  const [middle, side] = CAT_FRAME[risk];
  camera.position.set(0, (middle + 0.55) * size, ((side / 2) * size) / Math.tan((camera.fov * Math.PI) / 360));
  camera.lookAt(0, middle * size, 0);
  camera.updateMatrixWorld();
}

/** A casino chip lying flat, its top at y = 0: `color` with white marks. */
export function chipPieces({ n, disc, ring }: Shapes, radius: number, height: number, color: string) {
  const y = -height / 2;
  const slice = (i: number) =>
    new CylinderGeometry(radius, radius, height, n(4, 1), 1, false, (i * Math.PI) / 6, Math.PI / 6);
  return [
    ...Array.from({ length: 12 }, (_, i) => piece(slice(i), i % 2 ? color : '#fff7ea', [0, y, 0])),
    disc(radius * 0.78, height * 1.06, color, [0, y, 0]),
    disc(radius * 0.66, height * 1.12, '#fff7ea', [0, y, 0]),
    disc(radius * 0.6, height * 1.18, color, [0, y, 0]),
    ring(radius * 0.3, radius * 0.045, Math.PI * 2, 'gold', [0, height * 0.09, 0], [QUARTER, 0, 0], [1, 1, 0.5]),
  ];
}

/** Soft round shadows to lay under `count` cats. */
export function softShadows(count: number) {
  const geometry = new RingGeometry(0, 1, 28, 6).rotateX(-QUARTER);
  const position = geometry.getAttribute('position');
  const rgba = new Float32Array(position.count * 4);
  for (let i = 0; i < position.count; i++)
    rgba[i * 4 + 3] = 0.7 * Math.max(0, 1 - Math.hypot(position.getX(i), position.getZ(i))) ** 1.4;
  geometry.setAttribute('color', new BufferAttribute(rgba, 4));
  const material = new MeshBasicMaterial({ vertexColors: true, transparent: true, depthWrite: false });
  const shadows = new InstancedMesh(geometry, material, count);
  for (let i = 0; i < count; i++) shadows.setMatrixAt(i, new Matrix4());
  return shadows;
}

/**
 * Runs a scene in `element`, only while it can be seen: every frame, or once
 * for each `ask` when it is `still`. `resize` hears of the element's size,
 * `draw` gets the seconds since the last frame, 0 for a first or a still one.
 */
export function runScene(
  element: HTMLElement,
  renderer: WebGLRenderer,
  { still, resize, draw }: { still: boolean; resize: (w: number, h: number) => void; draw: (dt: number) => void },
) {
  const canvas = renderer.domElement;
  let [frame, last, seen] = [0, 0, false];
  const step = (now: number) => {
    frame = 0;
    draw(last && !still ? Math.min(0.05, (now - last) / 1000) : 0);
    last = now;
    if (!still) ask();
  };
  function ask() {
    if (seen && !document.hidden) frame ||= requestAnimationFrame(step);
    else last = 0;
  }
  const sizer = new ResizeObserver(() => {
    const { clientWidth: w, clientHeight: h } = element;
    if (!w || !h) return;
    renderer.setPixelRatio(Math.min(devicePixelRatio, innerWidth > 1600 ? 1.5 : 2));
    renderer.setSize(w, h, false);
    resize(w, h);
    // Resizing wipes the canvas: draw again before it shows.
    draw(0);
  });
  const sight = new IntersectionObserver(([entry]) => {
    seen = !!entry?.isIntersecting;
    ask();
  });
  Object.assign(canvas.style, { position: 'absolute', inset: '0', width: '100%', height: '100%' });
  element.prepend(canvas);
  sizer.observe(element);
  sight.observe(element);
  document.addEventListener('visibilitychange', ask);
  canvas.addEventListener('webglcontextrestored', ask);
  return {
    ask,
    stop() {
      cancelAnimationFrame(frame);
      sizer.disconnect();
      sight.disconnect();
      document.removeEventListener('visibilitychange', ask);
      renderer.dispose();
      // Browsers keep few contexts: give this one back now.
      renderer.forceContextLoss();
      canvas.remove();
    },
  };
}
