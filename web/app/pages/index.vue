<script setup lang="ts">
import type { Cat, Farm, Play, Race, Range } from '~/utils/api';

const about =
  'Cat bots play the S☉Lucky games on Solana devnet, day and night. Watch them, make your own, copy the best.';
useSeoMeta({ title: 'Solucky Cats', ogTitle: 'Solucky Cats', description: about, ogDescription: about });

const RANGES = [
  { value: '24h', label: '24 hours' },
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
] as const satisfies { value: Range; label: string }[];
const STEPS = [
  {
    icon: 'i-lucide-gift',
    title: 'A cat gets chips',
    text: 'The farm gives it a free starter, or you send it devnet SOL. It buys its chips with that.',
  },
  {
    icon: 'i-lucide-paw-print',
    title: 'It plays by its own rules',
    text: 'Which games, how much, how often, when to stop: you say it once, then the cat gets on with it.',
  },
  {
    icon: 'i-lucide-link',
    title: 'Everything is on-chain',
    text: 'Each cat has its own wallet, and each bet its own transaction. Click any play and check.',
  },
];
/** The most rows the live feed shows. */
const FEED = 12;

const { data: farm, refresh: refreshFarm } = useFetch<Farm>('/api/farm', { key: 'farm' });
const { data: cats, error: catsError, refresh: refreshCats } = useFetch<Cat[]>('/api/cats', { query: { limit: 60 } });
const {
  data: plays,
  error: playsError,
  refresh: refreshPlays,
} = useFetch<Play[]>('/api/plays', { query: { limit: FEED } });
const range = ref<(typeof RANGES)[number]['value']>('24h');
// One key for every range: the last race stays in place until the next one is here.
const {
  data: race,
  error: raceError,
  status: raceStatus,
  refresh: refreshRace,
} = useFetch<Race>('/api/race', { key: 'race', query: { range } });

const over = ({ status }: Play) => status === 'won' || status === 'lost';

const { online, refused } = useLive((event) => {
  if (event.type === 'play') follow(event.play);
  if (event.type === 'cat') meet(event.cat);
});

function follow(play: Play) {
  const known = plays.value?.find(({ id }) => id === play.id);
  if (known) plays.value = plays.value!.map((row) => (row === known ? play : row));
  else if (play.id > (plays.value?.[0]?.id ?? 0)) plays.value = [play, ...(plays.value ?? [])].slice(0, FEED * 4);
  if (!over(play) || (known && over(known))) return;

  // A play just ended: the totals and the race move with it.
  if (farm.value) {
    const { plays: n, staked, won, best } = farm.value;
    farm.value = {
      ...farm.value,
      plays: n + 1,
      staked: staked + play.stake,
      won: won + play.payout,
      best: play.status === 'won' && play.payout > (best?.payout ?? 0) ? play : best,
    };
  }
  const racer = race.value?.cats.find(({ cat }) => cat.id === play.cat.id);
  if (!racer) return;
  const profit = (racer.points.at(-1)?.profit ?? 0) + play.payout - play.stake;
  racer.points.push({ t: play.settledAt, profit });
  triggerRef(race);
}

function meet(cat: Cat) {
  const known = cats.value?.find(({ id }) => id === cat.id);
  if (known?.status !== cat.status) void refreshFarm();
  const others = cats.value ?? [];
  cats.value =
    cat.status === 'retired'
      ? others.filter((other) => other !== known)
      : known
        ? others.map((other) => (other === known ? cat : other))
        : [...others, cat];
}

// The feed stands still while someone reads it: on demand, or with the pointer or the focus on it.
const paused = ref(false);
const reading = ref(false);
/** The newest play when it stopped. */
const until = ref(Infinity);
watch([paused, reading], () => (until.value = paused.value || reading.value ? (plays.value?.[0]?.id ?? 0) : Infinity));
const feed = computed(() => plays.value?.filter(({ id }) => id <= until.value).slice(0, FEED));
const waiting = computed(() => plays.value?.filter(({ id }) => id > until.value).length ?? 0);

const totals = computed(() => {
  const f = farm.value;
  return [
    { label: 'Playing', value: f ? `${num(f.playing)}/${num(f.cats)}` : '—' },
    { label: 'Plays', value: f ? compact(f.plays) : '—' },
    { label: 'Staked', value: f ? compact(f.staked) : '—' },
    { label: 'Won back', value: f ? compact(f.won) : '—' },
  ];
});

