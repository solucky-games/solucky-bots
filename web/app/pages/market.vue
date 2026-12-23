<script setup lang="ts">
import { GAMES, RISKS, type Farm, type Game, type Market, type Range, type Risk } from '~/utils/api';

useSeoMeta({
  title: 'The cat show · Solucky Cats',
  description: 'The best cats of the farm, ranked by what their chips brought back. Copy the one you like.',
});

const RANGES = [
  { value: '24h', label: '24 hours' },
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
  { value: 'all', label: 'All time' },
] as const satisfies { value: Range; label: string }[];
const SORTS = [
  { value: 'return', label: 'Return' },
  { value: 'profit', label: 'Profit' },
  { value: 'wins', label: 'Wins' },
] as const;
const GAME_ITEMS: { value: Game | 'any'; label: string; icon: string }[] = [
  { value: 'any', label: 'Every game', icon: 'i-lucide-dices' },
  ...GAMES.map((game) => ({ value: game, label: GAME_INFO[game].name, icon: GAME_INFO[game].icon })),
];
const RISK_ITEMS: { value: Risk | 'any'; label: string; icon: string }[] = [
  { value: 'any', label: 'Every kind', icon: 'i-lucide-paw-print' },
  ...RISKS.map((risk) => ({ value: risk, label: RISK_INFO[risk].name, icon: RISK_INFO[risk].icon })),
];

/** A rosette's frill: a circle of petals. */
const FRILL = `M${Array.from({ length: 48 }, (_, i) => {
  const r = i % 2 ? 18.5 : 22;
  const a = (i * Math.PI) / 24;
  return `${(24 + r * Math.sin(a)).toFixed(2)} ${(22 - r * Math.cos(a)).toFixed(2)}`;
}).join('L')}Z`;

const route = useRoute();
const router = useRouter();

/** A filter kept in the address, unless it has its usual value. */
function filter<T extends string>(key: string, options: readonly { value: T }[], usual: T) {
  return computed<T>({
    get: () => options.find(({ value }) => value === route.query[key])?.value ?? usual,
    set: (value) => void router.replace({ query: { ...route.query, [key]: value === usual ? undefined : value } }),
  });
}
const range = filter('range', RANGES, '7d');
const sort = filter('sort', SORTS, 'return');
const game = filter('game', GAME_ITEMS, 'any');
const risk = filter('risk', RISK_ITEMS, 'any');
const query = computed(() => ({
  range: range.value,
  sort: sort.value,
  game: game.value === 'any' ? undefined : game.value,
  risk: risk.value === 'any' ? undefined : risk.value,
}));

const { data: farm } = useFetch<Farm>('/api/farm', { key: 'farm' });
// One key for every filter: the last ranking stays in place until the next one is here.
const { data: market, error, status, refresh } = useFetch<Market>('/api/market', { key: 'market', query });

const PAGE = 24;
const shown = ref(PAGE);
const rookies = ref(PAGE / 2);
watch(query, () => {
  shown.value = PAGE;
  rookies.value = PAGE / 2;
});

/** What the list and the podium say of a cat, over the range. */
const rows = computed(() =>
  (market.value?.ranked ?? []).map((cat) => {
    const { plays, wins, staked, won } = cat.period;
    const tone = won > staked ? 'text-success' : '';
    return {
      cat,
      back: signedPercent(returnOf(cat.period)),
      stats: [
        { label: 'Return', value: signedPercent(returnOf(cat.period)), tone },
        { label: 'Profit', value: signed(won - staked), tone },
        { label: 'Plays', value: compact(plays) },
        { label: 'Wins', value: `${plays ? Math.round((100 * wins) / plays) : 0}%` },
      ],
    };
  }),
);
const PRIZES = ['Best in show', 'Runner-up', 'Third place'];
</script>

