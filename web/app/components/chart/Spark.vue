<script setup lang="ts">
/** A line the size of a word: where the chips went. Decorative, so the numbers beside it must say it. */
const props = defineProps<{ values: number[] }>();

const points = computed(() => {
  const x = scale(0, props.values.length - 1);
  const y = scale(Math.min(...props.values), Math.max(...props.values), 92, 8);
  return props.values.map((value, i): XY => [x(i), y(value)]);
});
const end = computed(() => points.value.at(-1));
</script>

<template>
  <!-- Its size as attributes: any class of the parent's comes before them. -->
  <svg
    width="100%"
    height="40"
    viewBox="0 0 100 100"
    preserveAspectRatio="none"
    class="overflow-visible text-tertiary *:[vector-effect:non-scaling-stroke]"
    fill="none"
    stroke="currentColor"
    aria-hidden="true"
  >
    <path :d="areaPath(points)" fill="currentColor" stroke="none" opacity="0.12" />
    <path :d="stepPath(points)" stroke-width="1.5" stroke-linejoin="round" />
    <path v-if="end" :d="`M${end[0]},${end[1]}h.01`" stroke-width="5" stroke-linecap="round" />
  </svg>
</template>
