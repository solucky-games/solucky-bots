<script setup lang="ts">
import { isSolanaError, SOLANA_ERROR__WALLET__NOT_CONNECTED } from '@solana/kit';

/**
 * The wallet picker, opened with `useOverlay()`: closes with true once a
 * wallet is connected. Connecting signs nothing.
 */
const emit = defineEmits<{ close: [connected: boolean] }>();

const { wallets, address, connect } = useWallet();
watch(address, (connected) => connected && emit('close', true));

const INSTALL = recommendedFirst([
  { name: 'Phantom', to: 'https://phantom.com/download' },
  { name: 'Solflare', to: 'https://www.solflare.com/download/' },
  { name: 'Backpack', to: 'https://backpack.app/downloads' },
]);
// A phone's browser has no wallet extensions: the wallet apps open this page in their own browser instead.
const phone = isPhone(navigator);
const apps = walletAppLinks(location.href, location.origin);

// A wallet may never answer (its window fails to open, or it is stuck). Every
// choice stays clickable: the latest one supersedes the one that hangs, and
// only it reports.
const asking = ref<string | null>(null);
const problem = ref('');
let attempts = 0;

async function choose(wallet: (typeof wallets.value)[number]) {
  const attempt = ++attempts;
  asking.value = wallet.name;
  problem.value = '';
  try {
    await connect(wallet);
  } catch (error) {
    if (attempt !== attempts || (error as Error).name === 'AbortError') return;
    problem.value = isSolanaError(error, SOLANA_ERROR__WALLET__NOT_CONNECTED)
      ? `${wallet.name} did not share a Solana account. Add or select one in ${wallet.name}, then try again.`
      : `${wallet.name} did not connect. Try again, or pick another wallet.`;
  } finally {
    if (attempt === attempts) asking.value = null;
  }
}
</script>

<template>
  <UModal
    title="Connect a wallet"
    description="It only tells the farm which cats are yours. This site never asks for a transaction."
    :close="{ onClick: () => emit('close', false) }"
    :ui="{ content: 'divide-y-0', body: 'pt-0 sm:pt-0' }"
  >
    <template #body>
      <div class="space-y-4 text-sm text-muted">
        <ul v-if="wallets.length" class="space-y-2.5">
          <li v-for="wallet in wallets" :key="wallet.name">
            <UButton color="neutral" variant="outline" size="xl" block class="justify-start" @click="choose(wallet)">
              <img :src="wallet.icon" alt="" class="size-6 rounded" />
              {{ wallet.name }}
              <UIcon
                v-if="asking === wallet.name"
                name="i-lucide-loader-circle"
                class="ms-auto size-5 animate-spin text-tertiary"
              />
              <span v-else-if="wallet.name === RECOMMENDED_WALLET" class="kicker ms-auto text-[0.6rem] text-secondary">
                Recommended
              </span>
            </UButton>
          </li>
        </ul>

        <template v-else-if="phone">
          <p>Wallets are apps on a phone. Open this page in yours to connect:</p>
          <ul class="space-y-2.5">
            <li v-for="app in apps" :key="app.name">
              <UButton
                :to="app.to"
                color="neutral"
                variant="outline"
                size="xl"
                block
                icon="i-lucide-smartphone"
                class="justify-start"
              >
                Open in {{ app.name }}
                <span v-if="app.name === RECOMMENDED_WALLET" class="kicker ms-auto text-[0.6rem] text-secondary">
                  Recommended
                </span>
              </UButton>
            </li>
          </ul>
        </template>

        <p v-else>There is no Solana wallet in this browser yet. Install one, then reload this page:</p>

        <template v-if="!wallets.length">
          <p v-if="phone">No wallet app yet? Install one first:</p>
          <ul class="flex flex-wrap gap-2.5">
            <li v-for="wallet in INSTALL" :key="wallet.name">
              <UButton
                :label="wallet.name"
                :to="wallet.to"
                target="_blank"
                color="neutral"
                variant="outline"
                trailing-icon="i-lucide-external-link"
              />
            </li>
          </ul>
        </template>

        <p v-if="asking" role="status">
          Look for {{ asking }}’s window. If nothing shows up, pick it again or try another wallet.
        </p>
        <p v-if="problem" role="alert" class="flex gap-2 text-toned">
          <UIcon name="i-lucide-triangle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
          {{ problem }}
        </p>
      </div>
    </template>
  </UModal>
</template>
