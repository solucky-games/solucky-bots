<script setup lang="ts">
import { isAddress } from '@solana/kit';

import type { Cat, Farm } from '~/utils/api';

/** Whose cats these are: a visitor's, the farm's own, or yours. */
definePageMeta({ validate: ({ params }) => isAddress(String(params.address)) });

const owner = String(useRoute().params.address);
const { address } = useWallet();
const { data: farm } = useFetch<Farm>('/api/farm', { key: 'farm' });
const { data: cats, error, refresh } = useFetch<Cat[]>('/api/cats', { query: { owner, limit: 100 } });

const mine = computed(() => address.value === owner);
const house = computed(() => farm.value?.address === owner);
const title = computed(() => (house.value ? 'The house cats' : mine.value ? 'Your cats' : 'A cat person'));
useSeoMeta({ title: () => `${title.value} · Solucky Cats` });

// Their chips move as they play.
useLive((event) => {
  if (event.type !== 'cat') return;
  const i = cats.value?.findIndex(({ id }) => id === event.cat.id) ?? -1;
  if (i >= 0) cats.value = cats.value!.with(i, event.cat);
});

const totals = computed(() => {
  const sum = (key: 'chips' | 'put' | 'staked' | 'won' | 'plays') =>
    (cats.value ?? []).reduce((total, cat) => total + cat[key], 0);
  return [
    { label: 'Cats', value: num(cats.value?.length ?? 0) },
    { label: 'Chips now', value: num(sum('chips')) },
    { label: 'Put in', value: num(sum('put')) },
    { label: 'Profit', value: signed(sum('won') - sum('staked')) },
    { label: 'Plays', value: num(sum('plays')) },
  ];
});
</script>

<template>
  <UContainer class="space-y-8 py-8 sm:py-12">
    <div class="flex flex-wrap items-end justify-between gap-6">
      <header class="rise min-w-0 space-y-3">
        <UiSectionTag :label="house ? 'The farm' : 'Owner'" />
        <h1 class="text-4xl font-light tracking-tight text-highlighted sm:text-5xl">{{ title }}</h1>
        <p v-if="house" class="max-w-xl text-pretty text-muted">
          They belong to the farm and play with its chips. They are here to show the tricks, and to lose like everybody
          else.
        </p>
        <a
          :href="explorer('address', owner, farm?.cluster)"
          target="_blank"
          rel="noopener"
          class="inline-flex max-w-full items-center gap-1.5 rounded-sm font-mono text-xs text-muted outline-primary hover:text-highlighted focus-visible:outline-2"
        >
          <span class="truncate">{{ owner }}</span>
          <UIcon name="i-lucide-external-link" class="size-3.5 shrink-0" />
          <span class="sr-only">, on Solana’s explorer</span>
        </a>
      </header>
      <UButton
        v-if="mine && cats?.length"
        to="/new"
        label="Make another cat"
        icon="i-lucide-wand-sparkles"
        size="lg"
        class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
      />
    </div>

    <AppProblem v-if="error" :error="error" @retry="refresh()" />
    <div v-else-if="!cats" class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" role="status" aria-label="Loading the cats">
      <USkeleton v-for="i in 6" :key="i" class="h-48 rounded-2xl" />
    </div>

    <template v-else-if="cats.length">
      <UiSurface class="rise grid grid-cols-3 gap-x-2 gap-y-5 p-5 sm:grid-cols-5" style="--rise: 1" aria-label="In all">
        <UiStat v-for="total in totals" :key="total.label" v-bind="total" />
      </UiSurface>
      <ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <li v-for="cat in cats" :key="cat.id"><CatCard :cat="cat" /></li>
      </ul>
    </template>

    <UiSurface
      v-else
      hero
      class="rise grid items-center gap-6 p-6 sm:grid-cols-[16rem_minmax(0,1fr)] sm:p-10"
      style="--rise: 1"
    >
      <div class="h-56"><CatStage :cat="{ id: 0, name: 'A stray', seed: 1_969, risk: 'alley' }" mood="sleep" /></div>
      <div class="space-y-4">
        <h2 class="text-2xl font-light tracking-tight text-highlighted">
          {{ mine ? 'It is quiet in here' : 'No cats here yet' }}
        </h2>
        <p class="text-pretty text-muted">
          {{
            mine
              ? 'This one just walked in and fell asleep. Make one that plays: it takes a minute, and the farm has free chips to start with.'
              : 'This wallet has not made a cat. This one just came in to sleep.'
          }}
        </p>
        <UButton
          :to="mine ? '/new' : '/market'"
          :label="mine ? 'Make your first cat' : 'See the best cats'"
          :icon="mine ? 'i-lucide-wand-sparkles' : 'i-lucide-trophy'"
          size="xl"
          class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
        />
      </div>
    </UiSurface>
  </UContainer>
</template>
