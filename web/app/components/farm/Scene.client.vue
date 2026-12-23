<script lang="ts">
import {
  BufferGeometry,
  CapsuleGeometry,
  CatmullRomCurve3,
  Color,
  ConeGeometry,
  DirectionalLight,
  Euler,
  ExtrudeGeometry,
  Group,
  HemisphereLight,
  InstancedMesh,
  LatheGeometry,
  type Material,
  Matrix4,
  Mesh,
  MeshBasicMaterial,
  MeshStandardMaterial,
  NeutralToneMapping,
  PerspectiveCamera,
  PointLight,
  Quaternion,
  Scene,
  Shape,
  SphereGeometry,
  Vector2,
  Vector3,
  WebGLRenderer,
} from 'three';
import { SimplexNoise } from 'three/examples/jsm/math/SimplexNoise.js';
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js';

import {
  bakeCat,
  bakedSkin,
  buildCat,
  catSkins,
  chipPieces,
  disposeCat,
  mergeMetal,
  piece,
  roomLight,
  runScene,
  shapes,
  softShadows,
} from '~/utils/cat3d';

type Point = [x: number, y: number, z: number];
/** What things are made of: `glow` needs no light. */
type Stuff = 'matte' | 'gloss' | 'gold' | 'glow';
type Pieces = Partial<Record<Stuff, BufferGeometry[]>>;
type Kit = ReturnType<typeof shapes>;

const TURN = Math.PI * 2;
const QUARTER = Math.PI / 2;
const [WOOD, WHITE, BARN, ROOF] = ['#b79be8', '#f4ecff', '#e2284f', '#4b2f9c'];
const NEON = ['#ff5fc0', '#4fd8ff', '#ffc531', '#8f7bff'];

/** The island: grass on top, violet rock under it, down to a point. */
function island(radius: number, noise: (x: number, y: number, z: number) => number): BufferGeometry {
  const outline = Array.from({ length: 13 }, (_, i) => new Vector2((radius * i) / 12, 0));
  for (const [r, y] of [
    [1.012, -0.12],
    [1.015, -0.34],
    [0.985, -0.6],
    [0.92, -0.85],
    [0.86, -1.7],
    [0.7, -3],
    [0.5, -4.6],
    [0.27, -6],
    [0.08, -6.9],
    [0, -7.1],
  ] as const)
    outline.push(new Vector2(radius * r, y));
  // From its foot up, or it would be inside out.
  const geometry = new LatheGeometry(outline.reverse(), 96, Math.PI);
  const position = geometry.getAttribute('position');
  for (let i = 0; i < position.count; i++) {
    const [x, y, z] = [position.getX(i), position.getY(i), position.getZ(i)];
    const angle = Math.atan2(x, z);
    const [u, v] = [Math.sin(angle), Math.cos(angle)];
    const edge = Math.min(1, Math.hypot(x, z) / radius) ** 3 + (y < -0.8 ? 0.6 : 0);
    const swell = 1 + 0.06 * noise(u * 1.4, 3, v * 1.4) * edge + (y < -0.8 ? 0.2 * noise(u * 3, y * 0.6, v * 3) : 0);
    position.setXYZ(i, x * swell, y, z * swell);
  }
  geometry.computeVertexNormals();
  const [grass, dew, moss, rock, deep, seam] = ['#2f9a86', '#3fbf9a', '#3b6fae', '#7a5fd6', '#2f1f78', '#ff7fd0'].map(
    (c) => new Color(c),
  ) as Color[];
  return piece(geometry, ({ x, y, z }, out) => {
    if (y > -0.5) {
      const n = noise(x * 0.16, 1, z * 0.16) * 0.5 + 0.5;
      out.lerpColors(grass!, dew!, n).lerp(moss!, Math.min(1, Math.hypot(x, z) / radius) ** 4 * 0.75);
    } else
      out
        .lerpColors(rock!, deep!, Math.min(1, -y / 6))
        .lerp(seam!, Math.max(0, Math.sin(y * 4 + noise(x * 0.3, y, z * 0.3)) - 0.86) * 2);
  });
}

function barn({ box, disc, ring, ball }: Kit): Pieces {
  const wall = new Shape(
    [
      [-3, 0],
      [3, 0],
      [3, 2.7],
      [2.2, 4.2],
      [0, 5.2],
      [-2.2, 4.2],
      [-3, 2.7],
    ].map(([x, y]) => new Vector2(x, y)),
  );
  const slab = (from: readonly [number, number], to: readonly [number, number], x: 1 | -1) => {
    const [dx, dy] = [to[0] - from[0], to[1] - from[1]];
    return box(
      [Math.hypot(dx, dy) + 0.12, 0.2, 5.7],
      0.08,
      ROOF,
      [(x * (from[0] + to[0])) / 2, (from[1] + to[1]) / 2 + 0.08, -2.5],
      [0, 0, x * Math.atan2(dy, dx)],
    );
  };
  const bar = (from: readonly [number, number], to: readonly [number, number], z = 0.06, wide = 0.16) => {
    const [dx, dy] = [to[0] - from[0], to[1] - from[1]];
    return box(
      [Math.hypot(dx, dy), wide, 0.1],
      0,
      WHITE,
      [(from[0] + to[0]) / 2, (from[1] + to[1]) / 2, z],
      [0, 0, Math.atan2(dy, dx)],
    );
  };
  const leaf = (x: 1 | -1) =>
    [
      box([1.25, 2.4, 0.1], 0, BARN, [0, 1.2, 0]),
      bar([-0.6, 0.06], [0.6, 0.06]),
      bar([-0.6, 2.34], [0.6, 2.34]),
      bar([-0.6, 0.1], [0.6, 2.3]),
      bar([-0.6, 2.3], [0.6, 0.1]),
      bar([-0.58, 0], [-0.58, 2.4]),
      bar([0.58, 0], [0.58, 2.4]),
    ].map((p) => p.applyMatrix4(new Matrix4().makeRotationY(-x * 0.5).setPosition(x * 1.85, 0, 0.36)));
  const planks = Array.from({ length: 7 }, (_, i) => -2.55 + i * 0.85);
  return {
    matte: [
      piece(new ExtrudeGeometry(wall, { depth: 5, bevelEnabled: false }), BARN, [0, 0, -5]),
      ...planks.map((x) =>
        box([0.05, 3.9 - Math.abs(x) * 0.35, 0.05], 0, '#a81b40', [x, (3.9 - Math.abs(x) * 0.35) / 2, 0.01]),
      ),
      ...([1, -1] as const).flatMap((x) => [
        slab([3.25, 2.35], [2.2, 4.25], x),
        slab([2.3, 4.2], [-0.05, 5.27], x),
        ...leaf(x),
        bar([x * 2.98, 0], [x * 2.98, 2.7]),
        bar([x * 3, 2.7], [x * 2.2, 4.2]),
        bar([x * 2.2, 4.2], [0, 5.2]),
      ]),
      bar([-1.3, 2.5], [1.3, 2.5], 0.08, 0.2),
      bar([-1.25, 0], [-1.25, 2.5], 0.08),
      bar([1.25, 0], [1.25, 2.5], 0.08),
      ring(0.52, 0.07, TURN, WHITE, [0, 3.62, 0.06]),
      bar([-0.5, 3.62], [0.5, 3.62], 0.1, 0.07),
      bar([0, 3.12], [0, 4.12], 0.1, 0.07),
      // Straw, with room for a nap.
      ball(0.8, '#e8b04a', [-0.5, 0.1, 0.1], [0, 0, 0], [1, 0.6, 0.3]),
      ball(0.7, '#d99a38', [0.6, 0.1, 0.1], [0, 0, 0], [1, 0.5, 0.3]),
    ],
    glow: [
      box([2.4, 2.4, 0.04], 0, '#ffb14a', [0, 1.2, 0.02]),
      box([1.7, 1.8, 0.04], 0, '#ffd07a', [0, 0.9, 0.03]),
      disc(0.5, 0.04, '#ffc866', [0, 3.62, 0.03], [Math.PI / 2, 0, 0]),
    ],
  };
}

