<script setup lang="ts">
/** The small label above a section's title: a lit dot and the section's name. */
const props = defineProps<{ label: string }>();
</script>

<template>
  <span class="kicker inline-flex items-center gap-2.5 rounded-lg px-3.5 py-1.5 shadow-(--neu-in-sm)">
    <span class="led-dot text-tertiary" aria-hidden="true" />
    {{ props.label }}
  </span>
</template>
