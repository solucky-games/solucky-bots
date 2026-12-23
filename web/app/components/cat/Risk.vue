<script setup lang="ts">
import type { Risk } from '~/utils/api';

/** How boldly a cat plays, in a word. */
const props = defineProps<{ risk: Risk }>();
const info = computed(() => RISK_INFO[props.risk]);
</script>

<template>
  <span
    class="inline-flex items-center gap-1.5 rounded-lg px-2 py-1 text-xs whitespace-nowrap text-toned shadow-(--neu-in-sm)"
  >
    <UIcon :name="info.icon" class="size-3.5" :style="{ color: `var(--ui-${info.color})` }" />
    {{ info.name }}
  </span>
</template>
