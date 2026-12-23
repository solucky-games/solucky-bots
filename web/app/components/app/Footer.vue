<script setup lang="ts">
import type { Farm } from '~/utils/api';

const { data: farm } = useFetch<Farm>('/api/farm', { key: 'farm', dedupe: 'defer' });
</script>

<template>
  <UFooter class="mt-16">
    <template #left>
      <p class="text-center text-sm text-pretty text-muted lg:text-start">
        18+. Play money on Solana devnet. The house always has the edge.
      </p>
    </template>
    <template #right>
      <nav aria-label="Elsewhere" class="flex items-center gap-1">
        <UButton
          label="The casino"
          :to="farm?.casino ?? 'https://solucky.me'"
          target="_blank"
          icon="i-lucide-dice-5"
          color="neutral"
          variant="ghost"
        />
        <UButton
          label="Source"
          to="https://github.com/solucky-games/solucky-bots"
          target="_blank"
          icon="i-lucide-code-xml"
          color="neutral"
          variant="ghost"
        />
      </nav>
      <UColorModeButton />
    </template>
  </UFooter>
</template>
