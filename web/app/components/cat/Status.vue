<script setup lang="ts">
import type { Cat } from '~/utils/api';

/** What a cat is up to, in words. */
const props = defineProps<{ cat: Cat }>();

const LOOKS = {
  new: { label: 'Waiting for chips', icon: 'i-lucide-hourglass', tone: 'text-secondary' },
  playing: { label: 'Playing', icon: 'i-lucide-play', tone: 'text-success' },
  paused: { label: 'Paused', icon: 'i-lucide-pause', tone: 'text-muted' },
  broke: { label: 'Napping (out of chips)', icon: 'i-lucide-bed', tone: 'text-warning' },
  retiring: { label: 'Retiring', icon: 'i-lucide-luggage', tone: 'text-muted' },
  retired: { label: 'Retired', icon: 'i-lucide-tree-palm', tone: 'text-muted' },
};

const look = computed(() => {
  const { status, restingUntil } = props.cat;
  if (status !== 'playing' || restingUntil <= Date.now() / 1000) return LOOKS[status];
  const time = new Date(restingUntil * 1000).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
  return { label: `Resting until ${time}`, icon: 'i-lucide-moon-star', tone: 'text-tertiary' };
});
</script>

<template>
  <span class="inline-flex items-center gap-1.5 text-xs" :class="look.tone">
    <span class="led-dot" :class="{ 'animate-breathe': look === LOOKS.playing }" aria-hidden="true" />
    <UIcon :name="look.icon" class="size-3.5 shrink-0" />
    {{ look.label }}
  </span>
</template>
