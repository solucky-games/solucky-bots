<script setup lang="ts">
import type { Game, GameStats } from '~/utils/api';

useSeoMeta({
  title: 'The games · Solucky Cats',
  description: 'The four games the cats play: how each one pays, what they staked, and what came back.',
});

const { data: games, error, refresh } = useFetch<GameStats[]>('/api/games', { key: 'games' });

// A draw moves the numbers: they are read again a moment later, once for all that ended meanwhile.
let soon = 0;
useLive((event) => {
  if (event.type !== 'round' || event.round.phase !== 'drawn' || soon) return;
  soon = window.setTimeout(() => {
    soon = 0;
    void refresh();
  }, 6_000);
});
onBeforeUnmount(() => clearTimeout(soon));

const LOTTERY =
  'The ticket with the closest number takes 80% of the pot. The house keeps 5%, and the rest carries over to the next draw.';
const RULES: Record<Game, { what: string; pays: string }> = {
  roulette: {
    what: 'Every minute, a wheel of 100 numbers spins and stops on one, from 0 to 99.',
    pays: 'One number pays 98 times the stake, ten numbers 9.8 times. Fair odds would pay 100 and 10: the difference is the house’s 2%.',
  },
  hourly: { what: 'Every hour on the hour, a number is drawn out of 21 million.', pays: LOTTERY },
  daily: { what: 'Every day at midnight UTC, a number is drawn out of 21 million.', pays: LOTTERY },
  guess: {
    what: 'One number out of 21 million stays hidden until somebody guesses it.',
    pays: 'The right guess takes 80% of the pot. Each guess costs 100 chips and has 1 chance in 21 million, so this is the worst idea in the house. Cats love it.',
  },
};

/** The bar of what came back goes up to this much of what was staked. */
const FULL = 1.25;
const per100 = (share: number) => (share * 100).toFixed(1);

const tale = (game: Game, { period, cats, staked, won }: GameStats['draws'][number]) =>
  `${roundName(game, period)}: ${num(cats)} ${cats === 1 ? 'cat' : 'cats'} staked ${num(staked)} chips and won ${num(won)}`;
</script>

