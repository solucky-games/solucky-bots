<script setup lang="ts">
/**
 * A panel of the play page in soft relief: the page itself, raised out of it.
 * The `hero` panel stands a little higher, so the eye lands on it first.
 */
const props = withDefaults(
  defineProps<{
    as?: string;
    /** A higher panel, for the one the eye should land on. */
    hero?: boolean;
  }>(),
  { as: 'section', hero: false },
);
</script>

<template>
  <component
    :is="props.as"
    class="relative rounded-2xl bg-default"
    :class="props.hero ? 'rim-lucky shadow-(--neu-hero)' : 'shadow-(--neu)'"
  >
    <slot />
  </component>
</template>