/** The farm's savings: a silo of casino chips under a dome with ears. */
function silo(kit: Kit): Pieces {
  const chips = Array.from({ length: 10 }, (_, i) =>
    chipPieces(kit, 1.15, 0.44, ['#d61f69', '#1297ad', '#e09c12', '#6d3df0'][i % 4]!)
      .slice(0, i === 9 ? undefined : 12)
      .map((p) =>
        p.applyMatrix4(
          new Matrix4()
            .makeRotationY(i * 0.7)
            .setPosition(Math.sin(i * 2.3) * 0.05, 0.44 * (i + 1), Math.cos(i * 1.9) * 0.05),
        ),
      ),
  ).flat();
  const ear = (x: number) =>
    piece(new ConeGeometry(0.36, 0.62, kit.n(20)), ROOF, [x * 0.62, 5.42, 0], [0, 0, -x * 0.42], [1, 1, 0.6]);
  return {
    gloss: [
      ...chips.filter((p) => !p.userData.gold),
      piece(
        new SphereGeometry(1.12, kit.n(32), kit.n(14), 0, TURN, 0, Math.PI / 2),
        ROOF,
        [0, 4.4, 0],
        [0, 0, 0],
        [1, 0.85, 1],
      ),
      ear(1),
      ear(-1),
    ],
  };
}

/** A water tower, except that cats do not care for water. */
function tower({ box, disc, limb, ring, ball }: Kit): Pieces {
  const feet = [
    [-1, -1],
    [1, -1],
    [1, 1],
    [-1, 1],
  ] as const;
  const at = (i: number, y: number): Point => {
    const k = 1.35 - y * 0.12;
    return [feet[i % 4]![0] * k, y, feet[i % 4]![1] * k];
  };
  // M I L K, in strokes: [x, y, length, angle].
  const word = (
    [
      [-0.98, 0, 0.5, 90],
      [-0.86, 0.07, 0.34, -60],
      [-0.7, 0.07, 0.34, 60],
      [-0.58, 0, 0.5, 90],
      [-0.3, 0, 0.5, 90],
      [-0.02, 0, 0.5, 90],
      [0.13, -0.21, 0.3, 0],
      [0.5, 0, 0.5, 90],
      [0.64, 0.11, 0.36, 48],
      [0.66, -0.12, 0.36, -48],
    ] as const
  ).map(([x, y, length, angle]) => {
    const bend = x / 1.5;
    return box(
      [length, 0.09, 0.08],
      0,
      BARN,
      [Math.sin(bend) * 1.5, 4.75 + y, Math.cos(bend) * 1.5],
      new Quaternion()
        .setFromAxisAngle(new Vector3(0, 1, 0), bend)
        .multiply(new Quaternion().setFromAxisAngle(new Vector3(0, 0, 1), (angle * Math.PI) / 180)),
    );
  });
  return {
    matte: [
      ...[0, 1, 2, 3].flatMap((i) => [
        limb(at(i, 0), at(i, 3.7), 0.09, WOOD),
        limb(at(i, 0.4), at(i + 1, 2), 0.045, WOOD),
        limb(at(i, 2), at(i + 1, 3.5), 0.045, WOOD),
      ]),
      disc(1.7, 0.16, WOOD, [0, 3.72, 0]),
      piece(new ConeGeometry(1.75, 1.15, 28), ROOF, [0, 6.45, 0]),
      ...word,
    ],
    gloss: [
      disc(1.46, 2.1, WHITE, [0, 4.84, 0]),
      ring(1.47, 0.05, TURN, '#4fd8ff', [0, 4.1, 0], [Math.PI / 2, 0, 0]),
      ring(1.47, 0.05, TURN, '#4fd8ff', [0, 5.45, 0], [Math.PI / 2, 0, 0]),
      limb([0, 3.6, 0], [0, 2.9, 0], 0.09, '#c9d3e6'),
      // A puddle of it, which is the point.
      ball(0.8, '#ffffff', [0, 0, 0], [0, 0, 0], [1, 0.05, 0.8]),
    ],
  };
}

function pond({ ball, disc }: Kit, random: () => number): Pieces {
  const shore = Array.from({ length: 22 }, (_, i) => {
    const angle = (i / 22) * TURN;
    const r = 0.26 + random() * 0.18;
    return ball(
      r,
      ['#9c86e6', '#7a64cf', '#b7a5f2'][i % 3]!,
      [Math.cos(angle) * 3.05, 0.02, Math.sin(angle) * 2.2],
      [0, random() * 3, 0],
      [1.25, 0.65, 1],
    );
  });
  return {
    matte: [
      ...shore,
      ...[
        [-1.4, 0.7, 0.5],
        [1.5, -0.6, 0.42],
        [0.9, 1.1, 0.34],
      ].map(([x, z, r]) => disc(r!, 0.05, '#2fbf71', [x!, 0.09, z!])),
    ],
    gloss: [disc(1, 0.12, '#1d9fd0', [0, 0.01, 0], [0, 0, 0], [3, 1, 2.15])],
    glow: [ball(0.13, '#ff8fd2', [-1.4, 0.2, 0.7]), ball(0.1, '#ff8fd2', [1.5, 0.18, -0.6])],
  };
}

