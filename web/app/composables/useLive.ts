import type { LiveEvent } from '~/utils/api';

const handlers = new Set<(event: LiveEvent) => void>();
const online = ref(false);
/** The server turned the feed down (it answers 429 to a visitor with too many tabs open): the browser does not try again. */
const refused = ref(false);
let source: EventSource | undefined;

/**
 * What happens on the farm, as it happens: `handler` gets every play, cat and
 * draw while the component is on the page. The whole tab shares one
 * connection, which the browser reopens by itself when it drops.
 */
export function useLive(handler?: (event: LiveEvent) => void) {
  if (handler) {
    onMounted(() => {
      handlers.add(handler);
      if (source) return;
      source = new EventSource('/api/live');
      source.onopen = () => {
        online.value = true;
        refused.value = false;
      };
      source.onerror = () => {
        online.value = false;
        refused.value = source?.readyState === EventSource.CLOSED;
      };
      source.onmessage = ({ data }) => {
        const event = JSON.parse(data) as LiveEvent;
        for (const handle of handlers) handle(event);
      };
    });
    onBeforeUnmount(() => {
      handlers.delete(handler);
      if (handlers.size) return;
      source?.close();
      source = undefined;
      online.value = refused.value = false;
    });
  }
  return { online: readonly(online), refused: readonly(refused) };
}