<template>
  <UContainer class="space-y-8 py-8 sm:py-12">
    <div class="flex flex-wrap items-end justify-between gap-x-10 gap-y-6">
      <header class="rise max-w-xl space-y-3">
        <UiSectionTag label="Market" />
        <h1 class="text-4xl font-light tracking-tight text-highlighted sm:text-5xl">The cat show</h1>
        <p class="text-pretty text-muted">
          The farm’s cats, judged on what their chips brought back. Copy one you like, or enter your own.
        </p>
      </header>

      <div
        class="rise grid grid-cols-2 gap-3 max-sm:w-full sm:grid-cols-[auto_auto]"
        style="--rise: 1"
        role="group"
        aria-label="Filters"
      >
        <AppChoice v-model="range" legend="Time" hide-legend :items="RANGES" class="max-sm:col-span-2" />
        <AppChoice v-model="sort" legend="Best by" hide-legend :items="SORTS" class="max-sm:col-span-2" />
        <USelect v-model="game" :items="GAME_ITEMS" size="lg" aria-label="Game" />
        <USelect v-model="risk" :items="RISK_ITEMS" size="lg" aria-label="Kind of cat" />
      </div>
    </div>

    <AppProblem v-if="error" :error="error" @retry="refresh()" />
    <div v-else-if="!market" class="space-y-3" role="status" aria-label="Loading the cats">
      <USkeleton class="h-96 rounded-3xl" />
      <USkeleton v-for="i in 4" :key="i" class="h-18 rounded-2xl" />
    </div>

    <div v-else class="space-y-12 transition-opacity" :class="{ 'opacity-50': status === 'pending' }">
      <UEmpty
        v-if="!rows.length"
        icon="i-lucide-trophy"
        title="No cat has made the show yet"
        :description="`It takes ${farm?.minPlays ?? 'a few'} settled plays. Try a longer time or another kind of cat.`"
        variant="outline"
      />
      <template v-else>
        <section class="stage rise" style="--rise: 2" aria-label="The podium">
          <ol class="podium">
            <li v-for="({ cat, back, stats }, i) in rows.slice(0, 3)" :key="cat.id" class="place" :class="`place-${i + 1}`">
              <NuxtLink :to="`/cats/${cat.id}`" class="flex flex-col items-center outline-none">
                <CatPortrait :cat="cat" :size="i ? 170 : 230" :mood="i ? 'idle' : 'happy'" class="star" />
                <span class="plinth">
                  <svg viewBox="0 0 48 62" class="rosette" aria-hidden="true">
                    <path d="M15 32 8 60l9-5 6 7 4-28zM33 32l7 28-9-5-6 7-4-28z" class="ribbon" />
                    <path :d="FRILL" />
                    <circle cx="24" cy="22" r="13.5" class="face" />
                    <text x="24" y="27.5" text-anchor="middle">{{ i + 1 }}</text>
                  </svg>
                  <span class="kicker text-[0.6rem] max-sm:tracking-normal">{{ PRIZES[i] }}</span>
                  <span class="leading-tight text-balance text-highlighted sm:text-lg">{{ cat.name }}</span>
                  <span class="readout text-xl sm:text-4xl">{{ back }}</span>
                  <span class="font-mono text-xs text-muted tabular-nums max-sm:hidden">
                    {{ stats[1]!.value }} chips, {{ stats[2]!.value }} plays
                  </span>
                </span>
              </NuxtLink>
            </li>
          </ol>
        </section>

        <section class="space-y-4">
          <div class="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-2">
            <h2 class="text-2xl font-light tracking-tight text-highlighted">Every ranked cat</h2>
            <p class="flex gap-2 text-sm text-pretty text-muted">
              <UIcon name="i-lucide-scale" class="mt-0.5 size-4 shrink-0 text-secondary" />
              A cat needs {{ farm?.minPlays ?? 'enough' }} settled plays to rank. The house has the edge, and past wins do
              not predict future ones.
            </p>
          </div>

          <!-- One table: from lg up its rows are lines, below they are cards. The roles stay whatever the layout. -->
          <table role="table" class="block text-sm">
            <caption class="sr-only">
              The cats, best first
            </caption>
            <thead role="rowgroup" class="block max-lg:sr-only">
              <tr role="row" class="line kicker px-4 pb-2 text-[0.65rem]">
                <th role="columnheader" class="text-start font-medium">Place</th>
                <th role="columnheader" class="text-start font-medium">Cat</th>
                <th v-for="{ label } in rows[0]!.stats" :key="label" role="columnheader" class="text-end font-medium">
                  {{ label }}
                </th>
                <th role="columnheader" class="ps-4 text-start font-medium">Its chips</th>
                <th role="columnheader"><span class="sr-only">Copy</span></th>
              </tr>
            </thead>
            <tbody role="rowgroup" class="grid gap-3 sm:max-lg:grid-cols-2">
              <tr
                v-for="{ cat, stats } in rows.slice(0, shown)"
                :key="cat.id"
                role="row"
                class="line rounded-2xl p-4 shadow-(--neu-sm) transition-shadow duration-300 lg:py-2 lg:shadow-(--neu-xs) lg:hover:shadow-(--neu-sm)"
              >
                <td
                  role="cell"
                  class="font-mono text-lg tabular-nums max-lg:absolute max-lg:end-4 max-lg:top-4"
                  :class="cat.rank > 3 ? 'text-muted' : 'text-secondary'"
                >
                  <span class="lg:sr-only">#</span>{{ cat.rank }}
                </td>
                <th role="rowheader" scope="row" class="min-w-0 text-start font-normal max-lg:col-span-4">
                  <NuxtLink
                    :to="`/cats/${cat.id}`"
                    class="group flex items-center gap-3 rounded-xl outline-primary focus-visible:outline-2"
                  >
                    <CatPortrait :cat="cat" :size="60" :mood="moodOf(cat)" />
                    <span class="min-w-0 space-y-1">
                      <span class="block truncate text-base text-highlighted group-hover:text-primary">{{ cat.name }}</span>
                      <CatRisk :risk="cat.risk" />
                    </span>
                  </NuxtLink>
                </th>
                <td v-for="{ label, value, tone } in stats" :key="label" role="cell" class="lg:text-end">
                  <span class="kicker block text-[0.6rem] lg:hidden">{{ label }}</span>
                  <span class="font-mono tabular-nums" :class="tone || 'text-highlighted'">{{ value }}</span>
                </td>
                <td role="cell" class="h-9 max-lg:col-span-2 lg:ps-4">
                  <ChartSpark :values="cat.spark" />
                </td>
                <td role="cell" class="max-lg:col-span-2 lg:text-end">
                  <UButton
                    :to="{ path: '/new', query: { copy: cat.id } }"
                    icon="i-lucide-copy"
                    color="neutral"
                    variant="outline"
                    class="max-lg:w-full max-lg:justify-center"
                  >
                    Copy this cat
                    <span v-if="cat.copies" class="font-mono text-xs text-muted">
                      {{ num(cat.copies) }}<span class="sr-only"> copies so far</span>
                    </span>
                  </UButton>
                </td>
              </tr>
            </tbody>
          </table>
          <UButton
            v-if="rows.length > shown"
            :label="`Show ${Math.min(PAGE, rows.length - shown)} more`"
            icon="i-lucide-chevron-down"
            color="neutral"
            variant="outline"
            class="mx-auto flex"
            @click="shown += PAGE"
          />
        </section>
      </template>

      <section v-if="market.rookies.length" class="space-y-4">
        <div>
          <h2 class="text-2xl font-light tracking-tight text-highlighted">Rookies</h2>
          <p class="mt-1 text-sm text-muted">Too few plays to rank yet.</p>
        </div>
        <ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <li v-for="cat in market.rookies.slice(0, rookies)" :key="cat.id"><CatCard :cat="cat" /></li>
        </ul>
        <UButton
          v-if="market.rookies.length > rookies"
          label="Show more rookies"
          icon="i-lucide-chevron-down"
          color="neutral"
          variant="outline"
          class="mx-auto flex"
          @click="rookies += PAGE"
        />
      </section>
    </div>
  </UContainer>
