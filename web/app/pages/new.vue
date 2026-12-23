<script setup lang="ts">
import type { FetchError } from 'ofetch';

import { LazyWalletConnect } from '#components';
import type { CatPage, CatTag, Draft, Farm, NewCat, Preset, Strategy } from '~/utils/api';
import { idle } from '~/utils/strategy';

/**
 * Making a cat: first how it plays (in the visitor's own words, from a type or
 * from another cat), then its settings, its look, its name and its chips. The
 * address says where it started (`?told`, `?like=moon`, `?copy=12`), so the
 * browser's Back goes back to the choice.
 */
useSeoMeta({
  title: 'Make a cat · Solucky Cats',
  description: 'Tell a cat how to play in your own words, pick a type or copy one, and let it out on Solana devnet.',
});

const route = useRoute();
const router = useRouter();
const overlay = useOverlay();
const { address, wallets, ready: walletsReady, canSignMessage } = useWallet();
const { session, signedIn, signIn, refresh: refreshSession } = useSession();
const { data: farm } = useFetch<Farm>('/api/farm', { key: 'farm' });
const {
  data: presets,
  error: presetsError,
  refresh: refreshPresets,
} = useFetch<Preset[]>('/api/presets', { key: 'presets' });

// The visitor's own words, kept for this tab: neither an error nor a reload loses them.
const MOST = 600;
const KEPT = 'solucky-cats:words';
const words = ref('');
try {
  words.value = sessionStorage.getItem(KEPT) ?? '';
} catch {
  // A browser that keeps nothing.
}
watch(words, (text) => {
  try {
    sessionStorage.setItem(KEPT, text);
  } catch {
    // The same.
  }
});

/** What the cat suggests to say. */
const EXAMPLES = [
  'Play like my grandma: small bets, never on 13, bed by ten.',
  'Bet on red. Always red. Stop when half of it is gone, I know you.',
  'One daily ticket and a nap. That is the whole plan.',
  'I was born on 7/11. Play 7 and 11 every half hour, and be proud of it.',
  'Lazy by day, brave by night. Double after a win, never after a loss.',
  'Chase the cold numbers. They must be lonely.',
];
const example = ref(0);
const nextExample = () => (example.value = (example.value + 1) % EXAMPLES.length);
const says = computed(() => {
  if (!words.value) return `“${EXAMPLES[example.value]}”`;
  return words.value.length > 450 ? 'That is a lot of words for one cat.' : 'Go on. I am all ears, both of them.';
});
function borrow() {
  words.value = EXAMPLES[example.value]!;
  field.value?.focus();
}
const textsLeft = computed(() => {
  const n = session.value?.texts ?? 0;
  if (!n) return 'You sent all of today’s texts. The types below never run out.';
  return `You can send ${n} more ${n === 1 ? 'text' : 'texts'} today.`;
});

const randomSeed = () => crypto.getRandomValues(new Uint32Array(1))[0]!;
const seed = ref(randomSeed());
const names = ref<{ seed: number; name: string }[]>([]);
async function moreNames() {
  names.value.push(
    ...(await $fetch<{ seed: number; name: string }[]>('/api/names', { query: { n: 12 } }).catch(() => [])),
  );
}
void moreNames();
function anotherName() {
  if (names.value.length > 1) names.value.shift();
  if (names.value.length < 4) void moreNames();
}

const draft = ref<Draft | null>(null);
const parent = ref<CatPage | null>(null);
/** What the server made of the words. */
const told = shallowRef<Draft | null>(null);
const problem = ref('');
const heading = useTemplateRef('heading');
const field = useTemplateRef('field');

const cat = computed<CatTag>(() => ({
  id: 0,
  name: names.value[0]?.name ?? 'Your cat',
  seed: seed.value,
  risk: draft.value?.risk ?? 'lucky',
}));

// Where the address says to start from.
const start = computed(() => {
  const { copy, like } = route.query;
  return copy ? `copy ${String(copy)}` : like ? `like ${String(like)}` : 'told' in route.query ? 'told' : '';
});
/** The type the address names, once the types are here. */
const preset = computed(() => presets.value?.find(({ risk }) => risk === route.query.like) ?? null);

