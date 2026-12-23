<script setup lang="ts">
import type { Strategy } from '~/utils/api';
import { describe } from '~/utils/strategy';

/** A cat's settings in words. */
const props = defineProps<{ strategy: Strategy }>();
</script>

<template>
  <dl class="grid gap-x-8 gap-y-3 text-sm sm:grid-cols-[auto_minmax(0,1fr)]">
    <div v-for="row in describe(props.strategy)" :key="row.label" class="grid gap-x-8 sm:col-span-2 sm:grid-cols-subgrid">
      <dt class="flex items-center gap-2 text-muted">
        <UIcon :name="row.icon" class="size-4 shrink-0 text-tertiary" />
        {{ row.label }}
      </dt>
      <dd class="text-pretty text-highlighted max-sm:ps-6">{{ row.value }}</dd>
    </div>
  </dl>
</template>
