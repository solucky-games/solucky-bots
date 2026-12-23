<script setup lang="ts">
import type { CatPage, Farm, History, Play, Range } from '~/utils/api';

/** A cat's own page: the cat, its numbers, its chips over time, how it plays, and every play. */
definePageMeta({ validate: ({ params }) => /^\d+$/.test(String(params.id)) });

const RANGES = [
  { value: '24h', label: '24 hours' },
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
  { value: 'all', label: 'All time' },
] as const satisfies { value: Range; label: string }[];
/** How many plays each page of the history has. */
const PAGE = 20;

const route = useRoute();
const router = useRouter();
const toast = useToast();
const id = Number(route.params.id);

const { data: farm } = useFetch<Farm>('/api/farm', { key: 'farm' });
const { data: cat, error, refresh } = useFetch<CatPage>(`/api/cats/${id}`);
// A cat that is not there gets the lost poster.
watch(error, (problem) => {
  if (problem?.status === 404) showError({ status: 404, statusText: 'No such cat', fatal: true });
});
useSeoMeta({
  title: () => (cat.value ? `${cat.value.name} · Solucky Cats` : 'A cat · Solucky Cats'),
  description: () => cat.value?.about,
});

const range = computed<Range>({
  get: () => RANGES.find(({ value }) => value === route.query.range)?.value ?? 'all',
  set: (value) =>
    void router.replace({ query: { ...route.query, range: value === 'all' ? undefined : value }, hash: route.hash }),
});
// One key for every range: the last line stays in place until the next one is here.
const {
  data: history,
  error: historyError,
  status: historyStatus,
  refresh: refreshHistory,
} = useFetch<History>(`/api/cats/${id}/history`, { key: `history-${id}`, query: { range } });

const {
  data: plays,
  error: playsError,
  refresh: refreshPlays,
} = useFetch<Play[]>('/api/plays', { query: { cat: id, limit: PAGE } });
const more = ref(true);
watch(plays, (list) => list && list.length < PAGE && (more.value = false), { once: true });
const loadingMore = ref(false);
async function loadMore() {
  const last = plays.value?.at(-1);
  if (!last) return;
  loadingMore.value = true;
  try {
    const older = await $fetch<Play[]>('/api/plays', { query: { cat: id, before: last.id, limit: PAGE } });
    plays.value = [...plays.value!, ...older];
    more.value = older.length === PAGE;
  } catch (problem) {
    toast.add({ title: apiError(problem), color: 'warning', icon: 'i-lucide-cloud-off' });
  } finally {
    loadingMore.value = false;
  }
}

// What it does as it happens: its plays, its chips, and a face for each win or loss.
const flash = ref<Mood | null>(null);
let unflash: ReturnType<typeof setTimeout> | undefined;
let reread: ReturnType<typeof setTimeout> | undefined;
useLive((event) => {
  if (event.type === 'cat' && event.cat.id === id && cat.value) cat.value = { ...cat.value, ...event.cat };
  if (event.type !== 'play' || event.play.cat.id !== id) return;
  const play = event.play;
  const known = plays.value?.find((row) => row.id === play.id);
  if (known) plays.value = plays.value!.map((row) => (row === known ? play : row));
  else if (play.id > (plays.value?.[0]?.id ?? 0)) plays.value = [play, ...(plays.value ?? [])];
  if ((play.status !== 'won' && play.status !== 'lost') || known?.status === play.status) return;
  flash.value = play.status === 'won' ? 'happy' : 'sad';
  clearTimeout(unflash);
  unflash = setTimeout(() => (flash.value = null), 4_000);
  // The chart catches up once things calm down, not at every play.
  clearTimeout(reread);
  reread = setTimeout(() => refreshHistory(), 10_000);
});
onBeforeUnmount(() => {
  clearTimeout(unflash);
  clearTimeout(reread);
});
const mood = computed<Mood>(() => flash.value ?? (cat.value ? moodOf(cat.value) : 'idle'));