/** Money does grow on it. It is chips, and they are not worth anything. */
function tree(kit: Kit, random: () => number, leaves: string, tint: string): Pieces {
  const crown = [
    [0, 3, 0, 1.25],
    [-0.85, 2.5, 0.2, 0.85],
    [0.85, 2.55, 0.1, 0.9],
    [0.1, 2.4, 0.75, 0.85],
    [0, 3.8, -0.1, 0.8],
  ] as const;
  const fruit = Array.from({ length: 7 }, () => {
    const [x, y, z, r] = crown[Math.floor(random() * 5)]!;
    const [a, b] = [random() * TURN, random() * 1.6 - 0.5];
    return kit.disc(
      0.17,
      0.06,
      'gold',
      [x + Math.cos(b) * Math.sin(a) * r, y + Math.sin(b) * r, z + Math.cos(b) * Math.cos(a) * r],
      [Math.PI / 2, 0, 0],
    );
  });
  const [dark, light] = [new Color(leaves), new Color(tint)];
  return {
    matte: [
      kit.limb([0, 0, 0], [0.05, 2.3, 0], 0.2, '#6b4fae'),
      ...crown.map(([x, y, z, r]) =>
        kit.ball(r, (p, out) => out.lerpColors(dark, light, Math.min(1, Math.max(0, (p.y - 1.7) / 2.6))), [x, y, z]),
      ),
    ],
    gold: fruit,
  };
}

/** A bale of hay, flat on top: cats insist. */
const bale = ({ box }: Kit, y = 0, turn = 0): BufferGeometry[] =>
  [
    box([1.9, 0.95, 1.25], 0.12, '#eab54f', [0, 0.48, 0]),
    box([0.09, 0.98, 1.29], 0.04, '#b9772a', [-0.5, 0.48, 0]),
    box([0.09, 0.98, 1.29], 0.04, '#b9772a', [0.5, 0.48, 0]),
  ].map((p) => p.applyMatrix4(new Matrix4().makeRotationY(turn).setPosition(0, y, 0)));

/** Rows of chips, nearly ripe. */
function crops(kit: Kit): Pieces {
  const pieces: Required<Pick<Pieces, 'matte' | 'gloss'>> = { matte: [], gloss: [] };
  for (let row = 0; row < 3; row++) {
    pieces.matte.push(kit.limb([-2.2, 0, row * 1.25 - 1.25], [2.2, 0, row * 1.25 - 1.25], 0.3, '#5a3a86'));
    for (let i = 0; i < 5; i++) {
      const [x, z, tall] = [i * 1 - 2, row * 1.25 - 1.25, 0.62 + ((i * 7 + row * 5) % 4) * 0.1];
      pieces.matte.push(
        kit.limb([x, 0.2, z], [x, tall, z], 0.035, '#38c77f'),
        ...[-1, 1].map((s) => kit.ball(0.17, '#38c77f', [x + s * 0.17, 0.42, z], [0, 0, s * 0.5], [1, 0.25, 0.55])),
      );
      pieces.gloss.push(
        ...chipPieces(kit, 0.27, 0.1, NEON[(i + row) % 4]!)
          .filter((p) => !p.userData.gold)
          .map((p) =>
            p.applyMatrix4(new Matrix4().makeRotationX(Math.PI / 2 - 0.15).setPosition(x, tall + 0.24, z + 0.05)),
          ),
      );
    }
  }
  return pieces;
}

/** The whole farm, merged into one mesh for each thing it is made of. */
function buildFarm(spread: number, scale: number) {
  const random = mulberry32(7);
  const simplex = new SimplexNoise({ random });
  const kit = shapes(0.55);
  const radius = 13 * spread;
  const all: Record<Stuff, BufferGeometry[]> = {
    matte: [island(radius, (x, y, z) => simplex.noise3d(x, y, z))],
    gloss: [],
    gold: [],
    glow: [],
  };
  /** What cats keep clear of. */
  const solid: { x: number; z: number; r: number }[] = [];
  /** Where cats climb. */
  const perches: Vector3[] = [];

  /** Stands a thing on the island, the ground it takes given as circles and the seats it offers as points, in its own space. */
  function stand(
    x: number,
    z: number,
    turn: number,
    pieces: Pieces,
    ground: [x: number, z: number, r: number][] = [],
    seats: Point[] = [],
    size = 1,
  ) {
    const place = new Matrix4().compose(
      new Vector3(x * spread, 0, z * spread),
      new Quaternion().setFromAxisAngle(new Vector3(0, 1, 0), turn),
      new Vector3().setScalar(size * scale),
    );
    for (const [stuff, some] of Object.entries(pieces) as [Stuff, BufferGeometry[]][])
      for (const p of some) all[stuff].push(p.applyMatrix4(place));
    for (const [gx, gz, r] of ground) {
      const at = new Vector3(gx, 0, gz).applyMatrix4(place);
      solid.push({ x: at.x, z: at.z, r: r * size * scale });
    }
    for (const seat of seats) perches.push(new Vector3(...seat).applyMatrix4(place));
  }

  stand(
    -3.6,
    -4.6,
    0.22,
    barn(kit),
    [
      [-1.5, -1.2, 2.2],
      [1.5, -1.2, 2.2],
      [-1.5, -3.8, 2.2],
      [1.5, -3.8, 2.2],
    ],
    [
      [0, 5.38, -1.1],
      [0, 5.38, -3.9],
    ],
  );
  stand(1.5, -8.6, 0, silo(kit), [[0, 0, 1.6]], []);
  stand(7.2, -6.6, -0.35, tower(kit), [[0, 0, 2]], []);
  stand(6.9, 3.3, -0.2, pond(kit, random), [
    [-1.3, 0, 2.4],
    [1.3, 0, 2.4],
  ]);
  stand(-8.2, 2.6, 0.35, crops(kit), [
    [-1.6, 0, 2],
    [0, 0, 2.1],
    [1.6, 0, 2],
  ]);
  stand(-10.4, -2.4, 0, tree(kit, random, '#a3278f', '#ff7fd0'), [[0, 0, 0.9]]);
  stand(10.9, -2, 1, tree(kit, random, '#5b35c9', '#b59bff'), [[0, 0, 0.9]], [], 0.9);
  stand(4.4, -10.4, 2, tree(kit, random, '#1f7fae', '#6fe3ff'), [[0, 0, 0.9]], [], 0.8);
  stand(0.9, -3.9, -0.25, { matte: [...bale(kit, 0, 0), ...bale(kit, 0.95, 0.35)] }, [[0, 0, 1.2]], [[0, 1.92, 0]]);
  stand(3, -3.4, 0.5, { matte: bale(kit) }, [[0, 0, 1.2]], [[0, 0.96, 0]]);
  stand(-10.2, 6.2, 1, { matte: bale(kit) }, [[0, 0, 1.2]], [[0, 0.96, 0]]);

  // Stones from the barn's door to the edge, and to the pond.
  const stones: BufferGeometry[] = [];
  const way = (points: [number, number][], count: number) => {
    const curve = new CatmullRomCurve3(points.map(([x, z]) => new Vector3(x * spread, 0, z * spread)));
    for (const p of curve.getSpacedPoints(count))
      stones.push(
        kit.disc(
          0.4 + random() * 0.16,
          0.09,
          ['#a694ea', '#8f7bdc', '#bcaef5'][Math.floor(random() * 3)]!,
          [p.x + random() * 0.4 - 0.2, 0.02, p.z + random() * 0.3 - 0.15],
          [0, random() * 3, 0],
          [1, 1, 0.8],
        ),
      );
  };
  way(
    [
      [-3.2, -3.4],
      [-2.4, 0],
      [-0.4, 3.4],
      [0.6, 7],
      [0.4, 11.4],
    ],
    15,
  );
  way(
    [
      [-0.4, 2.6],
      [1.6, 2.2],
      [3.2, 2.6],
    ],
    4,
  );
  all.matte.push(...stones);

  // Grass, flowers, and a fence with a gap to look through.
  const free = (x: number, z: number, room: number) => solid.every((s) => Math.hypot(x - s.x, z - s.z) > s.r + room);
  for (let i = 0; i < 230; i++) {
    const [angle, r] = [random() * TURN, Math.sqrt(random()) * radius * 0.96];
    const [x, z] = [Math.sin(angle) * r, Math.cos(angle) * r];
    if (!free(x, z, -0.2)) continue;
    if (i % 5)
      for (const lean of [-0.35, 0, 0.35])
        all.matte.push(
          piece(
            new ConeGeometry(0.05, 0.34 + random() * 0.2, 3, 1, true),
            ['#57d3a8', '#3fb894', '#6f9fe8'][i % 3]!,
            [x + lean * 0.25, 0.17, z],
            [0, 0, -lean],
          ),
        );
    else {
      all.matte.push(piece(new ConeGeometry(0.025, 0.34, 3, 1, true), '#57d3a8', [x, 0.17, z]));
      all.glow.push(kit.ball(0.075, NEON[i % 4]!, [x, 0.38, z]));
    }
  }
  const post = (angle: number, y: number): Point => {
    const r = radius * (0.955 + 0.05 * simplex.noise3d(Math.sin(angle) * 1.4, 3, Math.cos(angle) * 1.4));
    return [Math.sin(angle) * r, y, Math.cos(angle) * r];
  };
  const posts = Math.round(44 * spread);
  const angleOf = (i: number) => 0.5 + (i / posts) * (TURN - 1);
  for (let i = 0; i <= posts; i++) {
    all.matte.push(kit.limb(post(angleOf(i), 0), post(angleOf(i), 0.85), 0.09, WHITE));
    if (i < posts)
      for (const y of [0.35, 0.68])
        all.matte.push(kit.limb(post(angleOf(i), y), post(angleOf(i + 1), y), 0.045, WHITE));
  }

  const materials = {
    matte: new MeshStandardMaterial({ vertexColors: true, roughness: 0.85 }),
    ...catSkins(),
    glow: new MeshBasicMaterial({ vertexColors: true, toneMapped: false }),
  };
  const group = new Group();
  for (const stuff of ['matte', 'gloss', 'gold', 'glow'] as const) {
    const mesh = new Mesh(mergeGeometries(all[stuff]), stuff === 'gloss' ? materials.porcelain : materials[stuff]);
    for (const p of all[stuff]) p.dispose();
    mesh.castShadow = mesh.receiveShadow = stuff !== 'glow';
    group.add(mesh);
  }
  return { group, materials, radius, solid, perches, free };
}
</script>

