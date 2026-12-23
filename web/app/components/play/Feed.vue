<script setup lang="ts">
import type { Play } from '~/utils/api';

/** Plays, newest first, exactly those given: a new one slides in at the top. `hide-cat` is for a single cat's own list. */
const props = defineProps<{ plays: Play[]; hideCat?: boolean }>();

const now = ref(Date.now() / 1000);
let clock: ReturnType<typeof setInterval>;
onMounted(() => (clock = setInterval(() => (now.value = Date.now() / 1000), 15_000)));
onBeforeUnmount(() => clearInterval(clock));
</script>

<template>
  <p v-if="!props.plays.length" class="grid gap-3 rounded-2xl px-6 py-12 text-center shadow-(--neu-in-sm)">
    <UIcon name="i-lucide-paw-print" class="mx-auto size-6 text-dimmed" />
    <span class="text-sm text-muted">“Nothing yet. I bet with my eyes closed, and they are still closed.”</span>
  </p>
  <TransitionGroup v-else tag="ol" name="play" class="space-y-2">
    <PlayRow v-for="play in props.plays" :key="play.id" :play="play" :now="now" :hide-cat="props.hideCat" />
  </TransitionGroup>
</template>

<style scoped>
.play-enter-active,
.play-move {
  transition:
    transform 0.6s var(--ease-out-expo),
    opacity 0.4s;
}

.play-enter-from {
  opacity: 0;
  transform: translateX(-2rem);
}
</style>
