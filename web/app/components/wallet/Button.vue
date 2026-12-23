<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';

import { LazyWalletConnect } from '#components';

/** Connects a wallet; once connected, its address and what goes with it. */
const { connected, address, ready, status, disconnect } = useWallet();
const { signedIn, signOut } = useSession();
const overlay = useOverlay();
const copy = useCopy();

const waiting = computed(() => !ready.value || status.value === 'connecting');

const items = computed<DropdownMenuItem[][]>(() => [
  [
    {
      label: connected.value?.wallet.name,
      description: signedIn.value ? 'Signed in' : 'Connected. You sign in when you make a cat.',
      type: 'label',
    },
    { label: address.value!, icon: 'i-lucide-copy', slot: 'address', onSelect: () => copy(address.value!) },
  ],
  [{ label: 'My cats', icon: 'i-lucide-cat', to: `/owners/${address.value}` }],
  [
    ...(signedIn.value ? [{ label: 'Sign out', icon: 'i-lucide-log-out', onSelect: signOut }] : []),
    {
      label: 'Disconnect',
      icon: 'i-lucide-unplug',
      onSelect: () => {
        if (signedIn.value) void signOut();
        void disconnect();
      },
    },
  ],
]);
</script>

<template>
  <UDropdownMenu
    v-if="connected && address"
    :items="items"
    :content="{ align: 'end', sideOffset: 10 }"
    :ui="{ content: 'w-[min(100vw-2rem,22rem)]', itemDescription: 'text-xs font-normal whitespace-normal' }"
  >
    <UButton
      color="neutral"
      variant="outline"
      trailing-icon="i-lucide-chevron-down"
      :aria-label="`Your wallet, ${address}`"
    >
      <img :src="connected.wallet.icon" alt="" class="size-5 rounded" />
      <span class="font-mono">{{ shortAddress(address) }}</span>
    </UButton>
    <template #address-label>
      <span class="font-mono text-[0.7rem]">{{ address }}</span>
      <span class="sr-only">, copy</span>
    </template>
  </UDropdownMenu>

  <!-- Never disabled: a wallet that hangs while connecting must not lock the visitor out. -->
  <UButton
    v-else
    :icon="waiting ? 'i-lucide-loader-circle' : 'i-lucide-wallet'"
    :ui="{ leadingIcon: waiting ? 'animate-spin' : '' }"
    class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-90 active:shadow-(--neu-in-sm)"
    aria-label="Connect wallet"
    @click="overlay.create(LazyWalletConnect, { destroyOnClose: true }).open()"
  >
    Connect<span class="max-sm:hidden">wallet</span>
  </UButton>
</template>
