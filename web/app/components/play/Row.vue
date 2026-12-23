<script setup lang="ts">
import type { Farm, Play } from '~/utils/api';

/**
 * A play in two lines: who played and on what, then how it went and when.
 * `now` (Unix seconds) comes from the list, so that its rows age together.
 */
const props = defineProps<{ play: Play; now: number; hideCat?: boolean }>();

const { data: farm } = useNuxtData<Farm>('farm');

const game = computed(() => GAME_INFO[props.play.game]);
const settled = computed(() => props.play.status === 'won' || props.play.status === 'lost');
const waiting = computed(() => {
  if (props.play.status === 'failed') return 'Not placed';
  if (props.play.status === 'sending') return 'Sending';
  return props.play.game === 'roulette' ? 'Spinning' : 'Awaiting the draw';
});
</script>

<template>
  <li class="flex items-center gap-3 rounded-2xl bg-default py-2 ps-2.5 pe-3 shadow-(--neu-in-sm)" data-cat>
    <span v-if="props.hideCat" class="grid size-9 shrink-0 place-items-center rounded-xl shadow-(--neu-xs)">
      <UIcon :name="game.icon" class="size-4 text-toned" />
    </span>
    <CatPortrait v-else :cat="props.play.cat" :size="40" />

    <div class="min-w-0 flex-1">
      <p v-if="props.hideCat" class="truncate text-sm font-medium text-highlighted">{{ game.name }}</p>
      <NuxtLink
        v-else
        :to="`/cats/${props.play.cat.id}`"
        class="block truncate rounded-sm text-sm font-medium text-highlighted outline-primary hover:text-primary focus-visible:outline-2"
      >
        {{ props.play.cat.name }}
      </NuxtLink>
      <p class="mt-0.5 flex items-center gap-1.5 text-xs text-muted" :title="props.play.bet">
        <template v-if="!props.hideCat">
          <UIcon :name="game.icon" class="size-3.5 shrink-0" />
          <span class="sr-only">{{ game.name }}:</span>
        </template>
        <span class="truncate">{{ num(props.play.stake) }} chips on {{ props.play.bet }}</span>
      </p>
    </div>

    <div class="shrink-0 text-end">
      <p class="flex h-7 items-center justify-end">
        <Transition name="land" mode="out-in">
          <span v-if="!settled" class="flex items-center gap-2 text-xs text-toned">
            <i v-if="waiting === 'Spinning'" class="wheel" aria-hidden="true" />
            <i
              v-else-if="props.play.status !== 'failed'"
              class="led-dot animate-breathe text-secondary"
              aria-hidden="true"
            />
            {{ waiting }}
          </span>
          <span v-else class="flex items-center gap-2 font-mono tabular-nums">
            <template v-if="props.play.drawn >= 0">
              <span class="sr-only">Drew</span>
              <span v-if="props.play.game === 'roulette'" class="w-7 text-xs"><AppBall :n="props.play.drawn" /></span>
              <span v-else class="rounded-md px-1.5 py-0.5 text-[0.7rem] text-toned shadow-(--neu-xs)">
                {{ num(props.play.drawn) }}
              </span>
            </template>
            <span class="sr-only">{{ props.play.status }}</span>
            <span class="text-sm" :class="props.play.status === 'won' ? 'font-semibold text-secondary' : 'text-muted'">
              {{ signed(props.play.status === 'won' ? props.play.payout : props.play.payout - props.play.stake) }}
            </span>
          </span>
        </Transition>
      </p>
      <p class="text-xs text-muted">
        <a
          v-if="props.play.signature"
          :href="explorer('tx', props.play.signature, farm?.cluster)"
          target="_blank"
          rel="noopener"
          class="inline-flex items-center gap-1 rounded-sm py-0.5 outline-primary hover:text-highlighted focus-visible:outline-2"
        >
          {{ ago(props.play.settledAt || props.play.at, props.now) }}
          <UIcon name="i-lucide-external-link" class="size-3" />
          <span class="sr-only">, see the transaction</span>
        </a>
        <template v-else>{{ ago(props.play.at, props.now) }}</template>
      </p>
    </div>
  </li>
</template>

<style scoped>
/* The casino's wheel, small: red, black and one green pocket, behind an ivory rim. */
.wheel {
  --red: oklch(50% 0.19 25);
  --black: oklch(23% 0.012 265);
  width: 1.25rem;
  height: 1.25rem;
  border-radius: 9999px;
  background:
    radial-gradient(var(--ui-bg) 32%, transparent 36%),
    conic-gradient(oklch(52% 0.13 155) 30deg, transparent 0),
    repeating-conic-gradient(var(--red) 0 30deg, var(--black) 0 60deg);
  outline: 1px solid oklch(96% 0.02 90 / 0.4);
  animation: spin 1.1s linear infinite;
}

@keyframes spin {
  to {
    rotate: 1turn;
  }
}

/* The ball drops into its pocket. */
.land-enter-active {
  transition:
    opacity 0.2s,
    scale 0.45s var(--ease-spring);
}

.land-enter-from {
  opacity: 0;
  scale: 0.4;
}
</style>
