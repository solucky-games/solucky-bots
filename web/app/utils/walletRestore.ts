import type { WalletState } from '@solana/kit-plugin-wallet';

/** Where kit-plugin-wallet keeps the last connected wallet, as `name:address`. */
export const WALLET_STORAGE_KEY = 'solucky-cats:wallet';

type Connection = NonNullable<WalletState['connected']>;

/** One wallet's account, as `name:address`, the way the storage key saves it. */
export function connectionKey(connection: Connection): string {
  return `${connection.wallet.name}:${connection.account.address}`;
}

/** The connection the page shows: none while it is the one the player dropped (`dropped`, a `connectionKey`). */
export function visibleConnection(snapshot: WalletState | null, dropped: string | null): Connection | null {
  const connection = snapshot?.connected ?? null;
  return connection && connectionKey(connection) !== dropped ? connection : null;
}