const { address } = useWallet();
const { signedIn } = useSession();
// The server knows it from the session; a different wallet connected since means signed out here.
const owner = computed(() => !!cat.value?.mine && (!address.value || signedIn.value));

const numbers = computed(() => {
  const c = cat.value!;
  const profit = c.won - c.staked;
  return [
    { label: 'Chips', value: num(c.chips) },
    { label: 'Profit', value: signed(profit) },
    { label: 'Return', value: c.staked ? signedPercent(returnOf(c)) : '—' },
    { label: 'Plays', value: num(c.plays) },
    { label: 'Plays won', value: c.plays ? `${Math.round((100 * c.wins) / c.plays)}%` : '—' },
    { label: 'Best win', value: c.best ? num(c.best) : '—' },
  ];
});

const now = ref(Date.now() / 1000);
let clock: ReturnType<typeof setInterval>;
onMounted(() => (clock = setInterval(() => (now.value = Date.now() / 1000), 30_000)));
onBeforeUnmount(() => clearInterval(clock));

async function copy() {
  try {
    await navigator.clipboard.writeText(cat.value!.address);
    toast.add({ title: 'Address copied', icon: 'i-lucide-check', color: 'success', duration: 2_000 });
  } catch {
    toast.add({ title: 'Your browser did not let us copy it', description: cat.value!.address, color: 'warning' });
  }
}
</script>

