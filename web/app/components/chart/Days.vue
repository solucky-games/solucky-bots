<script setup lang="ts">
import type { GameStats } from '~/utils/api';

/**
 * What the cats staked each day (UTC) and what they won back, the second in
 * front of the first: a bright bar shorter than the pale one behind it is a
 * day for the house. Boxes rather than SVG, so their corners stay round at
 * any width.
 */
const props = defineProps<{ days: GameStats['days'] }>();

const chart = computed(() => {
  const top = Math.max(...props.days.flatMap(({ staked, won }) => [staked, won]));
  if (!(top > 0)) return null;
  const levels = ticks(0, top, 3);
  const height = scale(0, levels.at(-1)!);
  return {
    levels: levels.map((chips) => ({ chips, y: height(chips) })),
    days: props.days.map((day) => ({
      ...day,
      name: dayLabel(day.t),
      stakedHeight: height(day.staked),
      wonHeight: height(day.won),
      result:
        day.won > day.staked
          ? `The cats took ${num(day.won - day.staked)} home`
          : `The house kept ${num(day.staked - day.won)}`,
    })),
  };
});

const active = ref<number | null>(null);
function follow(event: PointerEvent) {
  const { left, width } = (event.currentTarget as HTMLElement).getBoundingClientRect();
  const { length } = props.days;
  active.value = Math.min(length - 1, Math.max(0, Math.floor(((event.clientX - left) / width) * length)));
}
const here = computed(() => chart.value!.days[active.value ?? props.days.length - 1]!);

const summary = computed(() => {
  const [staked, won] = props.days.reduce(([s, w], day) => [s + day.staked, w + day.won], [0, 0]);
  return `Over ${props.days.length} days, the cats staked ${num(staked)} chips and won ${num(won)} back.`;
});
</script>

<template>
  <p v-if="!chart" class="grid h-52 place-content-center gap-3 rounded-2xl px-6 text-center shadow-(--neu-in-sm)">
    <UIcon name="i-lucide-paw-print" class="mx-auto size-6 text-dimmed" />
    <span class="text-sm text-muted">“Nobody plays this one yet. After you.”</span>
  </p>

  <figure v-else>
    <figcaption class="flex flex-wrap gap-x-5 gap-y-1 text-xs text-muted">
      <span class="sr-only">{{ summary }}</span>
      <span class="flex items-center gap-1.5" aria-hidden="true"><i class="staked size-2.5 rounded-xs" />Staked</span>
      <span class="flex items-center gap-1.5" aria-hidden="true"><i class="won size-2.5 rounded-xs" />Won back</span>
    </figcaption>

    <div class="mt-4 grid grid-cols-[auto_minmax(0,1fr)] gap-x-2.5 gap-y-2 font-mono text-[0.7rem] text-muted">
      <ol class="flex flex-col-reverse justify-between text-end" aria-hidden="true">
        <li v-for="level in chart.levels" :key="level.chips" class="flex h-0 items-center justify-end">
          {{ compact(level.chips) }}
        </li>
      </ol>

      <div
        class="relative flex h-44 touch-pan-y rounded-lg outline-offset-6 outline-primary has-focus-visible:outline-2"
        @pointerdown="follow"
        @pointermove="follow"
        @pointerleave="active = null"
      >
        <i
          v-for="level in chart.levels"
          :key="level.chips"
          class="absolute inset-x-0 h-px bg-(--ui-border)"
          :style="{ bottom: `${level.y}%` }"
        />
        <span
          v-for="(day, i) in chart.days"
          :key="day.t"
          class="relative flex-1 transition-opacity"
          :class="{ 'opacity-45': active !== null && active !== i }"
          aria-hidden="true"
        >
          <i class="bar staked w-3/5 max-w-5" :style="{ height: `${day.stakedHeight}%` }" />
          <i class="bar won w-1/4 max-w-2" :style="{ height: `${day.wonHeight}%` }" />
        </span>

        <div
          v-if="active !== null"
          class="pointer-events-none absolute bottom-full z-10 mb-2 w-44 -translate-x-1/2 rounded-xl bg-default px-3 py-2 font-sans text-xs shadow-(--neu-sm)"
          :style="{ left: `clamp(4rem, ${((active + 0.5) / chart.days.length) * 100}%, 100% - 5.5rem)` }"
          aria-hidden="true"
        >
          <p class="text-muted">{{ here.name }}</p>
          <p class="mt-1 flex justify-between gap-3">
            <span class="flex items-center gap-1.5"><i class="staked h-0.5 w-3 rounded-full" />Staked</span>
            <span class="font-mono text-highlighted tabular-nums">{{ num(here.staked) }}</span>
          </p>
          <p class="flex justify-between gap-3">
            <span class="flex items-center gap-1.5"><i class="won h-0.5 w-3 rounded-full" />Won back</span>
            <span class="font-mono text-highlighted tabular-nums">{{ num(here.won) }}</span>
          </p>
          <p class="mt-1 text-toned">{{ here.result }}</p>
        </div>

        <input
          type="range"
          min="0"
          :max="chart.days.length - 1"
          :value="active ?? chart.days.length - 1"
          class="pointer-events-none absolute inset-0 size-full opacity-0"
          aria-label="Go through the days"
          :aria-valuetext="`${here.name}: staked ${num(here.staked)}, won ${num(here.won)} back. ${here.result}.`"
          @focus="active ??= chart.days.length - 1"
          @input="active = ($event.target as HTMLInputElement).valueAsNumber"
          @blur="active = null"
        />
      </div>

      <div class="col-start-2 flex" aria-hidden="true">
        <!-- Every third day, counted back from the last. -->
        <span v-for="(day, i) in chart.days" :key="day.t" class="flex w-0 flex-1 justify-center whitespace-nowrap">
          {{ (chart.days.length - 1 - i) % 3 ? '' : day.name }}
        </span>
      </div>
    </div>
  </figure>
</template>

<style scoped>
.staked {
  background: color-mix(in oklab, var(--ui-text-muted) 45%, var(--ui-bg));
}

.won {
  background: var(--ui-secondary);
}

.bar {
  position: absolute;
  inset-inline: 0;
  bottom: 0;
  margin-inline: auto;
  border-radius: 4px 4px 0 0;
}
</style>