async function begin(from: string) {
  draft.value = parent.value = null;
  problem.value = '';
  if (from.startsWith('copy')) {
    try {
      const found = await $fetch<CatPage>(`/api/cats/${encodeURIComponent(from.slice(5))}`);
      if (from !== start.value) return;
      parent.value = found;
      draft.value = { strategy: found.strategy, risk: found.risk, about: found.about, notes: [] };
    } catch (error) {
      if (from === start.value) problem.value = apiError(error);
    }
  } else if (from === 'told') {
    draft.value = told.value && { ...told.value };
    // Reloaded: the words are still there, what the server made of them is not.
    if (!draft.value) void router.replace({ query: {} });
  }
}
watch(start, begin, { immediate: true });
watch(
  [start, preset],
  () => {
    if (preset.value) draft.value = { ...preset.value };
  },
  { immediate: true },
);
// A new step starts at its top, with its title in focus.
watch(start, async () => {
  await nextTick();
  window.scrollTo({ top: 0, behavior: 'instant' });
  heading.value?.focus({ preventScroll: true });
});

// The server says each change back in words; only its answer to the latest one counts.
const stale = ref(false);
let changes = 0;
let checking = 0;
function adjust(strategy: Strategy) {
  draft.value!.strategy = strategy;
  problem.value = '';
  stale.value = true;
  const change = ++changes;
  clearTimeout(checking);
  checking = window.setTimeout(async () => {
    try {
      const fresh = await $fetch<Draft>('/api/strategies', { method: 'POST', body: { strategy } });
      if (change === changes && draft.value) draft.value = fresh;
    } catch (error) {
      if (change === changes) problem.value = apiError(error);
    } finally {
      if (change === changes) stale.value = false;
    }
  }, 400);
}

const chips = ref<'starter' | 'own'>('starter');
/** Why the farm's free chips are not on offer; empty when they are. */
const noStarter = computed(() => {
  if (farm.value?.startersLeft === 0) return 'The farm gave all its free chips away for today. More tomorrow.';
  if (signedIn.value && !session.value!.starter) return 'Your wallet had its free chips today. More tomorrow.';
  return '';
});
const starter = computed(() => chips.value === 'starter' && !noStarter.value);
const CHIPS = computed(() => [
  {
    value: 'starter' as const,
    icon: 'i-lucide-gift',
    label: `${num(farm.value?.starterChips ?? 0)} chips from the farm`,
    about:
      noStarter.value ||
      `A welcome gift, one a day for each wallet. The farm has ${farm.value?.startersLeft ?? 0} left today.`,
  },
  {
    value: 'own' as const,
    icon: 'i-lucide-wallet',
    label: 'Your own top-up',
    about: 'It gets a wallet of its own. Send it devnet SOL from its page, which is free, and it buys its chips.',
  },
]);

// What needs a signed-in visitor. A wallet may never answer: a cancel or
// another try leaves the one before behind.
const busy = ref<'words' | 'out' | ''>('');
const signing = ref(false);
let turn = 0;
async function sign() {
  signing.value = !signedIn.value;
  await signIn();
  signing.value = false;
}
async function act<T>(what: 'words' | 'out', ask: () => Promise<T>): Promise<T | undefined> {
  const mine = ++turn;
  busy.value = what;
  problem.value = '';
  try {
    if (!address.value && !(await overlay.create(LazyWalletConnect, { destroyOnClose: true }).open())) return;
    await sign();
    if (mine !== turn) return;
    const answer = await ask().catch(async (error: FetchError) => {
      if (error.status !== 401) throw error;
      // The session ended on the server: once more, with a new one.
      await refreshSession();
      await sign();
      return ask();
    });
    return mine === turn ? answer : undefined;
  } catch (error) {
    if (mine !== turn) return;
    if ((error as Error).name === 'FetchError') problem.value = apiError(error);
    else if (canSignMessage.value)
      problem.value = 'Your wallet did not sign, so nothing happened. Try again when you are ready.';
    else problem.value = 'This wallet cannot sign a text, which is how the farm knows a cat is yours. Try another one.';
  } finally {
    if (mine === turn) giveUp();
  }
}
function giveUp() {
  turn++;
  busy.value = '';
  signing.value = false;
}

async function tell() {
  const text = words.value.trim();
  if (!text) return field.value?.focus();
  const answer = await act('words', () => $fetch<Draft>('/api/strategies', { method: 'POST', body: { text } }));
  void refreshSession();
  if (!answer) return;
  told.value = answer;
  await router.push({ query: { told: null } });
}