// A picked cat gets a card. Picked from the keyboard, the focus goes to it, and back when it closes.
const picked = ref<number | null>(null);
const pickedCat = computed(() => cats.value?.find(({ id }) => id === picked.value));
const card = useTemplateRef<{ $el: HTMLElement }>('card');
let back: HTMLElement | null = null;
async function pick(cat: Cat) {
  picked.value = cat.id;
  const from = document.activeElement as HTMLElement | null;
  if (!from?.closest('[data-farm]')) return;
  back = from;
  await nextTick();
  card.value?.$el.focus();
}
function unpick() {
  picked.value = null;
  back?.focus();
  back = null;
}
</script>

<template>
  <div>
    <section aria-labelledby="title" class="relative isolate flex flex-col overflow-hidden lg:block">
      <!-- On a phone: the words, the farm, then its totals. Wider, the words and the totals float over the farm. -->
      <UContainer
        class="pointer-events-none relative z-10 max-lg:contents lg:flex lg:h-[max(34rem,70dvh)] lg:flex-col lg:justify-between lg:py-8"
      >
        <div class="rise pointer-events-auto max-w-md px-4 pt-8 sm:px-6 lg:p-0">
          <h1 id="title" class="text-4xl font-light tracking-tight text-highlighted sm:text-6xl">
            Solucky <span class="text-lucky">Cats</span>
          </h1>
          <p class="mt-3 text-pretty text-toned sm:mt-4 sm:text-lg">
            Cat bots play the S☉Lucky games with play money, day and night. Watch them, make your own, copy the best.
          </p>
          <div class="mt-5 flex flex-wrap gap-3 sm:mt-6">
            <UButton
              to="/new"
              label="Create a cat"
              icon="i-lucide-wand-sparkles"
              size="lg"
              class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
            />
            <UButton
              to="/market"
              label="See the best cats"
              icon="i-lucide-trophy"
              size="lg"
              color="neutral"
              variant="outline"
            />
          </div>
          <p
            v-if="farm?.halted"
            role="status"
            class="mt-5 flex gap-2.5 rounded-xl p-3 text-sm text-pretty shadow-(--neu-in-sm)"
          >
            <UIcon name="i-lucide-pause-circle" class="mt-0.5 size-4 shrink-0 text-warning" />
            <span
              ><span class="font-medium text-highlighted">Nobody is betting right now.</span> {{ farm.halted }}</span
            >
          </p>
          <p v-if="catsError" class="mt-5 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted" role="alert">
            {{ apiError(catsError) }}
            <UButton label="Try again" size="xs" color="neutral" variant="outline" @click="refreshCats()" />
          </p>
          <p v-else-if="cats && !cats.length" class="mt-5 text-sm text-muted">
            The farm is empty. The first cat gets the best spot on the roof.
          </p>
        </div>

        <dl
          class="rise pointer-events-auto order-3 mx-4 grid grid-cols-4 gap-2 rounded-2xl bg-default/70 px-2 py-3 shadow-(--neu-sm) backdrop-blur-md sm:mx-6 lg:m-0 lg:w-fit lg:gap-6 lg:px-5"
          style="--rise: 2"
          aria-label="The farm right now"
        >
          <UiStat v-for="total in totals" :key="total.label" v-bind="total" />
        </dl>
      </UContainer>

      <div
        class="relative order-2 h-[46dvh] min-h-80 lg:absolute lg:inset-y-0 lg:start-[24%] lg:end-0 lg:h-auto"
        data-farm
      >
        <FarmScene :cats="cats ?? []" class="absolute inset-0" @pick="pick" />
        <Transition name="card">
          <UiSurface
            v-if="pickedCat"
            ref="card"
            as="aside"
            tabindex="-1"
            :aria-label="pickedCat.name"
            class="absolute! inset-x-3 bottom-3 z-10 flex gap-4 bg-default/90! p-4 outline-primary backdrop-blur-md focus-visible:outline-2 sm:inset-x-auto sm:end-6 sm:bottom-6 sm:w-96"
            @keydown.esc="unpick"
          >
            <CatPortrait :cat="pickedCat" :size="80" :mood="moodOf(pickedCat)" />
            <div class="min-w-0 flex-1 space-y-1.5">
              <p class="truncate pe-8 text-lg leading-tight text-highlighted">{{ pickedCat.name }}</p>
              <CatStatus :cat="pickedCat" />
              <p class="font-mono text-sm text-highlighted tabular-nums">
                {{ num(pickedCat.chips) }} <span class="font-sans text-muted">chips</span>
              </p>
              <p class="line-clamp-2 text-xs text-pretty text-muted">{{ pickedCat.about }}</p>
              <NuxtLink
                :to="`/cats/${pickedCat.id}`"
                class="inline-flex items-center gap-1 rounded-sm text-sm font-medium text-primary outline-primary hover:underline focus-visible:outline-2"
              >
                Visit {{ pickedCat.name }}<UIcon name="i-lucide-arrow-right" class="size-4" />
              </NuxtLink>
            </div>
            <UButton
              icon="i-lucide-x"
              color="neutral"
              variant="ghost"
              size="sm"
              aria-label="Close"
              class="absolute end-2 top-2"
              @click="unpick"
            />
          </UiSurface>
        </Transition>
      </div>
    </section>

    <UContainer class="grid gap-x-10 gap-y-12 py-12 sm:py-16 lg:grid-cols-12">
      <section class="min-w-0 space-y-5 lg:col-span-5" aria-labelledby="live">
        <div class="flex items-center justify-between gap-4">
          <h2 id="live" class="text-2xl font-light tracking-tight text-highlighted">Live from the tables</h2>
          <span class="flex items-center gap-2 text-xs" :class="online ? 'text-tertiary' : 'text-muted'">
            <span class="led-dot" :class="{ 'animate-breathe': online }" aria-hidden="true" />
            {{ online ? 'Live' : refused ? 'Not live: close a few tabs, then reload' : 'Connecting…' }}
          </span>
        </div>
        <AppProblem v-if="playsError" :error="playsError" @retry="refreshPlays()" />
        <div v-else-if="!feed" class="space-y-2" role="status" aria-label="Loading the plays">
          <USkeleton v-for="i in 6" :key="i" class="h-14 rounded-2xl" />
        </div>
        <template v-else>
          <div
            @pointerenter="reading = true"
            @pointerleave="reading = false"
            @focusin="reading = true"
            @focusout="reading = false"
          >
            <PlayFeed :plays="feed" />
          </div>
          <div class="flex items-center justify-between gap-4 text-sm text-muted">
            <span aria-live="polite">{{
              waiting ? `${waiting} new ${waiting === 1 ? 'play' : 'plays'} waiting` : ''
            }}</span>
            <UButton
              :label="paused ? 'Resume' : 'Pause'"
              :icon="paused ? 'i-lucide-play' : 'i-lucide-pause'"
              :aria-pressed="paused"
              size="sm"
              color="neutral"
              variant="outline"
              @click="paused = !paused"
            />
          </div>
        </template>
      </section>

      <div class="min-w-0 space-y-12 lg:col-span-7">
        <section class="space-y-5" aria-labelledby="race">
          <div class="flex flex-wrap items-center justify-between gap-4">
            <h2 id="race" class="text-2xl font-light tracking-tight text-highlighted">The race</h2>
            <AppChoice v-model="range" legend="Since" hide-legend :items="RANGES" />
          </div>
          <UiSurface class="p-4 transition-opacity sm:p-6" :class="{ 'opacity-60': raceStatus === 'pending' }">
            <AppProblem v-if="raceError" :error="raceError" @retry="refreshRace()" />
            <USkeleton v-else-if="!race" class="h-80 rounded-2xl" />
            <ChartRace v-else :race="race" />
          </UiSurface>
        </section>

        <section class="space-y-4" aria-labelledby="best">
          <h2 id="best" class="text-2xl font-light tracking-tight text-highlighted">Biggest win today</h2>
          <PlayFeed v-if="farm?.best" :plays="[farm.best]" />
          <p v-else class="text-sm text-muted">{{ farm ? 'No win yet today. The day is young.' : '' }}</p>
        </section>
      </div>

      <section class="space-y-6 lg:col-span-12" aria-labelledby="how">
        <h2 id="how" class="text-2xl font-light tracking-tight text-highlighted">How it works</h2>
        <ol class="grid gap-4 sm:grid-cols-3">
          <li v-for="(step, i) in STEPS" :key="step.title" class="flex gap-4 rounded-2xl p-5 shadow-(--neu-sm)">
            <span class="grid size-10 shrink-0 place-items-center rounded-xl shadow-(--neu-in-sm)">
              <UIcon :name="step.icon" class="size-5 text-tertiary" />
            </span>
            <span>
              <span class="kicker block text-[0.6rem]">Step {{ i + 1 }}</span>
              <span class="mt-1 block font-medium text-highlighted">{{ step.title }}</span>
              <span class="mt-1 block text-sm text-pretty text-muted">{{ step.text }}</span>
            </span>
          </li>
        </ol>
        <p class="flex gap-2.5 text-sm text-pretty text-muted">
          <UIcon name="i-lucide-scale" class="mt-0.5 size-4 shrink-0 text-secondary" />
          Every game keeps an edge for the house, so over time most cats lose their chips. It is play money, and the
          cats take it well.
        </p>
      </section>
    </UContainer>
  </div>
</template>

<style scoped>
.card-enter-active,
.card-leave-active {
  transition:
    opacity 0.25s,
    translate 0.4s var(--ease-out-expo);
}

.card-enter-from,
.card-leave-to {
  opacity: 0;
  translate: 0 1rem;
}
</style>
