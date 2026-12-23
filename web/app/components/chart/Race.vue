<script setup lang="ts">
import type { Race } from '~/utils/api';

/**
 * The best cats of a range against each other: what each won or lost since it
 * began, a line per cat with its portrait riding at the end. The numbers are
 * the present's, or those under the pointer, a finger or the arrow keys (an
 * invisible range input lies over the plot).
 */
const props = defineProps<{ race: Race }>();

/** The room a label takes, in hundredths of the plot's height: 2.75rem of 18. */
const LABEL = 15.3;

/** A color belongs to a cat, not to a place: a cat still in the race keeps its own when the range changes. */
const lanes = new Map<number, number>();

const chart = computed(() => {
  const cats = props.race.cats.filter(({ points }) => points.length);
  if (!cats.length) return null;

  const ids = cats.map(({ cat }) => cat.id);
  for (const id of lanes.keys()) if (!ids.includes(id)) lanes.delete(id);
  for (const id of ids) {
    if (!lanes.has(id)) lanes.set(id, [1, 2, 3, 4, 5].find((lane) => ![...lanes.values()].includes(lane)) ?? 5);
  }

  const start = Math.min(...cats.map(({ points }) => points[0]!.t));
  const end = Math.max(Date.now() / 1000, ...cats.map(({ points }) => points.at(-1)!.t));
  const profits = cats.flatMap(({ points }) => points.map(({ profit }) => profit));
  const levels = ticks(Math.min(0, ...profits), Math.max(0, ...profits), 5);
  const x = scale(start, end);
  const y = scale(levels[0]!, levels.at(-1)!, 100, 0);

  const racers = cats
    .map(({ cat, points }) => {
      // What it won, it keeps until its next play: every line goes on to the present.
      const all = [...points, { ...points.at(-1)!, t: end }].map(({ t, profit }) => ({ x: x(t), y: y(profit), profit }));
      return { cat, all, path: stepPath(all.map((p): XY => [p.x, p.y])), end: all.at(-1)!, lane: lanes.get(cat.id)! };
    })
    .sort((a, b) => a.end.y - b.end.y);
  const tops = spread(
    racers.map((racer) => racer.end.y),
    LABEL,
  );
  return {
    racers: racers.map((racer, i) => ({ ...racer, top: tops[i]! })),
    timeAt: scale(0, 100, start, end),
    zero: y(0),
    levels: levels.map((profit) => ({ profit, y: y(profit) })),
    times: timeTicks(start, end).map((t) => ({ t, x: x(t) })),
  };
});

/** Where the pointer or the keyboard is, in hundredths of the range. */
const active = ref<number | null>(null);
function follow(event: PointerEvent) {
  const { left, width } = (event.currentTarget as HTMLElement).getBoundingClientRect();
  active.value = Math.min(100, Math.max(0, ((event.clientX - left) / width) * 100));
}

/** The cat picked out: its line stays lit, the others dim. */
const picked = ref<number | null>(null);

const when = computed(() => (active.value === null ? 'now' : timeLabel(chart.value!.timeAt(active.value))));
/** Each cat at that moment; a cat that was not born yet has no point. */
const here = computed(() => chart.value!.racers.map(({ all }) => all.findLast((p) => p.x <= (active.value ?? 100))));
const spoken = computed(() =>
  chart.value!.racers.map(({ cat }, i) => `${cat.name} ${here.value[i] ? signed(here.value[i].profit) : 'not yet'}`),
);
</script>