const born = ref<CatPage | null>(null);
let leaving = 0;
async function letOut() {
  const withStarter = starter.value;
  const cat = await act('out', async () => {
    // Known only once signed in: say so rather than let it out without chips.
    if (withStarter && noStarter.value) {
      problem.value = `${noStarter.value} You can still let it out: it will wait for yours.`;
      return;
    }
    const body: NewCat = {
      strategy: draft.value!.strategy,
      seed: seed.value,
      nameSeed: names.value[0]?.seed ?? randomSeed(),
      starter: withStarter,
      ...(parent.value && { parent: parent.value.id }),
      ...(start.value === 'told' && { instructions: words.value.trim() }),
    };
    return $fetch<CatPage>('/api/cats', { method: 'POST', body }).catch((error: FetchError) => {
      // The free chips were refused: let the choice say why.
      if (error.status === 409) void Promise.all([refreshSession(), refreshNuxtData('farm')]);
      throw error;
    });
  });
  if (!cat) return;
  born.value = cat;
  words.value = '';
  void refreshSession();
  void refreshNuxtData('farm');
  leaving = window.setTimeout(meet, 5_000);
}
const meet = () => navigateTo(`/cats/${born.value!.id}`);

// The cat's ideas and what it is up to while it reads change by themselves, unless motion is unwelcome.
const READING = ['Sniffing every word…', 'Translating into Cat…', 'Asking the older cats…', 'Sharpening its claws…'];
const beat = ref(0);
let beats = 0;
onMounted(() => {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  beats = window.setInterval(() => {
    beat.value++;
    if (beat.value % 4 === 0) nextExample();
  }, 2_000);
});
onBeforeUnmount(() => {
  clearInterval(beats);
  clearTimeout(checking);
  clearTimeout(leaving);
  turn++;
});

/** A phone's browser without a wallet: the wallet's app has its own, where these words are not. */
const elsewhere = computed(() => isPhone(navigator) && walletsReady.value && !wallets.value.length);

/** Who models for the types. */
const SITTERS = [7, 21, 88, 1_969, 666];

const CONFETTI = Array.from({ length: 48 }, (_, i) => ({
  '--x': `${Math.random() * 100}%`,
  '--drift': `${Math.random() * 30 - 15}vw`,
  '--spin': `${Math.random() * 1_440 - 720}deg`,
  '--wait': `${Math.random() * 1.2}s`,
  '--time': `${2.4 + Math.random() * 2}s`,
  '--c': `var(--ui-${['primary', 'secondary', 'tertiary'][i % 3]})`,
}));
</script>

