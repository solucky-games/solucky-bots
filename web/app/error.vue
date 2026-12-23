<script setup lang="ts">
import type { NuxtError } from '#app';

import type { CatTag } from '~/utils/api';

/** A page that is not there, or one that broke: a poster on a wall, for a cat nobody can find. */
const props = defineProps<{ error: NuxtError }>();

const lost = computed(() => props.error.status === 404);
useSeoMeta({ title: () => `${lost.value ? 'Lost page' : 'Something broke'} · Solucky Cats`, robots: 'noindex' });

const cat: CatTag = { id: 0, name: 'Nobody', seed: crypto.getRandomValues(new Uint32Array(1))[0]!, risk: 'alley' };
const path = useRequestURL().pathname;
</script>

<template>
  <UApp>
    <NuxtLayout>
      <UContainer class="flex flex-col items-center gap-10 py-12 text-center sm:py-16">
        <div class="poster rise relative w-72 rounded-xl px-6 pt-10 pb-6 shadow-(--neu-lg)" data-cat>
          <i class="absolute top-3 left-1/2 size-4 -translate-x-1/2 rounded-full bg-primary shadow-(--neu-sm)" aria-hidden="true" />
          <p class="text-5xl font-bold tracking-[0.12em] text-lucky">{{ lost ? 'LOST' : 'OOPS' }}</p>
          <CatPortrait :cat="cat" :size="190" mood="sad" class="mx-auto mt-3" />
          <p class="kicker mt-3 text-[0.65rem]">{{ lost ? 'Last seen at' : 'Broke something at' }}</p>
          <p class="mt-1 truncate font-mono text-sm text-highlighted">{{ path }}</p>
          <p class="mt-3 text-sm text-muted">Answers to “{{ props.error.status }}”, or to tuna.</p>
        </div>

        <div class="rise max-w-lg space-y-3" style="--rise: 1">
          <h1 class="text-4xl font-light tracking-tight text-highlighted sm:text-5xl">
            {{ lost ? 'This page ran away' : 'The cat sat on something' }}
          </h1>
          <p class="text-pretty text-muted">
            {{
              lost
                ? 'We looked under the couch and behind the roulette. It will come back when it is hungry.'
                : 'It was important, whatever it was. Give it a moment, then try again.'
            }}
          </p>
        </div>

        <div class="rise flex flex-wrap justify-center gap-3" style="--rise: 2">
          <UButton
            to="/"
            label="Back to the farm"
            icon="i-lucide-paw-print"
            size="xl"
            class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
          />
          <UButton
            v-if="!lost"
            label="Try again"
            icon="i-lucide-rotate-ccw"
            size="xl"
            color="neutral"
            variant="outline"
            @click="reloadNuxtApp()"
          />
        </div>
      </UContainer>
    </NuxtLayout>
  </UApp>
</template>

<style scoped>
.poster {
  background: var(--ui-bg);
  rotate: -3deg;
}
</style>