<template>
  <p v-if="!chart" class="grid h-72 place-content-center gap-3 rounded-2xl px-6 text-center shadow-(--neu-in-sm)">
    <UIcon name="i-lucide-flag" class="mx-auto size-6 text-dimmed" />
    <span class="text-sm text-muted">“A race? Now? We were napping.”</span>
  </p>

  <figure v-else class="@container">
    <figcaption class="sr-only">Chips won or lost since the range began: {{ spoken.join(', ') }}.</figcaption>
    <p class="kicker text-[0.65rem]" aria-hidden="true">Won or lost by {{ when }}</p>

    <div
      class="mt-5 grid grid-cols-[auto_minmax(0,1fr)_0.75rem_6.75rem] gap-y-2 font-mono text-[0.7rem] text-muted @xl:grid-cols-[auto_minmax(0,1fr)_1.5rem_12rem]"
    >
      <ol class="me-2.5 flex flex-col-reverse justify-between text-end" aria-hidden="true">
        <li v-for="level in chart.levels" :key="level.profit" class="flex h-0 items-center justify-end">
          {{ level.profit < 0 ? '−' : '' }}{{ compact(Math.abs(level.profit)) }}
        </li>
      </ol>

      <div
        class="relative h-72 touch-pan-y rounded-lg outline-offset-6 outline-primary has-focus-visible:outline-2"
        @pointerdown="follow"
        @pointermove="follow"
        @pointerleave="active = null"
      >
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          class="absolute inset-0 size-full overflow-visible *:[vector-effect:non-scaling-stroke]"
          fill="none"
          aria-hidden="true"
        >
          <path :d="chart.levels.map((level) => `M0,${level.y}H100`).join('')" stroke="var(--ui-border)" />
          <path :d="`M0,${chart.zero}H100`" stroke="var(--ui-text-muted)" stroke-width="1.5" />
        </svg>
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          class="absolute inset-0 size-full overflow-visible"
          fill="none"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <g
            v-for="racer in chart.racers"
            :key="racer.cat.id"
            class="transition-opacity *:[vector-effect:non-scaling-stroke]"
            :class="{ 'opacity-20': picked !== null && picked !== racer.cat.id }"
            :stroke="`var(--lane-${racer.lane})`"
            @pointerenter="picked = racer.cat.id"
            @pointerleave="picked = null"
          >
            <path :d="racer.path" stroke-width="7" opacity="0.14" />
            <path :d="racer.path" :stroke-width="picked === racer.cat.id ? 3 : 2" />
            <!-- A line is thin: this is what the pointer can hit. -->
            <path :d="racer.path" stroke="transparent" stroke-width="18" pointer-events="stroke" />
          </g>
        </svg>

        <template v-if="active !== null">
          <i class="absolute inset-y-0 w-px -translate-x-1/2 bg-(--ui-text-toned)" :style="{ left: `${active}%` }" />
          <template v-for="(racer, i) in chart.racers" :key="racer.cat.id">
            <i
              v-if="here[i]"
              class="dot"
              :style="{ left: `${active}%`, top: `${here[i].y}%`, background: `var(--lane-${racer.lane})` }"
            />
          </template>
        </template>

        <i class="curtain" />

        <input
          type="range"
          min="0"
          max="100"
          :value="active ?? 100"
          class="pointer-events-none absolute inset-0 size-full opacity-0"
          aria-label="Go through the race"
          :aria-valuetext="`${when}: ${spoken.join(', ')}`"
          @input="active = ($event.target as HTMLInputElement).valueAsNumber"
          @blur="active = null"
        />
      </div>

      <!-- From each line's end to its label, moved apart from the others. -->
      <svg
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        class="size-full overflow-visible *:[vector-effect:non-scaling-stroke]"
        fill="none"
        aria-hidden="true"
      >
        <path
          v-for="racer in chart.racers"
          :key="racer.cat.id"
          :d="`M0,${racer.end.y}C60,${racer.end.y} 40,${racer.top} 100,${racer.top}`"
          :stroke="`var(--lane-${racer.lane})`"
          class="transition-opacity"
          :class="{ 'opacity-20': picked !== null && picked !== racer.cat.id }"
        />
      </svg>

      <ol class="relative font-sans">
        <li
          v-for="(racer, i) in chart.racers"
          :key="racer.cat.id"
          class="absolute inset-x-0 -translate-y-1/2 transition-[top,opacity] duration-700 ease-out-expo"
          :class="{ 'opacity-50': picked !== null && picked !== racer.cat.id }"
          :style="{ top: `${racer.top}%` }"
        >
          <NuxtLink
            :to="`/cats/${racer.cat.id}`"
            class="flex items-center gap-2 rounded-xl outline-offset-2 outline-primary focus-visible:outline-2"
            @pointerenter="picked = racer.cat.id"
            @pointerleave="picked = null"
            @focus="picked = racer.cat.id"
            @blur="picked = null"
          >
            <span
              class="shrink-0 overflow-hidden rounded-full outline-2"
              :style="{ outlineColor: `var(--lane-${racer.lane})` }"
            >
              <CatPortrait :cat="racer.cat" :size="32" />
            </span>
            <span class="min-w-0">
              <span class="line-clamp-2 leading-tight text-toned @xl:truncate @xl:text-sm">{{ racer.cat.name }}</span>
              <span class="block font-mono leading-tight text-highlighted tabular-nums @xl:text-xs">
                {{ here[i] ? signed(here[i].profit) : '—' }}
              </span>
            </span>
          </NuxtLink>
        </li>
      </ol>

      <div class="relative col-start-2 h-4" aria-hidden="true">
        <span
          v-for="(time, i) in chart.times"
          :key="time.t"
          class="absolute -translate-x-1/2 whitespace-nowrap"
          :class="{ '@max-xl:hidden': i % 3 }"
          :style="{ left: `clamp(1.25rem, ${time.x}%, 100% - 1.25rem)` }"
        >
          {{ tickLabel(time.t) }}
        </span>
      </div>
    </div>
  </figure>
</template>

<style scoped>
/*
 * Five lines that cross anywhere, so any two must stay apart for every eye:
 * the site's pink, gold and cyan, a violet and an orange, each stepped until
 * all pairs passed the color-blindness, contrast and lightness checks on the
 * page's own background, by day and by night.
 */
figure {
  --lane-1: oklch(65% 0.26 355);
  --lane-2: oklch(59% 0.105 215);
  --lane-3: oklch(63% 0.13 90);
  --lane-4: oklch(52% 0.28 295);
  --lane-5: oklch(51% 0.16 40);
}

.dark figure {
  --lane-1: oklch(61% 0.25 355);
  --lane-2: oklch(70% 0.12 215);
  --lane-3: oklch(70% 0.14 80);
  --lane-4: oklch(55% 0.28 295);
  --lane-5: oklch(59% 0.18 40);
}

.dot {
  position: absolute;
  width: 0.5rem;
  height: 0.5rem;
  translate: -50% -50%;
  border-radius: 9999px;
  outline: 2px solid var(--ui-bg);
}

/* The race draws itself in, once: what covers it withdraws to the right. */
.curtain {
  position: absolute;
  inset: -1rem 0 -0.5rem;
  background: var(--ui-bg);
  transform-origin: right;
  animation: draw 1.4s var(--ease-out-expo) both;
  pointer-events: none;
}

@keyframes draw {
  to {
    transform: scaleX(0);
  }
}
</style>
