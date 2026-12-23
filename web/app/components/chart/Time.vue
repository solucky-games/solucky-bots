<script setup lang="ts">
import type { History } from '~/utils/api';

/**
 * A cat's chips over time, as a line of light: it holds until a play settles,
 * then steps. The dashed line is where the house's edge alone would have taken
 * them. The readout over the chart follows the pointer, a finger or the arrow
 * keys (an invisible range input lies over the plot), and shows the present
 * the rest of the time. `put` is all the chips the cat was given, for the line
 * that says so.
 */
const props = defineProps<{ history: History; put?: number }>();

const EVENTS = {
  starter: { label: 'Starter', icon: 'i-lucide-gift' },
  'top-up': { label: 'Top-up', icon: 'i-lucide-plus' },
  sold: { label: 'Chips sold', icon: 'i-lucide-banknote' },
} as const;

const wash = useId();

const chart = computed(() => {
  const { points, events } = props.history;
  const [first, last] = [points[0], points.at(-1)];
  if (!first || !last) return null;

  // What a cat has, it keeps until its next play: the line goes on to the present.
  const all = [...points, { ...last, t: Math.max(last.t, Date.now() / 1000) }];
  const end = all.at(-1)!.t;
  const x = scale(first.t, end);
  // The server may date the starter a moment before the first point: it belongs at the edge.
  const marks = events.map((event) => ({ ...event, x: x(event.t) })).filter((event) => event.x > -1 && event.x <= 100);

  // The chips put in by then: all of them, less what came later.
  const putAt = (t: number) =>
    events.reduce((sum, event) => (event.kind !== 'sold' && event.t > t ? sum - event.chips : sum), props.put ?? 0);
  const put = props.put ? [first.t, ...marks.map((event) => event.t), end].map((t) => ({ t, chips: putAt(t) })) : [];

  const values = [...all.flatMap(({ chips, expected }) => [chips, expected]), ...put.map(({ chips }) => chips)];
  const [low, high] = [Math.min(...values), Math.max(10, ...values)];
  // From zero, broke, unless the cat stayed so far above it that its line would look flat.
  const levels = ticks(low < high / 2 || low === high ? 0 : low, high);
  const y = scale(levels[0]!, levels.at(-1)!, 100, 0);

  const xs = all.map(({ t }) => x(t));
  const line = all.map(({ chips }, i): XY => [xs[i]!, y(chips)]);
  // The odds' line has its name at its end, on the side the cat's own line leaves free.
  const tail = all.filter((_, i) => xs[i]! > 78).map(({ expected }) => y(expected));
  const above = Math.max(...tail) > 92 || (last.expected > last.chips && Math.min(...tail) > 8);
  return {
    all,
    xs,
    y,
    putAt,
    line: stepPath(line),
    area: areaPath(line),
    expected: stepPath(all.map(({ expected }, i): XY => [xs[i]!, y(expected)])),
    put: stepPath(put.map(({ t, chips }): XY => [Math.max(0, x(t)), y(chips)])),
    name: { above, y: above ? Math.min(...tail) : Math.max(...tail) },
    levels: levels.map((chips) => ({ chips, y: y(chips) })),
    times: timeTicks(first.t, end).map((t) => ({ t, x: x(t) })),
    marks: marks.map((event) => {
      const i = nearest(xs, event.x);
      return { ...event, ...EVENTS[event.kind], i, x: Math.max(0, event.x), y: y(all[i]!.chips) };
    }),
  };
});

/** The point under the pointer, the finger or the keyboard. */
const active = ref<number | null>(null);
function follow(event: PointerEvent) {
  const { left, width } = (event.currentTarget as HTMLElement).getBoundingClientRect();
  active.value = nearest(chart.value!.xs, ((event.clientX - left) / width) * 100);
}

const here = computed(() => {
  const { all, xs, y, putAt, marks } = chart.value!;
  const i = all[active.value ?? -1] ? active.value! : all.length - 1;
  const { t, chips, expected } = all[i]!;
  const ahead = Math.round(chips - expected);
  const events = marks.filter((event) => event.i === i).map(({ label, chips }) => `${label}, ${num(chips)} chips`);
  return {
    i,
    x: xs[i]!,
    y: y(chips),
    expectedY: y(expected),
    when: [i === all.length - 1 ? 'Now' : timeLabel(t), ...events].join(' · '),
    chips: num(chips),
    expected: num(expected),
    put: num(putAt(t)),
    ahead,
    against: ahead
      ? `${num(Math.abs(ahead))} ${ahead > 0 ? 'more' : 'fewer'} than the odds expect`
      : 'Right where the odds expect it',
  };
});

const summary = computed(() => {
  const { all } = chart.value!;
  const chips = all.map((point) => point.chips);
  return (
    `The cat's chips since ${timeLabel(all[0]!.t)}: from ${num(chips[0]!)} to ${num(chips.at(-1)!)}, ` +
    `never more than ${num(Math.max(...chips))} nor fewer than ${num(Math.min(...chips))}. ` +
    `The odds expect ${num(all.at(-1)!.expected)}.`
  );
});
</script>

