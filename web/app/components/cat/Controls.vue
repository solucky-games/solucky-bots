<script setup lang="ts">
import type { CatPage, Draft, Farm, Strategy } from '~/utils/api';

/**
 * What the owner of a cat can do with it: pause it, change how it plays, top
 * it up and retire it. Each change answers with the cat as the server has it
 * now, passed on as `update`.
 */
const props = defineProps<{ cat: CatPage }>();
const emit = defineEmits<{ update: [cat: CatPage] }>();

const { data: farm } = useNuxtData<Farm>('farm');
const toast = useToast();

const busy = ref<'' | 'pause' | 'save' | 'retire'>('');
const problem = ref('');
async function ask(what: 'pause' | 'save' | 'retire', path: string, body?: object): Promise<CatPage | null> {
  busy.value = what;
  problem.value = '';
  try {
    const cat = await $fetch<CatPage>(`/api/cats/${props.cat.id}${path}`, { method: body ? 'PATCH' : 'POST', body });
    emit('update', cat);
    return cat;
  } catch (error) {
    problem.value = apiError(error);
    return null;
  } finally {
    busy.value = '';
  }
}

const paused = computed(() => props.cat.status === 'paused');
const gone = computed(() => props.cat.status === 'retiring' || props.cat.status === 'retired');

// The settings, in a modal: the server says each change back in words before it is saved.
const editing = ref(false);
const strategy = ref<Strategy>(props.cat.strategy);
const preview = ref<Draft | null>(null);
const checking = ref(false);
let changes = 0;
let soon = 0;
function edit() {
  strategy.value = props.cat.strategy;
  preview.value = null;
  problem.value = '';
  editing.value = true;
}
function adjust(next: Strategy) {
  strategy.value = next;
  checking.value = true;
  const change = ++changes;
  clearTimeout(soon);
  soon = window.setTimeout(async () => {
    const draft = await $fetch<Draft>('/api/strategies', { method: 'POST', body: { strategy: next } }).catch(
      () => null,
    );
    if (change !== changes) return;
    preview.value = draft;
    checking.value = false;
  }, 400);
}
async function save() {
  const cat = await ask('save', '', { strategy: preview.value?.strategy ?? strategy.value });
  if (!cat) return;
  editing.value = false;
  toast.add({ title: 'Saved', description: cat.about, icon: 'i-lucide-check', color: 'success' });
}
onBeforeUnmount(() => clearTimeout(soon));

async function copy() {
  try {
    await navigator.clipboard.writeText(props.cat.address);
    toast.add({ title: 'Address copied', icon: 'i-lucide-check', color: 'success', duration: 2_000 });
  } catch {
    toast.add({ title: 'Your browser did not let us copy it', description: props.cat.address, color: 'warning' });
  }
}
const faucet = computed(() => faucetUrl(farm.value?.cluster ?? 'devnet', props.cat.address));

const retiring = ref(false);
async function retire() {
  if (await ask('retire', '/retire')) retiring.value = false;
}
</script>