<script setup lang="ts">
import type { Cat, Play } from '~/utils/api';
import type { Rig } from '~/utils/cat3d';

/**
 * The farm and its cats. They hop about, sit, wave and wash; the ones that do
 * not play sleep. Their plays show as they happen: a chip over a cat that bet,
 * a hop and coins for a win, a small rain cloud for a loss. A drag turns the
 * island, a pinch (or ctrl and the wheel) brings it closer, and swipes up and
 * down are the page's. Pointing at a cat or focusing it names it; a click
 * makes it talk and picks it. It fills its parent's box.
 */
const props = defineProps<{ cats: Cat[] }>();
const emit = defineEmits<{ pick: [cat: Cat] }>();

const root = useTemplateRef<HTMLElement>('root');
const webgl = ref(true);
/** A phone's farm is smaller, and so is its crowd. */
const small = ref(false);
const shown = computed(() => props.cats.slice(0, small.value ? 18 : 40));
const more = computed(() => props.cats.length - shown.value.length);

/** The cat under the pointer, or in focus. */
const near = ref<Cat | null>(null);
const focused = ref(false);
const said = ref<{ cat: Cat; line: string } | null>(null);
const floats = ref<{ id: number; x: number; y: number; text: string }[]>([]);
let quiet: ReturnType<typeof setTimeout> | undefined;

/** Set once the scene runs. */
let farm:
  { poke(id: number): Mood | undefined; react(play: Play): void; sync(): void; ask(): void; stop(): void } | undefined;

function poke(cat: Cat) {
  const mood = farm?.poke(cat.id) ?? moodOf(cat);
  said.value = {
    cat,
    line: catLine(cat, ({ sleep: 'sleep', happy: 'won', sad: 'lost', idle: 'click' } as const)[mood]),
  };
  clearTimeout(quiet);
  quiet = setTimeout(() => (said.value = null), 4_500);
  emit('pick', cat);
}

useLive((event) => event.type === 'play' && farm?.react(event.play));
watch(shown, () => farm?.sync());
watch([near, said], () => farm?.ask());

/** How large a cat is on the farm, and how fast it hops, in the farm's units. */
const SIZE = 0.6;
const SPEED = 1.5;
/** The other way round is shorter. */
const toward = (to: number, from: number) => ((((to - from) % TURN) + TURN * 1.5) % TURN) - Math.PI;

// A .client component shows a placeholder before its own template: the scene starts once the element is there.
let started = false;
watch(
  root,
  (element) => {
    if (!element || started) return;
    started = true;
    start(element);
  },
  { flush: 'post', immediate: true },
);

