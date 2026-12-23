import type { Session } from '~/utils/api';

const session = ref<Session | null>(null);
let loading: Promise<void> | undefined;

/**
 * Who is signed in: the server keeps it in a cookie the page cannot read. The
 * wallet signs one text to start it, and no transaction.
 */
export function useSession() {
  const { address, signMessage } = useWallet();

  async function refresh() {
    session.value = await $fetch<Session | null>('/api/session').catch(() => null);
  }
  loading ??= refresh();

  async function signIn(): Promise<Session> {
    const owner = address.value;
    if (!owner) throw new Error('Connect a wallet first.');
    await loading;
    if (session.value?.address === owner) return session.value;
    const { message } = await $fetch<{ message: string }>('/api/session/nonce', {
      method: 'POST',
      body: { address: owner },
    });
    const signature = btoa(String.fromCharCode(...(await signMessage(new TextEncoder().encode(message)))));
    session.value = await $fetch<Session>('/api/session', { method: 'POST', body: { address: owner, signature } });
    return session.value;
  }

  async function signOut() {
    session.value = null;
    await $fetch('/api/session', { method: 'DELETE' }).catch(() => null);
  }

  return {
    session: readonly(session),
    /** The connected wallet is the one signed in. */
    signedIn: computed(() => !!session.value && session.value.address === address.value),
    signIn,
    signOut,
    refresh,
  };
}