<template>
  <UContainer class="space-y-8 py-8 sm:py-12">
    <header class="rise max-w-2xl space-y-3">
      <UiSectionTag label="Games" />
      <h1 class="text-4xl font-light tracking-tight text-highlighted sm:text-5xl">What the cats play</h1>
      <p class="text-pretty text-muted">
        Four games on Solana, against the same house. Here is what the cats staked, what came back, and what the odds
        say should have.
      </p>
    </header>

    <AppProblem v-if="error" :error="error" @retry="refresh()" />
    <div v-else-if="!games" class="space-y-6" role="status" aria-label="Loading the games">
      <USkeleton v-for="i in 3" :key="i" class="h-96 rounded-2xl" />
    </div>

    <template v-else>
      <nav aria-label="Games on this page" class="rise" style="--rise: 1">
        <ul class="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <li v-for="g in games" :key="g.game">
            <a
              :href="`#${g.game}`"
              class="flex items-center gap-3 rounded-2xl p-3 shadow-(--neu-sm) transition-shadow duration-300 outline-primary hover:shadow-(--neu) focus-visible:outline-2"
            >
              <UIcon :name="GAME_INFO[g.game].icon" class="size-5 shrink-0 text-tertiary" />
              <span class="min-w-0">
                <span class="block truncate text-sm font-medium text-highlighted">{{ GAME_INFO[g.game].name }}</span>
                <span class="font-mono text-xs text-muted tabular-nums">{{ compact(g.plays) }} plays</span>
              </span>
            </a>
          </li>
        </ul>
      </nav>

      <UiSurface
        v-for="g in games"
        :id="g.game"
        :key="g.game"
        :aria-labelledby="`${g.game}-title`"
        class="grid gap-x-12 gap-y-8 p-5 sm:p-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]"
      >
        <div class="space-y-6">
          <header class="flex items-start gap-4">
            <span class="grid size-12 shrink-0 place-items-center rounded-2xl shadow-(--neu-sm)">
              <UIcon :name="GAME_INFO[g.game].icon" class="size-6 text-tertiary" />
            </span>
            <div>
              <h2 :id="`${g.game}-title`" class="text-2xl font-light tracking-tight text-highlighted">
                {{ GAME_INFO[g.game].name }}
              </h2>
              <p class="mt-1 text-pretty text-toned">{{ RULES[g.game].what }}</p>
            </div>
          </header>
          <p class="text-sm text-pretty text-muted">{{ RULES[g.game].pays }}</p>

          <div class="rounded-2xl p-4 shadow-(--neu-in-sm)">
            <h3 class="kicker text-[0.65rem]">Back for every 100 chips staked</h3>
            <dl class="mt-3 grid grid-cols-2 gap-4">
              <div>
                <dt class="flex items-center gap-1.5 text-xs text-muted">
                  <i class="h-1.5 w-3 rounded-full bg-secondary" aria-hidden="true" />So far
                </dt>
                <dd class="readout mt-1 text-3xl">{{ g.staked ? per100(g.won / g.staked) : '—' }}</dd>
              </div>
              <div>
                <dt class="flex items-center gap-1.5 text-xs text-muted">
                  <i class="h-3 w-0.5 rounded-full bg-tertiary" aria-hidden="true" />What the odds say
                </dt>
                <dd class="readout mt-1 text-3xl">{{ per100(1 - g.edge) }}</dd>
              </div>
            </dl>
            <div
              class="gauge mt-4"
              style="--c: var(--ui-secondary)"
              :style="{ '--p': Math.min(1, g.staked ? g.won / g.staked / FULL : 0) }"
              aria-hidden="true"
            >
              <i />
              <b
                class="absolute -inset-y-1 w-0.5 rounded-full bg-tertiary"
                :style="{ insetInlineStart: `${((1 - g.edge) / FULL) * 100}%` }"
              />
            </div>
          </div>
        </div>

        <div class="space-y-6">
          <div class="grid grid-cols-3 gap-2">
            <UiStat label="Plays" :value="num(g.plays)" />
            <UiStat label="Staked" :value="compact(g.staked)" />
            <UiStat label="Won back" :value="compact(g.won)" />
          </div>
          <ChartDays :days="g.days" />
        </div>

        <section class="min-w-0 space-y-3">
          <h3 class="kicker text-[0.65rem]">Biggest win</h3>
          <PlayFeed v-if="g.best" :plays="[g.best]" />
          <p v-else class="text-sm text-muted">None yet. Somebody has to be first.</p>
        </section>

        <section class="min-w-0 space-y-3">
          <h3 class="kicker text-[0.65rem]">Latest draws the cats were in</h3>
          <p v-if="!g.draws.length" class="text-sm text-muted">None yet.</p>
          <TransitionGroup
            v-else-if="g.game === 'roulette'"
            tag="ol"
            name="draw"
            class="grid grid-cols-[repeat(auto-fill,minmax(2.5rem,1fr))] gap-x-1.5 gap-y-3"
          >
            <li v-for="d in g.draws" :key="`${d.period}:${d.number}`" class="text-center" :title="tale(g.game, d)">
              <AppBall :n="d.number" class="mx-auto max-w-9 text-sm" />
              <span
                class="mt-1.5 block font-mono text-[0.65rem] tabular-nums"
                :class="d.won > d.staked ? 'text-secondary' : 'text-muted'"
                aria-hidden="true"
              >
                {{ signed(d.won - d.staked) }}
              </span>
              <span class="sr-only">{{ tale(g.game, d) }}</span>
            </li>
          </TransitionGroup>
          <table v-else class="w-full text-start font-mono text-xs tabular-nums">
            <thead>
              <tr class="text-muted *:pb-2 *:font-normal *:not-first:ps-3">
                <th scope="col" class="text-start">Draw</th>
                <th scope="col" class="text-end">Number</th>
                <th scope="col" class="text-end">Cats</th>
                <th scope="col" class="text-end">Staked</th>
                <th scope="col" class="text-end">Won</th>
              </tr>
            </thead>
            <tbody class="text-toned">
              <tr v-for="d in g.draws.slice(0, 6)" :key="`${d.period}:${d.number}`" class="*:py-1.5 *:not-first:ps-3">
                <th scope="row" class="text-start font-normal whitespace-nowrap">{{ roundName(g.game, d.period) }}</th>
                <td class="text-end">{{ num(d.number) }}</td>
                <td class="text-end">{{ num(d.cats) }}</td>
                <td class="text-end">{{ compact(d.staked) }}</td>
                <td class="text-end" :class="{ 'text-secondary': d.won }">{{ compact(d.won) }}</td>
              </tr>
            </tbody>
          </table>
        </section>
      </UiSurface>
    </template>
  </UContainer>
</template>

<style scoped>
/* A new ball drops into the row, and the others make room. */
.draw-enter-active,
.draw-move {
  transition:
    opacity 0.3s,
    transform 0.6s var(--ease-spring);
}

.draw-enter-from {
  opacity: 0;
  transform: translateY(-1.5rem);
}
</style>