function start(element: HTMLElement) {
  small.value = element.clientWidth < 640;
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  let renderer: WebGLRenderer;
  try {
    if (!hasWebgl()) throw new Error('This browser has no WebGL.');
    renderer = new WebGLRenderer({ antialias: true, alpha: true });
  } catch {
    webgl.value = false;
    return;
  }
  renderer.toneMapping = NeutralToneMapping;
  // The scenery stands still: its shadows are drawn once. Cats have soft round ones of their own.
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.autoUpdate = false;
  renderer.shadowMap.needsUpdate = true;
  const canvas = renderer.domElement;
  const redraw = () => (renderer.shadowMap.needsUpdate = true);
  canvas.addEventListener('webglcontextrestored', redraw);

  const scene = new Scene();
  const camera = new PerspectiveCamera(28, 1, 1, 200);
  roomLight(renderer, scene, 0.3);
  const land = buildFarm(small.value ? 0.8 : 1, small.value ? 0.88 : 1);
  scene.add(land.group);
  scene.add(new HemisphereLight('#b3a6ff', '#241650', 1.2));
  for (const [color, power, at] of [
    ['#ffe6c4', 1.9, [-9, 17, 13]],
    ['#ff4fc3', 1.7, [12, 7, -11]],
    ['#4fd8ff', 1.3, [-13, 6, -9]],
  ] as const) {
    const lamp = new DirectionalLight(color, power);
    lamp.position.fromArray(at);
    if (at[2] > 0) {
      lamp.castShadow = true;
      lamp.shadow.mapSize.setScalar(2048);
      Object.assign(lamp.shadow.camera, { left: -16, right: 16, top: 14, bottom: -14, near: 2, far: 50 });
      lamp.shadow.normalBias = 0.06;
      lamp.shadow.radius = 3;
    }
    scene.add(lamp);
  }
  const lantern = new PointLight('#ffa94d', 45, 11, 1.8);
  lantern.position.set(-3, 2.2, -2.6);
  scene.add(lantern);

  // What the cats are made of: `skins` dresses the rigs, which are only ever baked, never drawn.
  const skin = bakedSkin();
  const skins = catSkins();
  const kit = shapes(0.6);
  const most = shown.value.length || 40;
  // Instanced meshes have materials of their own: one shared with plain meshes would have three.js weigh
  // its shader again for every mesh, every frame.
  const pool = (geometry: BufferGeometry, material: Material, count: number) => {
    const mesh = new InstancedMesh(geometry, material, count);
    mesh.count = 0;
    mesh.frustumCulled = false;
    scene.add(mesh);
    return mesh;
  };
  const shadows = softShadows(40);
  shadows.frustumCulled = false;
  scene.add(shadows);
  const metal = bakedSkin();
  const coins = pool(mergeMetal([kit.disc(0.15, 0.04, 'gold', [0, 0, 0], [QUARTER, 0, 0])]), metal, 64);
  const chips = pool(mergeMetal(chipPieces(kit, 0.24, 0.07, '#d61f69')), metal, 40);
  const clouds = pool(
    mergeGeometries(
      (
        [
          [0, 0, 0, 0.3],
          [-0.3, -0.06, 0, 0.23],
          [0.3, -0.05, 0.02, 0.22],
          [0.1, 0.16, 0.04, 0.2],
        ] as const
      ).map(([x, y, z, r]) => kit.ball(r, '#bdb3e6', [x, y, z])),
    ),
    land.materials.matte.clone(),
    12,
  );
  const drops = pool(piece(new CapsuleGeometry(0.025, 0.1, 2, 5), '#7fd8ff'), land.materials.glow.clone(), 48);

  interface Pet {
    cat: Cat;
    rig?: Rig;
    /** The mood it is baked in. */
    mood?: Mood;
    group: Group;
    body: Mesh;
    shoulder: Group;
    paw: Mesh;
    rest: Quaternion;
    wash: Quaternion;
    at: Vector3;
    from: Vector3;
    to: Vector3 | null;
    yaw: number;
    face: number;
    doing: 'sit' | 'wave' | 'wash' | 'hop';
    until: number;
    /** How much it waves and washes now, from 0 to 1. */
    waving: number;
    washing: number;
    jumped: number;
    happyUntil: number;
    sadUntil: number;
    bet: boolean;
    born: number;
    phase: number;
    perch: boolean;
  }
  const pets = new Map<number, Pet>();
  const queue = new Set<Pet>();
  const clock = () => performance.now() / 1000;
  const moodNow = (pet: Pet, now: number): Mood =>
    now < pet.happyUntil ? 'happy' : now < pet.sadUntil ? 'sad' : moodOf(pet.cat);

  /** Room for a cat: off the scenery, and clear of the others and of where they go. */
  const roomy = (x: number, z: number, self?: Pet) =>
    Math.hypot(x, z) < land.radius * 0.84 &&
    land.free(x, z, 0.8) &&
    [...pets.values()].every(
      (pet) =>
        pet === self ||
        (Math.hypot(pet.at.x - x, pet.at.z - z) > 1.3 && (!pet.to || Math.hypot(pet.to.x - x, pet.to.z - z) > 1.3)),
    );

  function place(asleep: boolean): { at: Vector3; perch: boolean } {
    // The sleepers take the best beds first: the barn's roof and the bales.
    if (asleep)
      for (const perch of land.perches)
        if ([...pets.values()].every((pet) => pet.at.distanceTo(perch) > 0.5))
          return { at: perch.clone(), perch: true };
    for (let i = 0; i < 80; i++) {
      const [angle, r] = [Math.random() * TURN, Math.sqrt(Math.random()) * land.radius * 0.84];
      const [x, z] = [Math.sin(angle) * r, Math.cos(angle) * r];
      if (roomy(x, z) || i === 79) return { at: new Vector3(x, 0, z), perch: false };
    }
    return { at: new Vector3(), perch: false };
  }

  function adopt(cat: Cat): Pet {
    const [body, paw] = [new Mesh(new BufferGeometry(), skin), new Mesh(new BufferGeometry(), skin)];
    const shoulder = new Group();
    shoulder.matrixAutoUpdate = false;
    shoulder.add(paw);
    const group = new Group();
    group.add(body, shoulder);
    const { at, perch } = place(moodOf(cat) === 'sleep');
    const pet: Pet = {
      cat,
      group,
      body,
      shoulder,
      paw,
      rest: new Quaternion(),
      wash: new Quaternion(),
      at,
      from: at.clone(),
      to: null,
      // Facing the camera, more or less.
      yaw: (Math.random() - 0.5) * 1.6,
      face: 0,
      doing: 'sit',
      until: clock() + Math.random() * 4,
      waving: 0,
      washing: 0,
      jumped: -9,
      happyUntil: 0,
      sadUntil: 0,
      bet: false,
      born: 0,
      phase: Math.random(),
      perch,
    };
    pet.face = pet.yaw;
    queue.add(pet);
    return pet;
  }

  function bake(pet: Pet) {
    pet.rig ??= buildCat(pet.cat.seed, pet.cat.risk, skins, 0.4);
    const mood = moodNow(pet, clock());
    const baked = bakeCat(pet.rig, mood);
    pet.body.geometry.dispose();
    pet.paw.geometry.dispose();
    pet.body.geometry = baked.body;
    pet.paw.geometry = baked.paw;
    pet.shoulder.matrix.copy(baked.shoulder);
    Object.assign(pet, { rest: baked.rest, wash: baked.wash, mood });
    if (!pet.group.parent) {
      scene.add(pet.group);
      pet.born = clock();
    }
  }

  function release(pet: Pet) {
    scene.remove(pet.group);
    pet.body.geometry.dispose();
    pet.paw.geometry.dispose();
    if (pet.rig) disposeCat(pet.rig);
    queue.delete(pet);
    pets.delete(pet.cat.id);
  }

  function sync() {
    const ids = new Set(shown.value.map(({ id }) => id));
    for (const pet of pets.values()) if (!ids.has(pet.cat.id)) release(pet);
    for (const cat of shown.value) {
      const pet = pets.get(cat.id);
      if (!pet) pets.set(cat.id, adopt(cat));
      else {
        if (pet.cat.seed !== cat.seed || pet.cat.risk !== cat.risk) {
          if (pet.rig) disposeCat(pet.rig);
          pet.rig = undefined;
          queue.add(pet);
        }
        pet.cat = cat;
      }
    }
    loop.ask();
  }

  /** What it does next, once it is done with what it does. */
  function next(pet: Pet, now: number) {
    pet.doing = 'sit';
    pet.until = now + 2 + Math.random() * 4;
    if (pet.mood === 'sleep') return;
    const roll = Math.random();
    if (roll < 0.25) pet.doing = 'wave';
    else if (roll < 0.4) pet.doing = 'wash';
    else if (roll < 0.8 && !pet.perch)
      for (let i = 0; i < 10; i++) {
        const [angle, far] = [Math.random() * TURN, 1.5 + Math.random() * 3];
        const [x, z] = [pet.at.x + Math.sin(angle) * far, pet.at.z + Math.cos(angle) * far];
        if (!roomy(x, z, pet) || !land.free((x + pet.at.x) / 2, (z + pet.at.z) / 2, 0.6)) continue;
        Object.assign(pet, { doing: 'hop', from: pet.at.clone(), to: new Vector3(x, 0, z), face: angle });
        pet.until = now + far / SPEED;
        return;
      }
  }

  const [lean, sway] = [new Quaternion(), new Vector3()];
  function animate(pet: Pet, dt: number, now: number) {
    const s = pet.rig?.side ?? 1;
    let lift = 0;
    if (dt && now > pet.until) {
      if (pet.to) {
        pet.at.copy(pet.to);
        pet.to = null;
      }
      next(pet, now);
    }
    if (pet.doing === 'hop' && pet.to) {
      const far = pet.from.distanceTo(pet.to);
      const k = Math.min(1, 1 - ((pet.until - now) * SPEED) / far);
      pet.at.lerpVectors(pet.from, pet.to, k);
      lift = Math.abs(Math.sin(k * Math.max(1, Math.round(far / 0.7)) * Math.PI)) * 0.35;
    }
    // A win: a leap with a twirl. A poke: a little hop.
    const since = now - pet.jumped;
    const leap = since < 0.75 ? Math.sin((since / 0.75) * Math.PI) : 0;
    lift = Math.max(lift, leap * (now < pet.happyUntil ? 1.1 : 0.45));
    const twirl = now < pet.happyUntil && since < 0.75 ? (since / 0.75) * TURN : 0;
    pet.yaw += dt ? toward(pet.face, pet.yaw) * (1 - Math.exp(-dt * 6)) : toward(pet.face, pet.yaw);

    const ease = dt ? 1 - Math.exp(-dt * 5) : 1;
    const awake = pet.mood === 'idle' || pet.mood === 'happy';
    pet.waving += ((pet.mood === 'happy' || (awake && pet.doing === 'wave') ? 1 : 0) - pet.waving) * ease;
    pet.washing += ((awake && pet.doing === 'wash' ? 1 : 0) - pet.washing) * ease;
    pet.paw.quaternion.copy(pet.rest).slerp(pet.wash, pet.washing);
    if (pet.washing > 0.01)
      pet.paw.quaternion.premultiply(lean.setFromAxisAngle(sway.set(1, 0, 0), pet.washing * 0.12 * Math.sin(now * 9)));
    if (pet.waving > 0.01) {
      const beat = now * 9 + pet.phase * 6;
      pet.paw.quaternion.premultiply(
        lean.setFromAxisAngle(sway.set(0, 0, 1), s * pet.waving * (0.12 + 0.26 * Math.sin(beat))),
      );
      pet.paw.quaternion.premultiply(
        lean.setFromAxisAngle(sway.set(1, 0, 0), pet.waving * (0.2 + 0.22 * Math.sin(beat + 1))),
      );
    }

    const breath = dt ? Math.sin(now * (pet.mood === 'sleep' ? 1.5 : 2.3) + pet.phase * 40) * 0.015 : 0;
    // It pops into the world, with a little overshoot.
    const age = dt ? Math.min(1, (now - pet.born) / 0.45) : 1;
    const pop = age < 1 ? 1 - (1 - age) ** 3 + Math.sin(age * Math.PI) * 0.15 : 1;
    const size = SIZE * pop;
    pet.group.position.set(pet.at.x, pet.at.y + lift, pet.at.z);
    pet.group.rotation.y = pet.yaw + twirl;
    pet.group.scale.set(size * (1 + breath / 2), size * (1 + breath), size * (1 + breath / 2));
    return lift;
  }

  // Coins in the air, after a win.
  const flying: { at: Vector3; v: Vector3; ground: number; spin: Vector3; life: number }[] = [];
  function burst(pet: Pet) {
    for (let i = 0; i < 14 && flying.length < 64; i++) {
      const angle = Math.random() * TURN;
      const out = 1 + Math.random() * 1.6;
      flying.push({
        at: pet.at.clone().setY(pet.at.y + 1.3 * SIZE),
        v: new Vector3(Math.sin(angle) * out, 4 + Math.random() * 2.5, Math.cos(angle) * out),
        ground: pet.at.y + 0.04,
        spin: new Vector3(Math.random() * 12, Math.random() * 12, 0),
        life: 1.5 + Math.random() * 0.4,
      });
    }
  }

  const [matrix, turn, euler, stretch, where] = [
    new Matrix4(),
    new Quaternion(),
    new Euler(),
    new Vector3(),
    new Vector3(),
  ];
  const set = (mesh: InstancedMesh, i: number, at: Vector3, size: number, q = turn.identity()) =>
    mesh.setMatrixAt(i, matrix.compose(at, q, stretch.setScalar(size)));

  // The camera turns about the island: by a drag, with a gentle drift, a little closer by a pinch.
  let [yaw, spin, zoom, width, height] = [0, 0, 1, 1, 1];
  function aim(now: number) {
    const angle = yaw + (still ? 0 : Math.sin(now * 0.12) * 0.06);
    const pitch = 0.5;
    const half = Math.tan((camera.fov * Math.PI) / 360);
    const reach = land.radius + 0.6;
    const distance = (Math.max(reach / half / camera.aspect, (reach * Math.sin(pitch) + 4) / half) + 3) * zoom;
    camera.position.set(
      Math.sin(angle) * Math.cos(pitch) * distance,
      Math.sin(pitch) * distance + 1,
      Math.cos(angle) * Math.cos(pitch) * distance,
    );
    camera.lookAt(0, 1, 0);
  }

  const point = new Vector3();
  /** A point `up` above a cat's feet, in the element's pixels. */
  function screen(pet: Pet, up: number): [x: number, y: number] {
    point.set(pet.at.x, pet.at.y + up * SIZE, pet.at.z).project(camera);
    return [((point.x + 1) / 2) * width, ((1 - point.y) / 2) * height];
  }
  function label(name: 'tag' | 'say', cat: Cat | undefined) {
    const pet = cat && pets.get(cat.id);
    if (!pet?.group.parent) return;
    const [x, y] = screen(pet, 2.4);
    element.style.setProperty(`--${name}-x`, `${Math.min(width - 90, Math.max(90, x))}px`);
    element.style.setProperty(`--${name}-y`, `${Math.max(name === 'say' ? 90 : 56, y)}px`);
  }

  function draw(dt: number) {
    const now = clock();
    const start = performance.now();
    // Cats come in one or a few a frame, so the page never stutters.
    for (const pet of queue) {
      queue.delete(pet);
      bake(pet);
      if (performance.now() - start > 6) break;
    }
    if (dt) {
      yaw += spin * dt;
      spin *= Math.exp(-dt * 3);
    }
    aim(now);

    let [shadowed, bets, rain] = [0, 0, 0];
    for (const pet of pets.values()) {
      if (!pet.group.parent) continue;
      if (pet.mood !== moodNow(pet, now)) queue.add(pet);
      const lift = animate(pet, dt, now);
      set(shadows, shadowed++, where.set(pet.at.x, pet.at.y + 0.03, pet.at.z), SIZE * 0.85 * (1 - lift * 0.35));
      const top = pet.at.y + 2.45 * SIZE + lift;
      if (pet.bet)
        set(
          chips,
          bets++,
          where.set(pet.at.x, top + 0.25 + (dt ? Math.sin(now * 3 + pet.phase * 9) * 0.06 : 0), pet.at.z),
          1,
          turn.setFromEuler(euler.set(1.25, now * 2.5, 0, 'YXZ')),
        );
      if (now < pet.sadUntil && rain < clouds.instanceMatrix.count) {
        const fade = Math.min(1, (pet.sadUntil - now) * 3, (now - pet.sadUntil + 3) * 3);
        set(clouds, rain, where.set(pet.at.x, top + 0.55, pet.at.z), fade);
        for (let j = 0; j < 4; j++) {
          const fall = dt ? (now * 1.4 + j / 4 + pet.phase) % 1 : j / 4;
          const x = pet.at.x + (j - 1.5) * 0.14;
          set(drops, rain * 4 + j, where.set(x, top + 0.4 - fall * 0.65, pet.at.z + (j % 2) * 0.1), fade);
        }
        rain++;
      }
    }
    shadows.count = shadowed;
    chips.count = bets;
    clouds.count = rain;
    drops.count = rain * 4;

    for (let i = flying.length - 1; i >= 0; i--) {
      const coin = flying[i]!;
      coin.life -= dt;
      coin.v.y -= 14 * dt;
      coin.at.addScaledVector(coin.v, dt);
      if (coin.at.y < coin.ground && coin.v.y < 0) {
        coin.at.y = coin.ground;
        coin.v.set(coin.v.x * 0.5, -coin.v.y * 0.35, coin.v.z * 0.5);
      }
      if (coin.life <= 0) flying.splice(i, 1);
    }
    for (const [i, coin] of flying.entries())
      set(
        coins,
        i,
        coin.at,
        Math.min(1, coin.life * 3),
        turn.setFromEuler(euler.set(coin.spin.x * coin.life, coin.spin.y * coin.life, 0)),
      );
    coins.count = flying.length;
    for (const mesh of [shadows, chips, clouds, drops, coins]) mesh.instanceMatrix.needsUpdate = true;

    renderer.render(scene, camera);
    label('tag', near.value ?? undefined);
    label('say', said.value?.cat);
    if (queue.size) loop.ask();
  }

  const loop = runScene(element, renderer, {
    still,
    resize(w, h) {
      [width, height] = [w, h];
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
    },
    draw,
  });
  sync();

  /** The cat under a point of the page, the nearest to its middle. */
  function petAt(x: number, y: number): Pet | undefined {
    const box = element.getBoundingClientRect();
    const [px, py] = [x - box.left, y - box.top];
    let [found, best] = [undefined as Pet | undefined, Infinity];
    for (const pet of pets.values()) {
      if (!pet.group.parent) continue;
      const [cx, top] = screen(pet, 2.2);
      const [, bottom] = screen(pet, 0);
      const far = Math.hypot(px - cx, (py - (top + bottom) / 2) * 0.8);
      if (far < Math.max(16, (bottom - top) * 0.55) && far < best) [found, best] = [pet, far];
    }
    return found;
  }

  const touches = new Map<number, number>();
  let drag: { x: number; moved: number; pinch: number } | null = null;
  function down(event: PointerEvent) {
    touches.set(event.pointerId, event.clientX);
    const [a, b] = [...touches.values()];
    drag = { x: event.clientX, moved: drag?.moved ?? 0, pinch: b === undefined ? 0 : Math.abs(a! - b) };
    spin = 0;
  }
  function move(event: PointerEvent) {
    if (!drag || !touches.has(event.pointerId)) {
      if (event.pointerType !== 'mouse') return;
      const pet = petAt(event.clientX, event.clientY);
      if (!focused.value && near.value?.id !== pet?.cat.id) near.value = pet?.cat ?? null;
      element.style.cursor = pet ? 'pointer' : 'grab';
      return;
    }
    touches.set(event.pointerId, event.clientX);
    const [a, b] = [...touches.values()];
    if (b !== undefined) {
      const pinch = Math.abs(a! - b);
      if (drag.pinch) zoom = Math.min(1.12, Math.max(0.72, zoom * (drag.pinch / Math.max(1, pinch))));
      drag.pinch = pinch;
      drag.moved += 10;
    } else {
      const by = event.clientX - drag.x;
      drag.x = event.clientX;
      drag.moved += Math.abs(by);
      yaw -= by * 0.005;
      if (dtOf(event)) spin = (-by * 0.005) / dtOf(event)!;
    }
    loop.ask();
  }
  let lastMove = 0;
  function dtOf(event: PointerEvent) {
    const dt = (event.timeStamp - lastMove) / 1000;
    lastMove = event.timeStamp;
    return dt > 0 && dt < 0.1 ? dt : undefined;
  }
  function up(event: PointerEvent) {
    touches.delete(event.pointerId);
    if (touches.size) return;
    if (drag && drag.moved < 6 && event.type === 'pointerup') {
      const pet = petAt(event.clientX, event.clientY);
      if (pet) poke(pet.cat);
    }
    if (still) spin = 0;
    drag = null;
  }
  function leave(event: PointerEvent) {
    up(event);
    if (!focused.value) near.value = null;
  }
  // Ctrl and the wheel is a trackpad's pinch: the page's own scrolling is left alone.
  function wheel(event: WheelEvent) {
    if (!event.ctrlKey) return;
    event.preventDefault();
    zoom = Math.min(1.12, Math.max(0.72, zoom * Math.exp(event.deltaY * 0.004)));
    loop.ask();
  }
  const listeners = [
    ['pointerdown', down],
    ['pointermove', move],
    ['pointerup', up],
    ['pointercancel', up],
    ['pointerleave', leave],
    ['wheel', wheel],
  ] as const;
  for (const [name, listener] of listeners) element.addEventListener(name, listener as EventListener);

  let later: ReturnType<typeof setTimeout> | undefined;
  farm = {
    poke(id) {
      const pet = pets.get(id);
      if (!pet) return;
      const now = clock();
      // It turns to the visitor and hops, unless it sleeps.
      if (pet.mood !== 'sleep') {
        pet.face = Math.atan2(camera.position.x - pet.at.x, camera.position.z - pet.at.z);
        if (pet.to) [pet.at, pet.to] = [pet.at.clone(), null];
        Object.assign(pet, { doing: 'wave', until: now + 3, jumped: still ? -9 : now });
      }
      loop.ask();
      return pet.mood;
    },
    react(play) {
      const pet = pets.get(play.cat.id);
      if (!pet) return;
      const now = clock();
      pet.bet = play.status === 'open' || play.status === 'sending';
      if (play.status === 'won') {
        Object.assign(pet, { happyUntil: now + 3, sadUntil: 0, jumped: now });
        if (!still && pet.group.parent) {
          burst(pet);
          const [x, y] = screen(pet, 2.2);
          floats.value.push({ id: play.id, x, y, text: signed(play.payout) });
        }
      }
      if (play.status === 'lost') Object.assign(pet, { sadUntil: now + 3, happyUntil: 0 });
      loop.ask();
      // A still farm moves on by itself only when asked.
      if (still) {
        clearTimeout(later);
        later = setTimeout(loop.ask, 3_100);
      }
    },
    sync,
    ask: loop.ask,
    stop() {
      clearTimeout(later);
      for (const [name, listener] of listeners) element.removeEventListener(name, listener as EventListener);
      canvas.removeEventListener('webglcontextrestored', redraw);
      for (const pet of [...pets.values()]) release(pet);
      for (const mesh of [shadows, coins, chips, clouds, drops]) {
        mesh.geometry.dispose();
        (mesh.material as Material).dispose();
      }
      for (const material of [skin, ...Object.values(skins)]) material.dispose();
      land.group.traverse((node) => (node as Mesh).geometry?.dispose());
      for (const material of Object.values(land.materials)) material.dispose();
      loop.stop();
    },
  };
}
onBeforeUnmount(() => {
  clearTimeout(quiet);
  farm?.stop();
  farm = undefined;
});
</script>