<template>
  <UContainer class="space-y-10 py-8 sm:py-12">
    <template v-if="!start">
      <header class="rise max-w-2xl space-y-3">
        <UiSectionTag label="Create" />
        <h1
          ref="heading"
          tabindex="-1"
          class="text-4xl font-light tracking-tight text-highlighted outline-none sm:text-5xl"
        >
          Make a cat
        </h1>
        <p class="text-pretty text-muted">
          It takes a minute. You say how it plays, it does the playing, and it is all play money.
        </p>
      </header>

      <UiSurface
        v-if="farm?.writer"
        hero
        class="rise grid lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]"
        style="--rise: 1"
        aria-label="In your own words"
      >
        <form class="flex flex-col gap-4 p-5 sm:p-8" @submit.prevent="tell">
          <label for="words" class="text-2xl font-light tracking-tight text-highlighted">Tell it how to play</label>
          <p v-if="elsewhere" class="flex gap-2 text-sm text-pretty text-toned">
            <UIcon name="i-lucide-smartphone" class="mt-0.5 size-4 shrink-0 text-warning" />
            On a phone, open this page in your wallet’s app before you write: your words stay in this browser.
          </p>
          <textarea
            id="words"
            ref="field"
            v-model="words"
            :maxlength="MOST"
            rows="6"
            placeholder="In your own words…"
            aria-describedby="words-left words-private"
            class="w-full grow resize-y rounded-2xl bg-default p-4 text-lg text-highlighted shadow-(--neu-in) outline-primary placeholder:text-muted focus-visible:outline-2"
          />
          <p id="words-left" class="flex justify-between gap-4 text-xs text-muted">
            <span>{{ signedIn ? textsLeft : 'You sign in with a wallet to send it. It costs nothing.' }}</span>
            <span class="font-mono tabular-nums">{{ words.length }}/{{ MOST }}</span>
          </p>
          <p v-if="problem" role="alert" class="flex gap-2 text-sm text-pretty text-toned">
            <UIcon name="i-lucide-triangle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
            {{ problem }}
          </p>
          <UButton
            type="submit"
            size="xl"
            block
            icon="i-lucide-wand-sparkles"
            :label="
              busy === 'words'
                ? signing
                  ? 'Look at your wallet'
                  : READING[beat % READING.length]
                : 'Turn it into a cat'
            "
            :loading="busy === 'words'"
            :disabled="signedIn && !session!.texts"
            class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
          />
          <p v-if="signing" class="flex items-center justify-between gap-4 text-sm text-muted" role="status">
            Your wallet asks you to sign in. It is a text, not a transaction.
            <UButton label="Cancel" color="neutral" variant="outline" size="sm" @click="giveUp" />
          </p>
          <p id="words-private" class="flex gap-2 text-xs text-pretty text-muted">
            <UIcon name="i-lucide-lock" class="mt-0.5 size-3.5 shrink-0" />
            Only you will see what you write. The farm sends it to Anthropic’s Claude to be read, so leave personal
            details out.
          </p>
        </form>

        <div class="flex flex-col p-5 max-lg:order-first max-lg:pb-0 sm:p-8 lg:ps-0">
          <div class="bubble rounded-2xl p-4 shadow-(--neu-sm)">
            <p class="text-pretty text-highlighted lg:min-h-12">{{ says }}</p>
            <p v-if="!words" class="mt-3 flex items-center gap-2">
              <UButton label="Say that" size="sm" color="neutral" variant="outline" @click="borrow" />
              <UButton
                icon="i-lucide-shuffle"
                size="sm"
                color="neutral"
                variant="ghost"
                aria-label="Another idea"
                @click="nextExample"
              />
            </p>
          </div>
          <div class="mt-4 h-52 lg:h-auto lg:flex-1"><CatStage :cat="cat" :mood="words ? 'happy' : 'idle'" /></div>
        </div>
      </UiSurface>

      <section class="space-y-5" aria-labelledby="types">
        <div class="max-w-2xl">
          <h2 id="types" class="text-2xl font-light tracking-tight text-highlighted">
            {{ farm?.writer ? 'Or start from a type' : 'Start from a type' }}
          </h2>
          <p class="mt-1 text-sm text-pretty text-muted">
            The odds come from a simulation: we let many cats with 500 chips play for 7 days and counted how many still
            played and how many had won more than they lost. It is no promise. The house has the edge.
          </p>
        </div>
        <AppProblem v-if="presetsError" :error="presetsError" @retry="refreshPresets()" />
        <ul v-else class="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
          <template v-if="!presets">
            <li v-for="i in 5" :key="i"><USkeleton class="h-48 rounded-2xl lg:h-96" /></li>
          </template>
          <li v-for="(type, i) in presets" :key="type.risk">
            <NuxtLink
              :to="{ query: { like: type.risk } }"
              class="flex h-full gap-4 rounded-2xl p-4 shadow-(--neu-sm) transition-shadow duration-300 outline-primary hover:shadow-(--neu) focus-visible:outline-2 lg:flex-col"
            >
              <CatPortrait
                :cat="{ id: 0, name: type.name, seed: SITTERS[i]!, risk: type.risk }"
                :size="136"
                class="mx-auto max-lg:size-24!"
              />
              <span class="flex min-w-0 grow flex-col gap-1">
                <span class="text-lg leading-tight text-highlighted">{{ type.name }}</span>
                <span class="text-sm text-pretty text-toned">{{ type.tagline }}</span>
                <span class="mt-1 text-xs text-pretty text-muted">{{ type.about }}</span>
                <span class="mt-auto grid grid-cols-2 gap-2 pt-3">
                  <span>
                    <span class="block text-xs text-muted">Still playing</span>
                    <span class="font-mono text-sm text-highlighted">{{ type.alive }}</span>
                  </span>
                  <span>
                    <span class="block text-xs text-muted">In profit</span>
                    <span class="font-mono text-sm text-highlighted">{{ type.profit }}</span>
                  </span>
                </span>
              </span>
            </NuxtLink>
          </li>
        </ul>
        <p class="text-sm text-muted">
          Fancy one that is out there already?
          <NuxtLink
            to="/market"
            class="rounded-sm text-primary underline-offset-4 outline-primary hover:underline focus-visible:outline-2"
          >
            Copy a cat from the market</NuxtLink
          >.
        </p>
      </section>
    </template>

    <!-- The review. -->
    <template v-else>
      <UButton
        to="/new"
        label="Start again"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="ghost"
        class="-ms-2.5"
      />
      <h1 v-if="!draft" ref="heading" tabindex="-1" class="sr-only">Make a cat</h1>
      <AppProblem
        v-if="!draft && (problem || presetsError)"
        :error="{ data: { error: problem } }"
        @retry="begin(start)"
      />
      <div
        v-else-if="!draft"
        class="grid gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]"
        role="status"
        aria-label="Loading"
      >
        <USkeleton class="h-128 rounded-2xl" />
        <USkeleton class="h-128 rounded-2xl" />
      </div>

      <div v-else class="grid items-start gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
        <UiSurface
          hero
          class="rise p-5 sm:p-6 lg:sticky lg:top-[calc(var(--ui-header-height)+1.5rem)]"
          aria-label="Your cat"
        >
          <div class="h-64 sm:h-80 lg:h-[min(20rem,38dvh)]"><CatStage :cat="cat" /></div>
          <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
            <h1 ref="heading" tabindex="-1" class="text-3xl font-light tracking-tight text-highlighted outline-none">
              {{ cat.name }}
            </h1>
            <CatRisk :risk="draft.risk" />
          </div>
          <div class="mt-4 grid grid-cols-2 gap-3">
            <UButton
              label="Another look"
              icon="i-lucide-dices"
              color="neutral"
              variant="outline"
              block
              @click="seed = randomSeed()"
            />
            <UButton
              label="Another name"
              icon="i-lucide-tag"
              color="neutral"
              variant="outline"
              block
              @click="anotherName"
            />
          </div>
          <div class="mt-5 min-h-24" :aria-busy="stale">
            <h2 class="kicker text-[0.65rem]">What its page will say</h2>
            <p
              class="mt-1.5 text-pretty text-toned transition-opacity"
              :class="{ 'opacity-50': stale }"
              aria-live="polite"
            >
              {{ draft.about }}
            </p>
          </div>
          <div v-if="draft.notes.length" class="mt-4 rounded-xl p-3 text-sm shadow-(--neu-in-sm)">
            <p class="flex items-center gap-2 text-toned">
              <UIcon name="i-lucide-ruler" class="size-4 text-secondary" />To fit the rules of the farm:
            </p>
            <ul class="mt-1.5 list-disc space-y-1 ps-10 text-pretty text-muted">
              <li v-for="note in draft.notes" :key="note">{{ note }}</li>
            </ul>
          </div>
          <NuxtLink
            v-if="parent"
            :to="`/cats/${parent.id}`"
            class="mt-4 flex items-center gap-3 rounded-xl p-2 shadow-(--neu-xs) outline-primary hover:text-highlighted focus-visible:outline-2"
          >
            <CatPortrait :cat="parent" :size="44" />
            <span class="text-sm text-muted">
              Plays like <span class="text-highlighted">{{ parent.name }}</span>
            </span>
          </NuxtLink>
        </UiSurface>

        <div class="space-y-6">
          <div>
            <h2 class="text-2xl font-light tracking-tight text-highlighted">How it plays</h2>
            <p class="mt-1 text-sm text-muted">Change anything you like. It dresses for the way it plays.</p>
          </div>
          <StrategyForm :model-value="draft.strategy" @update:model-value="adjust" />

          <fieldset class="space-y-4 pt-2">
            <legend class="text-2xl font-light tracking-tight text-highlighted">Its first chips</legend>
            <div class="grid gap-4 sm:grid-cols-2">
              <label
                v-for="option in CHIPS"
                :key="option.value"
                class="purse"
                :class="{ 'opacity-60': option.value === 'starter' && noStarter }"
              >
                <input
                  type="radio"
                  name="chips"
                  class="sr-only"
                  :value="option.value"
                  :checked="starter === (option.value === 'starter')"
                  :disabled="option.value === 'starter' && !!noStarter"
                  @change="chips = option.value"
                />
                <UIcon :name="option.icon" class="size-5 shrink-0 text-tertiary" />
                <span class="grow">
                  <span class="block font-medium text-highlighted">{{ option.label }}</span>
                  <span class="mt-1 block text-sm text-pretty text-muted">{{ option.about }}</span>
                </span>
                <UIcon name="i-lucide-check" class="tick size-5 shrink-0 text-primary" />
              </label>
            </div>
          </fieldset>

          <div class="space-y-3 pt-2">
            <p v-if="problem" role="alert" class="flex gap-2 text-sm text-pretty text-toned">
              <UIcon name="i-lucide-triangle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
              {{ problem }}
            </p>
            <UButton
              size="xl"
              block
              icon="i-lucide-door-open"
              :label="busy ? (signing ? 'Look at your wallet' : 'Opening the door…') : 'Let it out'"
              :loading="!!busy"
              :disabled="idle(draft.strategy)"
              class="bg-lucky py-3.5 text-lg font-medium text-white shadow-(--neu-accent) hover:opacity-95 active:shadow-(--neu-in-sm)"
              @click="letOut"
            />
            <p v-if="signing" class="flex items-center justify-between gap-4 text-sm text-muted" role="status">
              Your wallet asks you to sign in. It is a text, not a transaction.
              <UButton label="Cancel" color="neutral" variant="outline" size="sm" @click="giveUp" />
            </p>
            <p v-else class="text-center text-sm text-pretty text-muted">
              {{
                idle(draft.strategy)
                  ? 'It plays nothing yet. Give it the roulette, a lottery or a guess first.'
                  : 'You sign in with your wallet, once. No transaction, no fee.'
              }}
            </p>
          </div>
        </div>
      </div>
    </template>

    <UModal
      :open="!!born"
      fullscreen
      :dismissible="false"
      :title="`${born?.name} is out!`"
      :description="born?.chips ? 'It is playing.' : 'It is waiting for its first chips.'"
    >
      <template v-if="born" #content>
        <div class="relative flex h-full flex-col items-center justify-center gap-6 overflow-hidden p-6 text-center">
          <div class="confetti" aria-hidden="true"><i v-for="(style, i) in CONFETTI" :key="i" :style="style" /></div>
          <div class="h-[45dvh] w-full max-w-md"><CatStage :cat="born" mood="happy" /></div>
          <p class="text-4xl font-light tracking-tight text-balance text-highlighted sm:text-6xl">
            {{ born.name }} is <span class="text-lucky">out!</span>
          </p>
          <p class="text-pretty text-muted">
            {{
              born.chips
                ? `It has ${num(born.chips)} chips and big plans.`
                : 'It has big plans, and waits for its first chips.'
            }}
          </p>
          <UButton
            size="xl"
            label="Go and see it"
            icon="i-lucide-paw-print"
            class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95"
            @click="meet"
          />
        </div>
      </template>
    </UModal>
  </UContainer>
