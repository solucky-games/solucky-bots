<script setup lang="ts">
/** The skip link moves the focus without touching the address: the router would take `#main` for a page. */
function skip(event: MouseEvent) {
  event.preventDefault();
  document.getElementById('main')?.focus();
}
</script>

<template>
  <div class="flex min-h-dvh flex-col pb-(--app-dock)">
    <NuxtRouteAnnouncer />
    <a
      href="#main"
      class="sr-only focus:not-sr-only focus:fixed focus:start-3 focus:top-3 focus:z-[100] focus:rounded-xl focus:bg-default focus:px-4 focus:py-2 focus:text-sm focus:font-semibold focus:text-highlighted focus:shadow-(--neu) focus:outline-2 focus:outline-primary"
      @click="skip"
    >
      Skip to the page
    </a>
    <AppHeader />
    <UMain id="main" tabindex="-1" class="flex-1 outline-none"><slot /></UMain>
    <AppFooter />
    <div
      class="fixed inset-x-0 bottom-0 z-40 h-(--app-dock) bg-default/80 px-3 pt-2 backdrop-blur-xl md:hidden"
      data-dock
    >
      <AppNav dock class="mx-auto max-w-md" />
    </div>
  </div>
</template>

<style>
/* The dock's height, the home indicator's inset included: what floats at the bottom edge starts above it. */
:root {
  --app-dock: calc(4.75rem + env(safe-area-inset-bottom));
}

@media (min-width: 48rem) {
  :root {
    --app-dock: 0px;
  }
}

/* The toasts. */
[data-slot='viewport'][data-expanded] {
  bottom: calc(1rem + var(--app-dock));
}
</style>
