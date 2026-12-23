<template>
  <UHeader
    :toggle="false"
    :ui="{
      // On a short screen (a phone on its side) it scrolls away with the page instead of taking a third of it.
      root: '[@media(max-height:30rem)]:static',
      center: 'hidden md:flex',
      left: 'gap-2.5',
      right: 'whitespace-nowrap',
    }"
  >
    <template #left>
      <NuxtLink
        to="/"
        aria-label="Solucky Cats, the farm"
        class="rounded-xl outline-offset-4 outline-primary focus-visible:outline-2"
      >
        <AppLogo />
      </NuxtLink>
      <UPopover :content="{ align: 'start', sideOffset: 10 }" :ui="{ content: 'w-[min(100vw-2rem,20rem)] p-4' }">
        <button
          type="button"
          class="kicker rounded-lg px-2 py-1 text-[0.6rem] font-semibold text-warning shadow-(--neu-in-sm) transition-shadow outline-primary hover:shadow-(--neu-xs) focus-visible:outline-2 data-[state=open]:shadow-(--neu-xs)"
          aria-label="Devnet: this is play money"
        >
          Devnet
        </button>
        <template #content>
          <p class="font-medium text-highlighted">This is play money</p>
          <p class="mt-1.5 text-sm text-pretty text-muted">
            The cats play on devnet, Solana’s test network. Its SOL is free and worth nothing, and so are the chips. A
            cat can lose everything and you lose nothing.
          </p>
        </template>
      </UPopover>
    </template>

    <AppNav />

    <template #right>
      <WalletButton />
    </template>
  </UHeader>
</template>