<template>
  <p v-if="!chart" class="grid h-72 place-content-center gap-3 rounded-2xl px-6 text-center shadow-(--neu-in-sm)">
    <UIcon name="i-lucide-paw-print" class="mx-auto size-6 text-dimmed" />
    <span class="text-sm text-muted">“No chips yet, no chart yet. I am still stretching.”</span>
  </p>

  <figure v-else class="@container">
    <figcaption class="sr-only">{{ summary }}</figcaption>

    <div class="flex flex-wrap items-end justify-between gap-x-8 gap-y-3">
      <div>
        <p class="kicker text-[0.65rem]">{{ here.when }}</p>
        <p class="mt-1.5 flex flex-wrap items-baseline gap-x-2">
          <span class="readout text-4xl leading-none">{{ here.chips }}</span>
          <span class="text-sm text-muted">chips</span>
        </p>
      </div>
      <dl class="flex flex-wrap gap-x-5 gap-y-1.5 text-xs text-muted tabular-nums">
        <div class="flex w-full items-center gap-1.5 text-toned">
          <dt class="sr-only">Against the odds</dt>
          <UIcon
            :name="here.ahead < 0 ? 'i-lucide-arrow-down' : here.ahead ? 'i-lucide-arrow-up' : 'i-lucide-equal'"
            class="size-3.5"
            :class="here.ahead < 0 ? 'text-primary' : 'text-tertiary'"
          />
          <dd>{{ here.against }}</dd>
        </div>
        <div class="flex items-center gap-1.5">
          <i class="w-4 border-t-2 border-dashed border-(--ui-text-muted)" aria-hidden="true" />
          <dt>What the odds expect</dt>
          <dd class="font-mono text-highlighted">{{ here.expected }}</dd>
        </div>
        <div v-if="props.put" class="flex items-center gap-1.5">
          <i class="w-4 border-t border-(--ui-text-dimmed)" aria-hidden="true" />
          <dt>Put in</dt>
          <dd class="font-mono text-highlighted">{{ here.put }}</dd>
        </div>
      </dl>
    </div>

    <div class="mt-5 grid grid-cols-[auto_minmax(0,1fr)] gap-x-2.5 gap-y-2 font-mono text-[0.7rem] text-muted">
      <ol class="flex flex-col-reverse justify-between text-end" aria-hidden="true">
        <li v-for="level in chart.levels" :key="level.chips" class="flex h-0 items-center justify-end">
          {{ compact(level.chips) }}
        </li>
      </ol>

      <div
        class="relative h-60 touch-pan-y rounded-lg outline-offset-6 outline-primary has-focus-visible:outline-2 sm:h-72"
        @pointerdown="follow"
        @pointermove="follow"
        @pointerleave="active = null"
      >
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          class="absolute inset-0 size-full overflow-visible *:[vector-effect:non-scaling-stroke]"
          fill="none"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <defs>
            <linearGradient :id="wash" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stop-color="var(--ui-tertiary)" stop-opacity="0.24" />
              <stop offset="1" stop-color="var(--ui-tertiary)" stop-opacity="0.02" />
            </linearGradient>
          </defs>
          <path :d="chart.levels.map((level) => `M0,${level.y}H100`).join('')" stroke="var(--ui-border)" />
          <path :d="chart.put" stroke="var(--ui-text-dimmed)" />
          <path :d="chart.area" :fill="`url(#${wash})`" />
          <path :d="chart.expected" stroke="var(--ui-text-muted)" stroke-width="1.5" stroke-dasharray="6 4" />
          <g stroke="var(--ui-tertiary)" class="*:[vector-effect:non-scaling-stroke]">
            <!-- The glow: wide, faint strokes cost a phone far less than a blur. -->
            <path v-for="width in [14, 9, 5]" :key="width" :d="chart.line" :stroke-width="width" opacity="0.1" />
            <path :d="chart.line" stroke-width="2" />
          </g>
        </svg>

        <span
          v-for="(mark, i) in chart.marks"
          :key="i"
          class="absolute grid size-5 -translate-1/2 place-items-center rounded-full bg-default text-secondary shadow-(--neu-xs)"
          :style="{ left: `${mark.x}%`, top: `${mark.y}%` }"
          aria-hidden="true"
        >
          <UIcon :name="mark.icon" class="size-3" />
        </span>

        <span
          class="absolute end-3 rounded bg-default/75 px-1 font-sans leading-none @max-2xl:hidden"
          :class="chart.name.above ? '-translate-y-[calc(100%+0.35rem)]' : 'translate-y-[0.35rem]'"
          :style="{ top: `${chart.name.y}%` }"
          aria-hidden="true"
        >
          what the odds expect
        </span>

        <template v-if="active !== null">
          <i class="absolute inset-y-0 w-px -translate-x-1/2 bg-(--ui-text-toned)" :style="{ left: `${here.x}%` }" />
          <i class="dot bg-(--ui-text-muted)" :style="{ left: `${here.x}%`, top: `${here.expectedY}%` }" />
        </template>
        <i class="dot bg-tertiary" :style="{ left: `${here.x}%`, top: `${here.y}%` }" />
        <i class="curtain" />

        <input
          type="range"
          min="0"
          :max="chart.all.length - 1"
          :value="here.i"
          class="pointer-events-none absolute inset-0 size-full opacity-0"
          aria-label="Go through the chart"
          :aria-valuetext="`${here.when}: ${here.chips} chips. ${here.against}.`"
          @input="active = ($event.target as HTMLInputElement).valueAsNumber"
          @blur="active = null"
        />
      </div>

      <div class="relative col-start-2 h-4" aria-hidden="true">
        <span
          v-for="(time, i) in chart.times"
          :key="time.t"
          class="absolute -translate-x-1/2 whitespace-nowrap"
          :class="{ '@max-md:hidden': i % 2 }"
          :style="{ left: `clamp(1.25rem, ${time.x}%, 100% - 1.25rem)` }"
        >
          {{ tickLabel(time.t) }}
        </span>
      </div>
    </div>
  </figure>
</template>

<style scoped>
.dot {
  position: absolute;
  width: 0.625rem;
  height: 0.625rem;
  translate: -50% -50%;
  border-radius: 9999px;
  outline: 2px solid var(--ui-bg);
}

/* The chart draws itself in, once: what covers it withdraws to the right. */
.curtain {
  position: absolute;
  inset: -1rem -1rem -0.5rem 0;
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
