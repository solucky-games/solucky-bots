<script setup lang="ts">
import type { Cat, Ranked } from '~/utils/api';

/**
 * A cat at a glance; the whole card is the link to its page. In a ranking
 * (`Ranked`), its profit and plays are the range's, with its return over it.
 */
const props = defineProps<{ cat: Cat | Ranked }>();

const ranked = computed(() => ('period' in props.cat ? props.cat : null));
const totals = computed(() => ranked.value?.period ?? props.cat);
const profit = computed(() => totals.value.won - totals.value.staked);
</script>

<template>
  <NuxtLink
    :to="`/cats/${props.cat.id}`"
    class="flex flex-col gap-4 rounded-2xl bg-default p-4 shadow-(--neu-sm) transition-shadow duration-300 outline-primary hover:shadow-(--neu) focus-visible:outline-2"
  >
    <span class="flex items-center gap-4">
      <CatPortrait :cat="props.cat" :size="88" :mood="moodOf(props.cat)" class="shrink-0" />
      <span class="min-w-0 flex-1 space-y-2">
        <span class="flex items-baseline justify-between gap-2">
          <span class="truncate text-lg leading-tight text-highlighted">{{ props.cat.name }}</span>
          <span v-if="ranked?.rank" class="font-mono text-sm text-secondary">#{{ ranked.rank }}</span>
        </span>
        <CatStatus :cat="props.cat" />
        <span class="flex items-center justify-between gap-2">
          <CatRisk :risk="props.cat.risk" />
          <span v-if="props.cat.copies" class="inline-flex items-center gap-1 text-xs text-muted">
            <UIcon name="i-lucide-copy" class="size-3.5" />
            {{ num(props.cat.copies) }}<span class="sr-only"> copies</span>
          </span>
        </span>
      </span>
    </span>

    <span class="grid grid-cols-3 gap-2 rounded-xl px-3 py-2.5 shadow-(--neu-in-sm)">
      <span>
        <span class="kicker block text-[0.6rem]">Chips</span>
        <span class="font-mono text-sm text-highlighted tabular-nums">{{ compact(props.cat.chips) }}</span>
      </span>
      <span>
        <span class="kicker block text-[0.6rem]">Profit</span>
        <span class="font-mono text-sm tabular-nums" :class="profit > 0 ? 'text-success' : 'text-highlighted'">{{
          signed(profit)
        }}</span>
      </span>
      <span>
        <span class="kicker block text-[0.6rem]">Plays</span>
        <span class="font-mono text-sm text-highlighted tabular-nums">{{ compact(totals.plays) }}</span>
      </span>
    </span>

    <span v-if="ranked" class="flex items-center justify-between gap-4 px-3">
      <span class="shrink-0">
        <span class="kicker block text-[0.6rem]">Return</span>
        <span class="font-mono text-sm text-highlighted tabular-nums">{{ signedPercent(returnOf(ranked.period)) }}</span>
      </span>
      <ChartSpark :values="ranked.spark" class="h-9 w-32 min-w-0" />
    </span>
  </NuxtLink>
</template>
