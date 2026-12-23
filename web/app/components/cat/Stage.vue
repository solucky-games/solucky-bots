<script setup lang="ts">
import type { Material } from 'three';

import type { CatTag } from '~/utils/api';
import type { Rig } from '~/utils/cat3d';

/**
 * One big cat, alive on a casino chip: it breathes, blinks, and its head
 * follows the pointer. Dragging it or the arrow keys turn it; a click or
 * Enter makes it hop, wave and say something. It fills its parent's box.
 * Reduced motion gets a still that turns and talks; without WebGL, its flat
 * drawing does the talking.
 */
const props = withDefaults(defineProps<{ cat: CatTag; mood?: Mood }>(), { mood: 'idle' });

const root = useTemplateRef<HTMLButtonElement>('root');
const live = ref(false);
const line = ref('');
let quiet: ReturnType<typeof setTimeout> | undefined;

function speak() {
  line.value = catLine(props.cat, props.mood === 'sleep' ? 'sleep' : 'click');
  clearTimeout(quiet);
  quiet = setTimeout(() => (line.value = ''), 4_500);
}

/** Set once the scene runs: what a click, a key or a new cat asks of it. */
let scene: { hop(): void; turn(by: number): void; change(): void; stop(): void } | undefined;
let gone = false;

onMounted(async () => {
  const { buildCat, catStudio, chipPieces, disposeCat, meshOf, pose, runScene, shapes, softShadows } =
    await import('~/utils/cat3d');
  const element = root.value;
  if (gone || !element) return;
  let studio;
  try {
    studio = catStudio();
  } catch {
    return;
  }
  const { renderer, scene: stage, camera, skins } = studio;
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const chip = meshOf(chipPieces(shapes(1.6), 1.36, 0.22, '#d61f69'), skins);
  const shadow = softShadows(1);
  shadow.position.y = 0.03;
  renderer.shadowMap.enabled = true;
  stage.add(...chip, shadow);

  let rig: Rig | undefined;
  function change() {
    if (rig) {
      stage.remove(rig.group);
      disposeCat(rig);
    }
    rig = buildCat(props.cat.seed, props.cat.risk, skins, 1.5);
    stage.add(rig.group);
    pose(rig, 0, props.mood);
    loop?.ask();
  }

  let [t, yaw, speed, hopAt, waveUntil] = [0, 0, 0, -9, 0];
  /** Where the pointer is from the cat's head, from -1 to 1. */
  const look = { x: 0, y: 0, toX: 0, toY: 0 };

  function draw(dt: number) {
    if (!rig) return;
    t += dt;
    yaw += speed * dt;
    speed *= Math.exp(-dt * 3);
    const ease = 1 - Math.exp(-dt * 6);
    look.x += (look.toX - look.x) * ease;
    look.y += (look.toY - look.y) * ease;
    const { group } = rig;
    group.rotation.y = yaw - rig.side * 0.16;
    for (const part of chip) part.rotation.y = yaw;
    if (still) pose(rig, 0, props.mood);
    else {
      const awake = props.mood !== 'sleep';
      // Its head turns as far as a neck allows, whichever way the cat faces.
      const away = Math.cos(yaw);
      pose(rig, t, t - hopAt < 1.6 && awake ? 'happy' : props.mood, {
        dt,
        turn: awake ? Math.max(-0.75, Math.min(0.75, look.x * 0.7 * away - Math.sin(yaw) * 0.5)) : 0,
        nod: awake ? look.y * 0.3 : 0,
        wave: Math.max(0, Math.min(1, (waveUntil - t) * 3)),
      });
      // Crouch, leap, land.
      const h = (t - hopAt) / 0.62;
      const up = h > 0.18 && h < 1 ? Math.sin(((h - 0.18) / 0.82) * Math.PI) : 0;
      const squash =
        h > 0 && h < 1.35
          ? Math.sin(Math.min(1, h / 0.18) * Math.PI) * 0.12 * (h < 0.18 ? 1 : 0) +
            (h > 1 ? Math.sin(((h - 1) / 0.35) * Math.PI) * 0.1 : 0)
          : 0;
      group.position.y = up * 0.55;
      shadow.scale.setScalar(1.15 - up * 0.35);
      group.scale.set(1 + squash * 0.6 - up * 0.03, 1 - squash + up * 0.05, 1 + squash * 0.6 - up * 0.03);
    }
    renderer.render(stage, camera);
  }

  const loop = runScene(element, renderer, {
    still,
    resize(w, h) {
      camera.fov = 26;
      camera.aspect = w / h;
      // The cat, its chip, and room over it for a hop and for what it says.
      const [tall, wide] = [3.8, 3.1];
      const half = Math.tan((camera.fov * Math.PI) / 360);
      const distance = Math.max(tall / 2 / half, wide / 2 / half / camera.aspect);
      camera.position.set(0, 2.1, distance);
      camera.lookAt(0, 1.28, 0);
      camera.updateProjectionMatrix();
    },
    draw,
  });
  change();

  function follow(event: PointerEvent) {
    if (event.pointerType !== 'mouse') return;
    const box = element!.getBoundingClientRect();
    look.toX = Math.max(-1, Math.min(1, (event.clientX - box.left - box.width / 2) / Math.max(200, box.width / 2)));
    look.toY = Math.max(-1, Math.min(1, (event.clientY - box.top - box.height * 0.4) / Math.max(200, box.height / 2)));
  }
  if (!still) window.addEventListener('pointermove', follow, { passive: true });

  live.value = true;
  scene = {
    hop() {
      hopAt = t;
      waveUntil = t + 1.6;
    },
    turn(by) {
      if (still) yaw += by;
      else speed = by * 3;
      loop.ask();
    },
    change,
    stop() {
      window.removeEventListener('pointermove', follow);
      if (rig) disposeCat(rig);
      for (const { geometry } of [...chip, shadow]) geometry.dispose();
      for (const skin of [...Object.values(skins), shadow.material as Material]) skin.dispose();
      loop.stop();
    },
  };
});
onBeforeUnmount(() => {
  gone = true;
  clearTimeout(quiet);
  scene?.stop();
});
watch(
  () => [props.cat.seed, props.cat.risk],
  () => scene?.change(),
);
watch(
  () => props.mood,
  () => scene?.turn(0),
);

