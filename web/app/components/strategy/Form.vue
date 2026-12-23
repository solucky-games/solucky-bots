<script setup lang="ts">
import type { Game, GameStats, Strategy } from '~/utils/api';
import { awake, clamp, every, hourly, LIMITS, odds, SECTIONS } from '~/utils/strategy';

/**
 * A cat's settings, to play with. What does not apply is not shown, and what
 * a choice brings in comes in below it, so the control in use never moves.
 */
const strategy = defineModel<Strategy>({ required: true });
const set = (change: Partial<Strategy>) => (strategy.value = clamp({ ...strategy.value, ...change }));
const setting = <K extends keyof Strategy>(key: K) =>
  computed<Strategy[K]>({ get: () => strategy.value[key], set: (value) => set({ [key]: value }) });

const upTo = (max: number, step = 1, from = 0) =>
  Array.from({ length: Math.floor((max - from) / step) + 1 }, (_, i) => from + i * step);

// The roulette.
const everyMinutes = setting('everyMinutes');
const bet = setting('bet');
const count = setting('count');
const section = setting('section');
const stake = setting('stake');
const stakePercent = setting('stakePercent');
const progression = setting('progression');
const EVERY = [5, 10, 15, 20, 30, 45, 60, 90, 120, 180, 240, 360, 480, 720, 1_440];
const SHARES = [0.5, 1, 1.5, 2, 2.5, ...upTo(LIMITS.stakePercent[1], 1, 3)];
const STAKES = [10, 15, 20, 25, 30, 40, 50, 75, 100, 150, 200, 250, 300, 400, 500, 750, 1_000];
const BETS = [
  { value: 'random', label: 'Random', icon: 'i-lucide-shuffle', hint: 'New numbers for every bet.' },
  { value: 'numbers', label: 'My numbers', icon: 'i-lucide-heart', hint: 'The same ones every time. Out of love.' },
  { value: 'section', label: 'A section', icon: 'i-lucide-layout-grid', hint: 'A color, a half or a third of the wheel.' },
  {
    value: 'hot',
    label: 'Hot',
    icon: 'i-lucide-flame',
    hint: 'What came up the most lately. The wheel has no memory, but the cat does.',
  },
  {
    value: 'cold',
    label: 'Cold',
    icon: 'i-lucide-snowflake',
    hint: 'What came up the least lately. It is not due, whatever the cat says.',
  },
] as const;
const SECTION_ITEMS = (Object.keys(SECTIONS) as Strategy['section'][]).map((value) => ({
  value,
  label: SECTIONS[value].name,
}));
const PROGRESSIONS = [
  { value: 'flat', label: 'Same stake', hint: 'Steady paws.' },
  {
    value: 'martingale',
    label: 'Double after a loss',
    hint: 'Known as the martingale. A bad streak empties a cat fast.',
  },
  { value: 'paroli', label: 'Double after a win', hint: 'Known as the paroli. After three in a row it starts over.' },
] as const;
const hintOf = (items: readonly { value: string; hint: string }[], value: string) =>
  items.find((item) => item.value === value)!.hint;

const roulette = computed({
  get: () => strategy.value.everyMinutes > 0,
  set: (on) => set({ everyMinutes: on ? 15 : 0 }),
});
const share = computed({
  get: () => (strategy.value.stakePercent ? 'share' : 'fixed'),
  set: (kind) => set({ stakePercent: kind === 'share' ? 2 : 0 }),
});
const betsADay = computed(() => {
  const { fromHour, toHour } = strategy.value;
  return Math.max(1, Math.round((((toHour - fromHour + 24) % 24 || 24) * 60) / strategy.value.everyMinutes));
});

// Its own numbers: a grid with one tab stop, and the arrows to go around it.
const MOST = LIMITS.numbers[1];
const picked = computed(() => new Set(strategy.value.numbers));
const cursor = ref(strategy.value.numbers[0] ?? 0);
function toggle(n: number) {
  const numbers = picked.value.has(n) ? strategy.value.numbers.filter((m) => m !== n) : [...strategy.value.numbers, n];
  cursor.value = n;
  if (numbers.length && numbers.length <= MOST) set({ numbers });
}
function go(event: KeyboardEvent) {
  const grid = event.currentTarget as HTMLElement;
  const row = getComputedStyle(grid).gridTemplateColumns.split(' ').length;
  const by = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: row, ArrowUp: -row }[event.key];
  const to = cursor.value + (by ?? Number.NaN);
  if (!(to >= 0 && to <= 99)) return;
  event.preventDefault();
  cursor.value = to;
  (grid.children[to] as HTMLElement).focus();
}
const pickedText = computed(() => {
  const { size } = picked.value;
  if (size === 1) return '1 number picked. It needs at least one.';
  return size === MOST ? `${MOST} numbers picked, the most it takes.` : `${size} numbers picked, out of ${MOST} at most.`;
});