<template>
  <UContainer class="space-y-8 py-8 sm:py-12">
    <AppProblem v-if="error && error.status !== 404" :error="error" @retry="refresh()" />
    <div
      v-else-if="!cat"
      class="grid gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]"
      role="status"
      aria-label="Loading the cat"
    >
      <USkeleton class="h-96 rounded-2xl" />
      <div class="space-y-4">
        <USkeleton class="h-12 w-2/3 rounded-xl" />
        <USkeleton class="h-24 rounded-xl" />
        <USkeleton class="h-32 rounded-2xl" />
      </div>
    </div>

    <template v-else>
      <div class="grid gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
        <UiSurface hero class="rise h-80 sm:h-96 lg:h-auto lg:min-h-[28rem]">
          <CatStage :cat="cat" :mood="mood" />
        </UiSurface>

        <div class="rise min-w-0 space-y-6" style="--rise: 1">
          <header class="space-y-3">
            <div class="flex flex-wrap items-center gap-2">
              <CatRisk :risk="cat.risk" />
              <span
                v-if="rarity(cat.seed)"
                class="kicker rounded-lg px-2 py-1 text-[0.6rem] text-secondary shadow-(--neu-in-sm)"
              >
                {{ rarity(cat.seed) }}
              </span>
            </div>
            <h1 class="text-4xl font-light tracking-tight break-words text-highlighted sm:text-5xl">{{ cat.name }}</h1>
            <p class="flex flex-wrap items-center gap-x-4 gap-y-1">
              <CatStatus :cat="cat" />
              <span v-if="cat.nextPlayAt && cat.status === 'playing'" class="text-xs text-muted">
                Plays next {{ until(cat.nextPlayAt, now) }}
              </span>
            </p>
            <p class="text-pretty text-toned">{{ cat.about }}</p>
          </header>

          <dl class="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[auto_minmax(0,1fr)]">
            <dt class="text-muted">Owner</dt>
            <dd class="min-w-0 max-sm:-mt-2">
              <NuxtLink
                :to="`/owners/${cat.owner}`"
                class="rounded-sm text-highlighted outline-primary hover:text-primary focus-visible:outline-2"
              >
                {{ cat.house ? 'The farm: a house cat' : cat.mine ? 'You' : shortAddress(cat.owner) }}
              </NuxtLink>
            </dd>
            <dt class="text-muted">Its wallet</dt>
            <dd class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 max-sm:-mt-2">
              <span class="font-mono text-highlighted">{{ shortAddress(cat.address) }}</span>
              <UButton
                icon="i-lucide-copy"
                color="neutral"
                variant="ghost"
                size="xs"
                aria-label="Copy its address"
                @click="copy"
              />
              <a
                :href="explorer('address', cat.address, farm?.cluster)"
                target="_blank"
                rel="noopener"
                class="inline-flex items-center gap-1 rounded-sm text-muted outline-primary hover:text-highlighted focus-visible:outline-2"
              >
                Explorer<UIcon name="i-lucide-external-link" class="size-3.5" />
              </a>
              <a
                v-if="farm?.casino"
                :href="`${farm.casino}/${cat.address}`"
                target="_blank"
                rel="noopener"
                class="inline-flex items-center gap-1 rounded-sm text-muted outline-primary hover:text-highlighted focus-visible:outline-2"
              >
                At the casino<UIcon name="i-lucide-external-link" class="size-3.5" />
              </a>
            </dd>
            <template v-if="cat.parent">
              <dt class="text-muted">Copied from</dt>
              <dd class="max-sm:-mt-2">
                <NuxtLink
                  :to="`/cats/${cat.parent.id}`"
                  class="inline-flex items-center gap-2 rounded-sm text-highlighted outline-primary hover:text-primary focus-visible:outline-2"
                >
                  <CatPortrait :cat="cat.parent" :size="28" />{{ cat.parent.name }}
                </NuxtLink>
              </dd>
            </template>
          </dl>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <UButton
              :to="{ path: '/new', query: { copy: cat.id } }"
              label="Copy this cat"
              icon="i-lucide-copy"
              size="lg"
              class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
            />
            <span class="text-sm text-muted">
              {{
                cat.copies
                  ? `${num(cat.copies)} ${cat.copies === 1 ? 'cat plays' : 'cats play'} like it`
                  : 'Nobody copied it yet'
              }}
            </span>
          </div>

          <UiSurface as="dl" class="grid grid-cols-3 gap-x-2 gap-y-5 p-5" aria-label="Its numbers">
            <UiStat v-for="item in numbers" :key="item.label" v-bind="item" />
          </UiSurface>
        </div>
      </div>

      <CatControls v-if="owner" :cat="cat" @update="cat = $event" />

      <UiSurface class="space-y-6 p-5 sm:p-7" aria-labelledby="chips">
        <div class="flex flex-wrap items-center justify-between gap-4">
          <h2 id="chips" class="text-2xl font-light tracking-tight text-highlighted">Its chips</h2>
          <AppChoice v-model="range" legend="Since" hide-legend :items="RANGES" />
        </div>
        <AppProblem v-if="historyError" :error="historyError" @retry="refreshHistory()" />
        <USkeleton v-else-if="!history" class="h-80 rounded-2xl" />
        <div v-else class="transition-opacity" :class="{ 'opacity-60': historyStatus === 'pending' }">
          <ChartTime :history="history" :put="cat.put" />
        </div>
      </UiSurface>

      <div class="grid items-start gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
        <UiSurface class="space-y-5 p-5 sm:p-7" aria-labelledby="rules">
          <h2 id="rules" class="text-2xl font-light tracking-tight text-highlighted">How it plays</h2>
          <StrategyList :strategy="cat.strategy" />
        </UiSurface>

        <section class="min-w-0 space-y-4" aria-labelledby="plays">
          <h2 id="plays" class="text-2xl font-light tracking-tight text-highlighted">Its plays</h2>
          <AppProblem v-if="playsError" :error="playsError" @retry="refreshPlays()" />
          <div v-else-if="!plays" class="space-y-2" role="status" aria-label="Loading its plays">
            <USkeleton v-for="i in 5" :key="i" class="h-14 rounded-2xl" />
          </div>
          <template v-else>
            <PlayFeed :plays="plays" hide-cat />
            <UButton
              v-if="more && plays.length"
              label="Load more"
              icon="i-lucide-chevron-down"
              :loading="loadingMore"
              color="neutral"
              variant="outline"
              class="mx-auto flex"
              @click="loadMore"
            />
          </template>
        </section>
      </div>
    </template>
  </UContainer>
</template>