// A drag turns the cat, a click pets it.
let drag: { x: number; moved: number } | null = null;
function onDown(event: PointerEvent) {
  if (event.button) return;
  drag = { x: event.clientX, moved: 0 };
  root.value?.setPointerCapture(event.pointerId);
}
function onMove(event: PointerEvent) {
  if (!drag) return;
  const by = event.clientX - drag.x;
  drag = { x: event.clientX, moved: drag.moved + Math.abs(by) };
  scene?.turn(by * 0.012);
}
let dragged = false;
function onUp() {
  dragged = !!drag && drag.moved > 6;
  drag = null;
}
function onClick(event: MouseEvent) {
  if (dragged && event.detail) return;
  speak();
  scene?.hop();
}
function onKey(event: KeyboardEvent) {
  const way = { ArrowLeft: -1, ArrowRight: 1 }[event.key];
  if (!way) return;
  event.preventDefault();
  scene?.turn(way * 0.5);
}
</script>

<template>
  <div class="relative size-full select-none">
    <button
      ref="root"
      type="button"
      class="absolute inset-0 size-full cursor-grab touch-pan-y rounded-2xl outline-primary focus-visible:outline-2 active:cursor-grabbing"
      :aria-label="`Pet ${cat.name}`"
      title="Drag to turn, click to pet"
      @pointerdown="onDown"
      @pointermove="onMove"
      @pointerup="onUp"
      @pointercancel="onUp"
      @click="onClick"
      @keydown="onKey"
    >
      <img
        v-if="!live"
        :src="catSvg(cat.seed, cat.risk)"
        alt=""
        class="absolute inset-0 m-auto size-3/4 object-contain"
        draggable="false"
      />
    </button>
    <p aria-live="polite" class="pointer-events-none absolute inset-x-4 top-3 flex justify-center">
      <span
        v-if="line"
        :key="line"
        class="bubble max-w-72 rounded-2xl bg-elevated px-4 py-2.5 text-center text-sm text-balance text-highlighted shadow-(--neu-sm)"
        >{{ line }}</span
      >
    </p>
  </div>
</template>

<style scoped>
.bubble {
  position: relative;
}
.bubble::after {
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
@media (prefers-reduced-motion: no-preference) {
  .bubble {
    animation: pop 0.35s var(--ease-spring);
  }
}
@keyframes pop {
  from {
    opacity: 0;
    scale: 0.6;
    translate: 0 1rem;
  }
}
</style>
