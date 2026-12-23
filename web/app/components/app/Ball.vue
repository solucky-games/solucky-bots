<script setup lang="ts">
/** A roulette number in its pocket's color, as on the casino's wheel: 0 is green, odd numbers red, even ones black. */
const props = defineProps<{ n: number }>();
const pocket = computed(() => (props.n === 0 ? 'green' : props.n % 2 ? 'red' : 'black'));
</script>

<template>
  <span class="ball" :class="pocket">{{ props.n }}</span>
</template>

<style scoped>
.ball {
  display: grid;
  place-items: center;
  width: 100%;
  aspect-ratio: 1;
  border-radius: 9999px;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  color: oklch(96% 0.02 90);
  box-shadow: var(--neu-xs);
}

.red {
  background: oklch(50% 0.19 25);
}

/* Black on a dark page: an ivory edge keeps it seen. */
.black {
  background: oklch(23% 0.012 265);
  outline: 1px solid oklch(96% 0.02 90 / 0.3);
  outline-offset: -1px;
}

.green {
  background: oklch(48% 0.13 155);
}
</style>
