<script setup lang="ts">
/** The site's four pages: a row in the header or, with `dock`, the bar at a phone's bottom edge. */
const props = defineProps<{ dock?: boolean }>();

const LINKS = [
  { to: '/', label: 'Farm', icon: 'i-lucide-paw-print' },
  { to: '/market', label: 'Market', icon: 'i-lucide-trophy' },
  { to: '/games', label: 'Games', icon: 'i-lucide-dices' },
  { to: '/new', label: 'Create', icon: 'i-lucide-wand-sparkles' },
];
</script>

<template>
  <nav aria-label="Pages">
    <ul :class="props.dock ? 'grid grid-cols-4 gap-1 rounded-2xl p-1 shadow-(--neu-in-sm)' : 'flex gap-1'">
      <li v-for="link in LINKS" :key="link.to">
        <NuxtLink
          v-slot="{ isExactActive }"
          :to="link.to"
          class="relative flex items-center rounded-xl text-toned transition-colors outline-primary hover:text-highlighted focus-visible:outline-2 aria-[current=page]:text-highlighted"
          :class="props.dock ? 'flex-col gap-0.5 py-1.5 text-[0.7rem]' : 'gap-2 px-3 py-1.5 text-sm'"
        >
          <!-- It glides from one page's link to the next on a page change (main.css). -->
          <span
            v-if="isExactActive"
            class="absolute inset-0 rounded-[inherit] bg-default shadow-(--neu-xs)"
            style="view-transition-name: nav-pill"
            aria-hidden="true"
          />
          <UIcon
            :name="link.icon"
            class="relative"
            :class="[props.dock ? 'size-5' : 'size-4', { 'text-primary': isExactActive }]"
          />
          <span class="relative font-medium">{{ link.label }}</span>
        </NuxtLink>
      </li>
    </ul>
  </nav>
</template>