</template>

<style scoped>
/* The show: curtains drawn aside, a light on each cat, and the three steps they sit on. */
.stage {
  --curtain: color-mix(in oklab, var(--lucky-from) 38%, var(--ui-bg));
  --fold: color-mix(in oklab, var(--lucky-to) 26%, var(--ui-bg));
  position: relative;
  overflow: hidden;
  padding: 2rem 0.5rem 0;
  border-radius: calc(var(--ui-radius) * 6);
  background: radial-gradient(60% 80% at 50% 100%, color-mix(in oklab, var(--lucky-to) 24%, transparent), transparent);
  box-shadow: var(--neu-in);
}

.stage::before,
.stage::after {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 17%;
  background: repeating-linear-gradient(90deg, var(--fold), var(--curtain) 0.7rem, var(--fold) 1.5rem);
  border-end-end-radius: 100% 92%;
}

.stage::after {
  inset: 0 0 0 auto;
  scale: -1 1;
}

.podium {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 17rem));
  align-items: end;
  justify-content: center;
}

/* The lights: three cones from above the stage, fading on their way down. */
.podium::before {
  content: '';
  position: absolute;
  inset: -2rem 0 0;
  z-index: -1;
  background:
    conic-gradient(from 165deg at 50% -6rem, transparent, var(--ui-secondary) 7deg 23deg, transparent 30deg),
    conic-gradient(from 165deg at max(16.6%, 50% - 17rem) -6rem, transparent, var(--ui-tertiary) 7deg 23deg, transparent 30deg),
    conic-gradient(from 165deg at min(83.4%, 50% + 17rem) -6rem, transparent, var(--ui-primary) 7deg 23deg, transparent 30deg);
  mask: linear-gradient(rgb(0 0 0 / 0.4), transparent 75%);
}