</template>

<style scoped>
/* What the cat says, with a tail pointing down at it. */
.bubble {
  position: relative;
}

.bubble::after {
  content: '';
  position: absolute;
  inset-inline-start: 50%;
  bottom: -0.4rem;
  width: 0.8rem;
  height: 0.8rem;
  background: var(--ui-bg);
  box-shadow: 4px 4px 6px -2px var(--neu-lo);
  rotate: 45deg;
}

.purse {
  position: relative;
  display: flex;
  gap: 0.75rem;
  padding: 1rem;
  border-radius: calc(var(--ui-radius) * 4);
  box-shadow: var(--neu-sm);
  cursor: pointer;
  transition: box-shadow 0.2s;
}

.purse:has(:checked) {
  box-shadow: var(--neu-in-sm);
}

.purse:has(:focus-visible) {
  outline: 2px solid var(--ui-primary);
}

.purse:not(:has(:checked)) .tick {
  visibility: hidden;
}

.confetti {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.confetti i {
  position: absolute;
  top: -1.5rem;
  inset-inline-start: var(--x);
  width: 0.5rem;
  height: 0.9rem;
  border-radius: 2px;
  background: var(--c);
  animation: fall var(--time) var(--wait) cubic-bezier(0.3, 0.2, 0.7, 1) both;
}

@keyframes fall {
  to {
    transform: translate(var(--drift), 110dvh) rotate(var(--spin));
  }
}

@media (prefers-reduced-motion: reduce) {
  .confetti {
    display: none;
  }
}
</style>
