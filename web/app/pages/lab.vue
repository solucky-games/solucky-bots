<script setup lang="ts">
import { RISKS } from '~/utils/api';

const route = useRoute();
const view = computed(() => String(route.query.view ?? 'grid'));
const size = computed(() => Number(route.query.size ?? 150));
const from = computed(() => Number(route.query.from ?? 1));
const n = computed(() => Number(route.query.n ?? 60));
const only = computed(() => route.query.risk as string | undefined);
const moodIs = computed(() => route.query.mood as Mood | undefined);
const seeds = computed(() => (route.query.seeds ? String(route.query.seeds).split(',').map(Number) : null));
const cats = computed(() =>
  Array.from({ length: seeds.value?.length ?? n.value }, (_, i) => ({
    id: i,
    name: `Cat ${i}`,
    seed: seeds.value?.[i] ?? Math.imul(from.value + i, 2654435761) >>> 0,
    risk: (only.value ?? RISKS[i % 5]) as (typeof RISKS)[number],
  })),
);
const { data: farmCats } = useFetch<any[]>('/api/cats?limit=60');
const MOODS = ['idle', 'happy', 'sad', 'sleep'] as const;
</script>

<template>
  <div class="p-4">
    <div v-if="view === 'farm' && farmCats" :style="{ height: `${route.query.h ?? 600}px` }" class="-m-4">
      <FarmScene :cats="farmCats.slice(0, Number(route.query.cats ?? 60))" />
    </div>
    <div v-if="view === 'stage'" class="flex flex-wrap gap-4">
      <div v-for="cat in cats" :key="cat.id" class="h-[460px] w-[380px] rounded-2xl shadow-(--neu)">
        <CatStage :cat="cat" :mood="moodIs ?? 'idle'" />
      </div>
    </div>
    <div v-if="view === 'grid'" class="flex flex-wrap gap-2">
      <button v-for="(cat, i) in cats" :key="i" class="rounded-xl text-[10px] text-muted">
        <img
          v-if="route.query.svg"
          :src="catSvg(cat.seed, cat.risk)"
          :width="size"
          :height="size"
          alt=""
          class="inline"
        />
        <CatPortrait
          :cat="cat"
          :size="size"
          :mood="moodIs ?? (route.query.moods ? MOODS[Math.floor(i / 5) % 4] : 'idle')"
        />
        <span v-if="route.query.labels">{{ traits(cat.seed).coat }} {{ rarity(cat.seed) }} {{ i }}</span>
      </button>
    </div>
  </div>
</template>