// The lotteries.
const hourlyTickets = setting('hourlyTickets');
const dailyTickets = setting('dailyTickets');
const guesses = computed({ get: () => !!strategy.value.guesses, set: (on) => set({ guesses: +on }) });
const aDay = (n: number) => (n ? `${n} a day` : 'None');
const { data: games } = useFetch<GameStats[]>('/api/games', { key: 'games' });
const price = (game: Game, what: string) => {
  const chips = games.value?.find((g) => g.game === game)?.price;
  return chips ? ` ${num(chips)} chips ${what}.` : '';
};

// The money rules.
const stopLoss = setting('stopLoss');
const takeProfit = setting('takeProfit');
const GAINS = [0, 10, 20, 30, 40, 50, 75, 100, 150, 200, 300, 400, 500, 750, 1_000];

// The hours.
const fromHour = setting('fromHour');
const toHour = setting('toHour');
const allDay = computed({
  get: () => (strategy.value.fromHour === strategy.value.toHour ? 'all' : 'some'),
  set: (kind) => set(kind === 'all' ? { fromHour: 0, toHour: 0 } : { fromHour: 8, toHour: 22 }),
});
const HOURS = upTo(23);
/** An hour of UTC on the visitor's own clock. */
const here = (hour: number) =>
  new Date(new Date().setUTCHours(hour, 0, 0, 0)).toLocaleTimeString('en-GB', { hour: 'numeric', minute: '2-digit' });
</script>