.place {
  --light: var(--ui-tertiary);
  --step: 2.75rem;
  order: 1;
}

.place-1 {
  --light: var(--ui-secondary);
  --step: 5rem;
  order: 2;
}

.place-3 {
  --light: var(--ui-primary);
  --step: 1.5rem;
  order: 3;
}

.place a:focus-visible .plinth {
  outline: 2px solid var(--ui-primary);
  outline-offset: -4px;
}

/* On the step, not behind it. */
.star {
  z-index: 1;
  margin-bottom: -1rem;
}

.plinth {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.35rem;
  width: 100%;
  padding: 2.25rem 0.5rem calc(1.25rem + var(--step));
  text-align: center;
  background: linear-gradient(color-mix(in oklab, var(--light) 12%, var(--ui-bg-elevated)), var(--ui-bg));
}

/* The step's top, seen from a little above. */
.plinth::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 0.9rem;
  background: color-mix(in oklab, var(--light) 30%, var(--ui-bg-accented));
  clip-path: polygon(5% 0, 95% 0, 100% 100%, 0 100%);
}

.rosette {
  width: 3rem;
  fill: var(--light);
}

.rosette .ribbon {
  opacity: 0.6;
}

.rosette .face {
  fill: var(--ui-bg);
}

.rosette text {
  font: 600 1rem var(--font-mono);
}

.line {
  position: relative;
  display: grid;
  align-items: center;
}

@media (max-width: 39.98rem) {
  .stage::before,
  .stage::after {
    width: 9%;
  }

  /* The portrait sets its size on itself. */
  .star {
    width: 6.5rem !important;
    height: 6.5rem !important;
    margin-bottom: -0.7rem;
  }

  .place-1 .star {
    width: 8.5rem !important;
    height: 8.5rem !important;
  }
}

@media (max-width: 63.98rem) {
  .line {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.9rem 0.75rem;
  }
}

@media (min-width: 64rem) {
  .line {
    grid-template-columns: 2.5rem minmax(0, 1fr) repeat(2, 5.5rem) 4rem 3.5rem 9rem 11rem;
    column-gap: 1rem;
  }
}
</style>
