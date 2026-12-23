<script setup lang="ts">
/** Something could not be loaded: what the farm said, and another try. */
const props = defineProps<{ error: unknown }>();
defineEmits<{ retry: [] }>();
</script>

<template>
  <div role="alert" class="flex flex-wrap items-center justify-center gap-4 rounded-2xl p-6 shadow-(--neu-in-sm)">
    <UIcon name="i-lucide-cloud-off" class="size-6 text-warning" />
    <p class="text-toned">{{ apiError(props.error) }}</p>
    <UButton label="Try again" icon="i-lucide-rotate-ccw" color="neutral" variant="outline" @click="$emit('retry')" />
  </div>
</template>