<template>
  <div ref="root" class="relative size-full touch-pan-y overflow-hidden select-none">
    <template v-if="webgl">
      <p v-if="near && !focused && near.id !== said?.cat.id" class="tag" aria-hidden="true">
        <span class="font-medium text-highlighted">{{ near.name }}</span>
        <span class="font-mono text-xs text-muted tabular-nums">{{ num(near.chips) }} chips</span>
      </p>
      <span
        v-for="float in floats"
        :key="float.id"
        class="float"
        :style="{ left: `${float.x}px`, top: `${float.y}px` }"
        aria-hidden="true"
        @animationend="floats = floats.filter((other) => other !== float)"
        >{{ float.text }}</span
      >
      <ul class="pointer-events-none absolute inset-0" aria-label="The cats on the farm">
        <li v-for="cat in shown" :key="cat.id">
          <button
            type="button"
            class="pet tag"
            @focus="((near = cat), (focused = true))"
            @blur="((near = null), (focused = false))"
            @click="poke(cat)"
          >
            <span class="font-medium text-highlighted">{{ cat.name }}</span>
            <span class="font-mono text-xs text-muted tabular-nums">{{ num(cat.chips) }} chips</span>
          </button>
        </li>
      </ul>
    </template>

    <!-- Without WebGL, the cats in their flat drawings. On a wide screen the farm reaches under the page's
         title, which the island stays clear of, so the drawings start where the title ends. -->
    <ul
      v-else
      class="absolute inset-0 flex flex-wrap content-center justify-center gap-3 overflow-y-auto p-4 lg:ps-[32%]"
      aria-label="The cats on the farm"
    >
      <li v-for="cat in shown" :key="cat.id">
        <button
          type="button"
          class="flex w-24 flex-col items-center gap-1 rounded-2xl bg-default p-2 shadow-(--neu-sm) outline-primary focus-visible:outline-2"
          @click="poke(cat)"
        >
          <img :src="catSvg(cat.seed, cat.risk)" alt="" class="size-16" />
          <span class="w-full truncate text-xs text-highlighted">{{ cat.name }}</span>
        </button>
      </li>
    </ul>

    <p v-if="said" :key="said.line" class="say" aria-hidden="true">{{ said.line }}</p>
    <p class="sr-only" aria-live="polite">{{ said ? `${said.cat.name}: “${said.line}”` : '' }}</p>
    <p v-if="more" class="kicker pointer-events-none absolute end-4 bottom-3 text-[0.6rem]">
      And {{ num(more) }} more out of sight
    </p>
  </div>