<template>
  <div class="@container space-y-6">
    <section class="space-y-6 rounded-2xl p-5 shadow-(--neu-sm)" aria-label="Roulette">
      <USwitch v-model="roulette" size="lg" :ui="{ root: 'flex-row-reverse justify-between', wrapper: 'ms-0', label: 'text-lg font-light text-highlighted' }">
        <template #label>
          <span class="flex items-center gap-2"><UIcon :name="GAME_INFO.roulette.icon" class="size-5 text-tertiary" />Roulette</span>
        </template>
      </USwitch>

      <template v-if="roulette">
        <AppSlider
          v-model="everyMinutes"
          label="How often"
          :stops="EVERY"
          :text="every"
          :hint="`About ${betsADay} ${betsADay === 1 ? 'bet' : 'bets'} a day.`"
        />

        <div class="space-y-3">
          <AppChoice v-model="bet" legend="What it bets on" :items="BETS" />
          <p class="text-xs text-pretty text-muted">{{ hintOf(BETS, bet) }}</p>
          <AppChoice v-if="bet === 'section'" v-model="section" legend="Section" hide-legend :items="SECTION_ITEMS" />
          <div v-else-if="bet === 'numbers'">
            <div
              class="grid grid-cols-10 gap-1 @xl:grid-cols-20"
              role="group"
              aria-label="Its numbers"
              @keydown="go"
            >
              <button
                v-for="n in 100"
                :key="n"
                type="button"
                class="grid aspect-square place-items-center rounded-full font-mono text-xs text-muted tabular-nums outline-offset-1 outline-primary transition-shadow hover:text-highlighted hover:shadow-(--neu-xs) focus-visible:outline-2"
                :aria-pressed="picked.has(n - 1)"
                :tabindex="cursor === n - 1 ? 0 : -1"
                @click="toggle(n - 1)"
              >
                <AppBall v-if="picked.has(n - 1)" :n="n - 1" />
                <template v-else>{{ n - 1 }}</template>
              </button>
            </div>
            <p class="mt-3 text-xs text-muted" role="status">{{ pickedText }}</p>
          </div>
          <AppSlider
            v-else
            v-model="count"
            label="How many numbers"
            :stops="upTo(LIMITS.count[1], 1, 1)"
            :text="(n) => `${n} of 100`"
          />
          <p class="text-xs text-pretty text-toned">{{ odds(strategy) }}</p>
        </div>

        <div class="space-y-3">
          <AppChoice
            v-model="share"
            legend="Its stake"
            :items="[
              { value: 'fixed', label: 'Always the same' },
              { value: 'share', label: 'A share of its chips' },
            ]"
          />
          <AppSlider
            v-if="stakePercent"
            v-model="stakePercent"
            label="Share of its chips"
            :stops="SHARES"
            :text="(n) => `${n}%`"
          />
          <AppSlider
            v-model="stake"
            :label="stakePercent ? 'And at least' : 'Chips on each bet'"
            :stops="STAKES"
            :text="(n) => `${num(n)} chips`"
            hint="Never more than a quarter of what it has, whatever you set."
          />
        </div>

        <div class="space-y-3">
          <AppChoice v-model="progression" legend="Then" :items="PROGRESSIONS" />
          <p class="text-xs text-pretty text-muted">{{ hintOf(PROGRESSIONS, progression) }}</p>
        </div>
      </template>
    </section>

    <div class="grid gap-6 @xl:grid-cols-2">
      <section class="space-y-5 rounded-2xl p-5 shadow-(--neu-sm)" aria-labelledby="lotteries">
        <h3 id="lotteries" class="flex items-center gap-2 text-lg font-light text-highlighted">
          <UIcon name="i-lucide-ticket" class="size-5 text-tertiary" />Lotteries
        </h3>
        <AppSlider
          v-model="hourlyTickets"
          label="Hourly tickets"
          :stops="upTo(LIMITS.hourlyTickets[1])"
          :text="aDay"
          :hint="(hourlyTickets ? `${hourly(strategy)}.` : 'It skips the hourly draws.') + price('hourly', 'a ticket')"
        />
        <AppSlider
          v-model="dailyTickets"
          label="Daily tickets"
          :stops="upTo(LIMITS.dailyTickets[1])"
          :text="aDay"
          :hint="`One draw a day, at midnight UTC.${price('daily', 'a ticket')}`"
        />
        <USwitch
          v-model="guesses"
          label="Guess the number"
          :description="`One guess a day, 1 chance in 21 million.${price('guess', 'a guess')}`"
          :ui="{ root: 'flex-row-reverse justify-between gap-4', wrapper: 'ms-0', description: 'text-xs' }"
        />
      </section>

      <section class="space-y-5 rounded-2xl p-5 shadow-(--neu-sm)" aria-labelledby="money">
        <h3 id="money" class="flex items-center gap-2 text-lg font-light text-highlighted">
          <UIcon name="i-lucide-piggy-bank" class="size-5 text-tertiary" />Money rules
        </h3>
        <AppSlider
          v-model="stopLoss"
          label="On a bad day"
          :stops="upTo(LIMITS.stopLoss[1], 5)"
          :text="(n) => (n ? `Stops at −${n}%` : 'Never stops')"
          hint="Once it lost this share of the day’s first chips, it rests until tomorrow (UTC)."
        />
        <AppSlider
          v-model="takeProfit"
          label="On a good day"
          :stops="GAINS"
          :text="(n) => (n ? `Stops at +${n}%` : 'Never stops')"
          hint="Once it won this share, it rests until tomorrow too."
        />
      </section>
    </div>

    <section class="space-y-5 rounded-2xl p-5 shadow-(--neu-sm)" aria-labelledby="hours">
      <h3 id="hours" class="flex items-center gap-2 text-lg font-light text-highlighted">
        <UIcon name="i-lucide-alarm-clock" class="size-5 text-tertiary" />Hours
      </h3>
      <AppChoice
        v-model="allDay"
        legend="When it plays"
        hide-legend
        :items="[
          { value: 'all', label: 'All day and night' },
          { value: 'some', label: 'Between two hours' },
        ]"
      />
      <div v-if="allDay === 'some'" class="space-y-4">
        <div class="flex flex-wrap gap-4 text-sm">
          <label class="flex items-center gap-2 text-toned">
            Wakes up at
            <select v-model="fromHour" class="hour">
              <!-- The same hour twice would be all day. -->
              <option v-for="h in HOURS.filter((h) => h !== toHour)" :key="h" :value="h">{{ h }}:00</option>
            </select>
          </label>
          <label class="flex items-center gap-2 text-toned">
            Goes to bed at
            <select v-model="toHour" class="hour">
              <option v-for="h in HOURS.filter((h) => h !== fromHour)" :key="h" :value="h">{{ h }}:00</option>
            </select>
          </label>
        </div>
        <div class="flex gap-0.5" aria-hidden="true">
          <i v-for="h in HOURS" :key="h" class="h-4 flex-1 rounded-xs" :class="awake(strategy, h) ? 'bg-secondary' : 'shadow-(--neu-in-sm)'" />
        </div>
        <p class="text-xs text-muted">Hours in UTC. That is {{ here(fromHour) }} to {{ here(toHour) }} where you are.</p>
      </div>
    </section>

    <section class="rounded-2xl p-5 shadow-(--neu-in-sm)" aria-labelledby="summary">
      <h3 id="summary" class="kicker mb-4 text-[0.65rem]">In plain words</h3>
      <StrategyList :strategy="strategy" />
    </section>
  </div>
</template>

<style scoped>
.hour {
  padding: 0.35rem 0.6rem;
  border-radius: calc(var(--ui-radius) * 3);
  background: var(--ui-bg);
  box-shadow: var(--neu-in-sm);
  font-family: var(--font-mono);
  color: var(--ui-text-highlighted);
}

.hour:focus-visible {
  outline: 2px solid var(--ui-primary);
}
</style>