<template>
  <UiSurface class="space-y-6 p-5 sm:p-7" aria-labelledby="controls">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <p class="kicker text-[0.65rem]">Only you see this</p>
        <h2 id="controls" class="mt-1 text-2xl font-light tracking-tight text-highlighted">Your cat</h2>
      </div>
      <div v-if="!gone" class="flex flex-wrap gap-2">
        <UButton
          :label="paused ? 'Let it play' : 'Pause it'"
          :icon="paused ? 'i-lucide-play' : 'i-lucide-pause'"
          :loading="busy === 'pause'"
          color="neutral"
          variant="outline"
          @click="ask('pause', '', { paused: !paused })"
        />
        <UButton
          label="Change how it plays"
          icon="i-lucide-sliders-horizontal"
          color="neutral"
          variant="outline"
          @click="edit"
        />
        <UButton
          label="Retire it"
          icon="i-lucide-tree-palm"
          color="neutral"
          variant="outline"
          @click="retiring = true"
        />
      </div>
    </div>

    <p v-if="problem && !editing && !retiring" role="alert" class="flex gap-2 text-sm text-toned">
      <UIcon name="i-lucide-triangle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />{{ problem }}
    </p>
    <p v-if="gone" class="flex gap-2 text-sm text-pretty text-muted">
      <UIcon name="i-lucide-tree-palm" class="mt-0.5 size-4 shrink-0 text-tertiary" />
      {{
        cat.status === 'retiring'
          ? 'It is retiring: its chips are being sold, and what they bring goes back to the farm and to your wallet.'
          : 'It is retired. It does not play anymore.'
      }}
    </p>

    <div class="grid gap-6 lg:grid-cols-2">
      <section class="space-y-2" aria-labelledby="wrote">
        <h3 id="wrote" class="flex items-center gap-2 font-medium text-highlighted">
          <UIcon name="i-lucide-lock" class="size-4 text-muted" />What you told it
        </h3>
        <p
          v-if="cat.instructions"
          class="rounded-xl p-4 text-pretty whitespace-pre-line text-toned shadow-(--neu-in-sm)"
        >
          {{ cat.instructions }}
        </p>
        <p v-else class="text-sm text-muted">Nothing: it started from a type or from another cat.</p>
        <p class="text-xs text-muted">Private: nobody else sees these words, only what the cat does.</p>
      </section>

      <section v-if="!gone" class="space-y-3" aria-labelledby="top-up">
        <h3 id="top-up" class="flex items-center gap-2 font-medium text-highlighted">
          <UIcon name="i-lucide-coins" class="size-4 text-secondary" />Top it up
        </h3>
        <p class="text-sm text-pretty text-muted">
          Send devnet SOL to its wallet and it buys chips with it.
          <template v-if="cat.lamports">{{ sol(cat.lamports) }} is waiting to become chips.</template>
        </p>
        <div class="flex items-center gap-2 rounded-xl py-2 ps-3 pe-2 shadow-(--neu-in-sm)">
          <span class="min-w-0 flex-1 font-mono text-xs break-all text-highlighted">{{ cat.address }}</span>
          <UButton
            icon="i-lucide-copy"
            color="neutral"
            variant="ghost"
            size="sm"
            aria-label="Copy its address"
            @click="copy"
          />
        </div>
        <p class="flex gap-2 text-sm text-pretty text-toned">
          <UIcon name="i-lucide-shield-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
          Devnet SOL only: real SOL sent here would not reach your cat.
        </p>
        <UButton
          v-if="faucet"
          :to="faucet"
          target="_blank"
          label="Get free devnet SOL for it"
          icon="i-lucide-droplets"
          trailing-icon="i-lucide-external-link"
          color="neutral"
          variant="outline"
        />
      </section>
    </div>

    <UModal
      v-model:open="editing"
      title="How it plays"
      :description="`Changes apply from ${cat.name}'s next play.`"
      :ui="{ content: 'sm:max-w-2xl', body: 'space-y-6' }"
    >
      <template #body>
        <StrategyForm :model-value="strategy" @update:model-value="adjust" />
        <div class="rounded-xl p-4 shadow-(--neu-in-sm)" :aria-busy="checking">
          <h3 class="kicker text-[0.65rem]">What its page will say</h3>
          <p
            class="mt-1.5 text-pretty text-toned transition-opacity"
            :class="{ 'opacity-50': checking }"
            aria-live="polite"
          >
            {{ preview?.about ?? cat.about }}
          </p>
          <ul v-if="preview?.notes.length" class="mt-2 list-disc space-y-1 ps-5 text-sm text-muted">
            <li v-for="note in preview.notes" :key="note">{{ note }}</li>
          </ul>
        </div>
      </template>
      <template #footer>
        <p v-if="problem" role="alert" class="w-full text-sm text-toned">{{ problem }}</p>
        <div class="flex w-full justify-end gap-2">
          <UButton label="Never mind" color="neutral" variant="ghost" @click="editing = false" />
          <UButton
            label="Save"
            icon="i-lucide-check"
            :loading="busy === 'save'"
            :disabled="checking"
            class="bg-lucky font-medium text-white shadow-(--neu-accent) hover:opacity-95"
            @click="save"
          />
        </div>
      </template>
    </UModal>

    <UModal v-model:open="retiring" :title="`Retire ${cat.name}?`" description="This cannot be undone.">
      <template #body>
        <ul class="space-y-2 text-sm text-pretty text-toned">
          <li class="flex gap-2">
            <UIcon name="i-lucide-octagon-x" class="mt-0.5 size-4 shrink-0 text-primary" />It stops playing, for good.
          </li>
          <li class="flex gap-2">
            <UIcon name="i-lucide-coins" class="mt-0.5 size-4 shrink-0 text-secondary" />Its {{ num(cat.chips) }} chips
            are sold.
          </li>
          <li class="flex gap-2">
            <UIcon name="i-lucide-gift" class="mt-0.5 size-4 shrink-0 text-tertiary" />If it got the farm's free
            starter, that goes back to the farm.
          </li>
          <li class="flex gap-2">
            <UIcon name="i-lucide-wallet" class="mt-0.5 size-4 shrink-0 text-tertiary" />The rest goes to your wallet.
          </li>
        </ul>
      </template>
      <template #footer>
        <p v-if="problem" role="alert" class="w-full text-sm text-toned">{{ problem }}</p>
        <div class="flex w-full justify-end gap-2">
          <UButton label="Keep it" color="neutral" variant="ghost" @click="retiring = false" />
          <UButton
            label="Retire it"
            icon="i-lucide-tree-palm"
            color="error"
            :loading="busy === 'retire'"
            @click="retire"
          />
        </div>
      </template>
    </UModal>
  </UiSurface>
</template>
