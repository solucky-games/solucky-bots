import { createClient } from '@solana/kit';
import { isWalletWarmingUp, walletWithoutSigner, type WalletState } from '@solana/kit-plugin-wallet';

/** Where kit-plugin-wallet keeps the last connected wallet, as `name:address`. */
const WALLET_STORAGE_KEY = 'solucky-cats:wallet';

/**
 * The browser's Solana wallet, only to know who is visiting and to sign the
 * sign-in text: the site never asks for a transaction, so it needs no RPC.
 */
const client = createClient().use(walletWithoutSigner({ chain: 'solana:devnet', storageKey: WALLET_STORAGE_KEY }));
const state = shallowRef<WalletState>(client.wallet.getState());
client.wallet.subscribe(() => (state.value = client.wallet.getState()));

/**
 * The connection the visitor dropped but whose wallet never confirmed it: a
 * stuck extension never answers `standard:disconnect`, so the page forgets it.
 */
const dropped = ref<string | null>(null);
const DISCONNECT_TIMEOUT_MS = 3_000;

type Wallet = WalletState['wallets'][number];
type Connection = NonNullable<WalletState['connected']>;

/** One wallet's account, as `name:address`, the way the storage key saves it. */
const connectionKey = (connection: Connection) => `${connection.wallet.name}:${connection.account.address}`;

export function useWallet() {
  // None while it is the one the visitor dropped.
  const connected = computed(() => {
    const connection = state.value.connected;
    return connection && connectionKey(connection) !== dropped.value ? connection : null;
  });
  return {
    /** The wallets in this browser, the recommended one first. */
    wallets: computed(() => recommendedFirst(state.value.wallets)),
    connected,
    address: computed<string | null>(() => connected.value?.account.address ?? null),
    status: computed(() => state.value.status),
    ready: computed(() => !isWalletWarmingUp(state.value.status)),
    canSignMessage: computed(() => !!connected.value?.account.features.includes('solana:signMessage')),
    signMessage: (message: Uint8Array) => client.wallet.signMessage(message),
    connect: (wallet: Wallet) => {
      dropped.value = null;
      return client.wallet.connect(wallet);
    },
    disconnect: async () => {
      const current = client.wallet.getState().connected;
      const finished = client.wallet.disconnect().then(
        () => true,
        () => true,
      );
      const timeout = new Promise<false>((resolve) => setTimeout(() => resolve(false), DISCONNECT_TIMEOUT_MS));
      if ((await Promise.race([finished, timeout])) || !current) return;
      dropped.value = connectionKey(current);
      try {
        // Or the next visit would reconnect to it.
        localStorage.removeItem(WALLET_STORAGE_KEY);
      } catch {
        // Nothing saved to forget.
      }
    },
  };
}