</template>

<style scoped>
/* A cat's name and chips over its head: for the pointer, and for the focus on its button. */
.tag {
  position: absolute;
  left: var(--tag-x, 50%);
  top: var(--tag-y, 50%);
  translate: -50% calc(-100% - 0.25rem);
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 0.35rem 0.75rem;
  border-radius: calc(var(--ui-radius) * 4);
  background: color-mix(in oklab, var(--ui-bg) 88%, transparent);
  box-shadow: var(--neu-sm);
  font-size: 0.875rem;
  line-height: 1.25;
  white-space: nowrap;
  pointer-events: none;
}

.pet:focus-visible {
  outline: 2px solid var(--ui-primary);
  outline-offset: 2px;
}

/* Out of sight until the keyboard gets there. */
.pet:not(:focus) {
  width: 1px;
  height: 1px;
  padding: 0;
  overflow: hidden;
  clip-path: inset(50%);
}

.say {
  position: absolute;
  left: var(--say-x, 50%);
  top: var(--say-y, 4rem);
  translate: -50% calc(-100% - 0.5rem);
  max-width: min(18rem, 80%);
  padding: 0.6rem 1rem;
  border-radius: calc(var(--ui-radius) * 5);
  background: var(--ui-bg-elevated);
  box-shadow: var(--neu-sm);
  color: var(--ui-text-highlighted);
  font-size: 0.875rem;
  text-align: center;
  text-wrap: balance;
  pointer-events: none;
}

.say::after {
  content: '';
  position: absolute;
  top: calc(100% - 1px);
  left: 50%;
  width: 0.9rem;
  height: 0.6rem;
  translate: -50%;
  background: inherit;
  clip-path: polygon(0 0, 100% 0, 50% 100%);
}

/* What a win paid, rising out of the cat. */
.float {
  position: absolute;
  translate: -50% -100%;
  color: var(--ui-secondary);
  font: 600 1.125rem var(--font-mono);
  text-shadow: 0 1px 4px oklch(0% 0 0 / 0.6);
  pointer-events: none;
  animation: float 1.6s var(--ease-out-expo) forwards;
}

@keyframes float {
  60% {
    opacity: 1;
  }
  to {
    opacity: 0;
    transform: translateY(-3rem);
  }
}

@media (prefers-reduced-motion: no-preference) {
  .say {
    animation: pop 0.35s var(--ease-spring);
  }
}

@keyframes pop {
  from {
    opacity: 0;
    scale: 0.6;
  }
}
</style>
