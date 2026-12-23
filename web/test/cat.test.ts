import { PerspectiveCamera, Vector3 } from 'three';
import { describe, expect, it } from 'vitest';

import { RISKS } from '../app/utils/api';
import { catSvg, EXTRAS, mulberry32, rarity, traits } from '../app/utils/cat';
import { buildCat, catSkins, disposeCat, frameCat, pose } from '../app/utils/cat3d';

/** Seeds as the site makes them: any uint32. */
const seeds = (count: number, from = 1) => {
  const next = mulberry32(from);
  return Array.from({ length: count }, () => Math.floor(next() * 2 ** 32));
};

describe('traits', () => {
  it('gives a seed the same cat every time, and other seeds other cats', () => {
    for (const seed of seeds(50)) expect(traits(seed)).toEqual(traits(seed));
    const looks = new Set(seeds(500).map((seed) => JSON.stringify(traits(seed))));
    expect(looks.size).toBe(500);
    expect(catSvg(7, 'moon')).toBe(catSvg(7, 'moon'));
    expect(catSvg(7, 'moon')).not.toBe(catSvg(8, 'moon'));
  });

  it('makes the rare looks as rare as it says', () => {
    const count = 20_000;
    const found = new Map<string, number>();
    for (const seed of seeds(count, 99)) {
      const label = rarity(seed);
      found.set(label, (found.get(label) ?? 0) + 1);
    }
    for (const { label, odds } of EXTRAS) {
      const expected = count / odds;
      // Within four standard deviations of a binomial count.
      expect(Math.abs((found.get(label) ?? 0) - expected)).toBeLessThan(4 * Math.sqrt(expected));
    }
  });
});

describe('buildCat', () => {
  it('stays inside the picture its portrait takes, for every risk, awake or asleep', () => {
    const skins = catSkins();
    const camera = new PerspectiveCamera(22, 1, 1, 30);
    const p = new Vector3();
    for (const risk of RISKS)
      for (const seed of seeds(200, RISKS.indexOf(risk) + 7)) {
        const rig = buildCat(seed, risk, skins);
        frameCat(camera, { seed, risk });
        // As CatPortrait turns it.
        rig.group.rotation.y = -rig.side * 0.16;
        for (const mood of ['idle', 'sleep'] as const) {
          pose(rig, 0, mood);
          rig.group.updateMatrixWorld(true);
          let far = 0;
          rig.group.traverseVisible((node) => {
            const geometry = (node as { geometry?: { getAttribute(name: string): { count: number } } }).geometry;
            if (!geometry) return;
            const position = geometry.getAttribute('position') as never as Parameters<
              Vector3['fromBufferAttribute']
            >[0];
            for (let i = 0; i < position.count; i++) {
              p.fromBufferAttribute(position, i).applyMatrix4(node.matrixWorld).project(camera);
              far = Math.max(far, Math.abs(p.x), Math.abs(p.y));
            }
          });
          expect(far, `${risk} cat ${seed}, ${mood}`).toBeLessThanOrEqual(1);
        }
        disposeCat(rig);
      }
  }, 30_000);
});
