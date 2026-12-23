<script lang="ts">
import type { CatStudio } from '~/utils/cat3d';

/**
 * One renderer takes the picture of every cat of the visit, since a browser
 * keeps 8 to 16 of them at most. It opens (and three.js loads) when the first
 * cat shows, and `null` says there is no WebGL.
 */
let studio: Promise<(CatStudio & typeof import('~/utils/cat3d')) | null> | undefined;
const openStudio = () =>
  (studio ??= import('~/utils/cat3d').then((cats) => {
    try {
      return { ...cats, ...cats.catStudio() };
    } catch {
      return null;
    }
  }));

/** Cats waiting for their picture: one a frame, so that a page full of them never stutters. */
const waiting = new Set<() => void>();
let turn = 0;
function takeTurns() {
  turn = 0;
  const [next] = waiting;
  if (!next) return;
  waiting.delete(next);
  next();
  turn = requestAnimationFrame(takeTurns);
}
</script>

<script setup lang="ts">
import type { CatTag } from '~/utils/api';
import type { Rig } from '~/utils/cat3d';

/**
 * A cat's picture in 3D, on a canvas of its own: its flat drawing until then,
 * and for good without WebGL. It comes alive while the link, the button or the
 * [data-cat] around it is hovered or focused. Decorative: what is around it
 * names the cat.
 */
const props = withDefaults(defineProps<{ cat: CatTag; size: number; mood?: Mood }>(), { mood: 'idle' });

const root = useTemplateRef<HTMLElement>('root');
const canvas = useTemplateRef<HTMLCanvasElement>('canvas');
const drawn = ref(false);

let open: Awaited<ReturnType<typeof openStudio>> = null;
let rig: Rig | undefined;
let frame = 0;

/** Takes the cat's picture as it is posed now. */
function shoot() {
  const target = canvas.value;
  if (!open || !rig || !target) return;
  const { renderer, scene, camera } = open;
  const px = Math.round(props.size * Math.min(devicePixelRatio, 2));
  // Taken twice as large and scaled down: small pictures stay crisp.
  const taken = px * (px < 400 ? 2 : 1);
  if (renderer.domElement.width !== taken) renderer.setSize(taken, taken, false);
  if (target.width !== px) target.width = target.height = px;
  open.frameCat(camera, props.cat);
  scene.add(rig.group);
  renderer.render(scene, camera);
  scene.remove(rig.group);
  const g = target.getContext('2d')!;
  g.imageSmoothingQuality = 'high';
  g.clearRect(0, 0, px, px);
  g.drawImage(renderer.domElement, 0, 0, px, px);
  drawn.value = true;
}

function pack() {
  cancelAnimationFrame(frame);
  if (rig) open?.disposeCat(rig);
  rig = undefined;
}

function build() {
  if (!open) return;
  pack();
  rig = open.buildCat(props.cat.seed, props.cat.risk, open.skins);
  rig.group.rotation.y = -rig.side * 0.16;
  open.pose(rig, 0, props.mood);
}

/** The still picture. */
function still() {
  build();
  shoot();
  pack();
}

let seen = false;
async function queue() {
  open = await openStudio();
  if (!open || !canvas.value) return;
  waiting.add(still);
  turn ||= requestAnimationFrame(takeTurns);
}
watch(
  () => [props.cat.seed, props.cat.risk, props.mood, props.size],
  () => seen && queue(),
);

let live = false;
function wake() {
  if (live || !open || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  live = true;
  waiting.delete(still);
  build();
  const start = performance.now();
  let last = start;
  let interest = 0;
  const step = (now: number) => {
    const dt = Math.min(0.05, (now - last) / 1000);
    last = now;
    interest = Math.max(0, Math.min(1, interest + (live ? dt : -dt) * 4));
    if (!rig) return;
    const t = (now - start) / 1000;
    const awake = props.mood !== 'sleep';
    open!.pose(rig, t, props.mood, {
      dt,
      wave: awake ? interest : 0,
      turn: Math.sin(t * 1.6) * 0.28 * interest,
    });
    shoot();
    if (live || interest) frame = requestAnimationFrame(step);
    else still();
  };
  frame = requestAnimationFrame(step);
}
const rest = () => (live = false);

let host: Element | null = null;
let sight: IntersectionObserver | undefined;
onMounted(() => {
  sight = new IntersectionObserver(
    ([entry]) => {
      if (!entry?.isIntersecting) return;
      sight?.disconnect();
      seen = true;
      queue();
    },
    { rootMargin: '200px' },
  );
  sight.observe(root.value!);
  host = root.value!.closest('a, button, [data-cat]');
  for (const name of ['pointerenter', 'focusin']) host?.addEventListener(name, wake);
  for (const name of ['pointerleave', 'focusout']) host?.addEventListener(name, rest);
});
onBeforeUnmount(() => {
  sight?.disconnect();
  waiting.delete(still);
  for (const name of ['pointerenter', 'focusin']) host?.removeEventListener(name, wake);
  for (const name of ['pointerleave', 'focusout']) host?.removeEventListener(name, rest);
  pack();
});
</script>

<template>
  <span
    ref="root"
    class="relative block shrink-0"
    :style="{ width: `${size}px`, height: `${size}px` }"
    aria-hidden="true"
  >
    <img v-if="!drawn" :src="catSvg(cat.seed, cat.risk)" alt="" class="absolute inset-0 size-full" />
    <canvas ref="canvas" class="absolute inset-0 size-full" />
  </span>
</template>
