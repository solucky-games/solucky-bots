<script setup lang="ts">
/**
 * A slider that goes from one meaningful value to the next, with its value in
 * words beside its name. A value between two of them (a cat can play every 7
 * minutes) stays as it is until the slider moves.
 */
const props = defineProps<{ label: string; stops: readonly number[]; text: (value: number) => string; hint?: string }>();
const model = defineModel<number>({ required: true });
const id = useId();

const at = computed(() => {
  const far = props.stops.map((stop) => Math.abs(stop - model.value));
  return far.indexOf(Math.min(...far));
});
</script>

<template>
  <div>
    <div class="flex items-baseline justify-between gap-4 text-sm">
      <label :for="id" class="font-medium text-toned">{{ props.label }}</label>
      <output :for="id" class="font-mono whitespace-nowrap text-highlighted tabular-nums">{{ props.text(model) }}</output>
    </div>
    <input
      :id="id"
      type="range"
      min="0"
      :max="props.stops.length - 1"
      :value="at"
      :aria-valuetext="props.text(model)"
      :aria-describedby="props.hint ? `${id}-hint` : undefined"
      class="slider"
      :style="{ '--p': at / (props.stops.length - 1) }"
      @input="model = props.stops[($event.target as HTMLInputElement).valueAsNumber]!"
    />
    <p v-if="props.hint" :id="`${id}-hint`" class="text-xs text-pretty text-muted">{{ props.hint }}</p>
  </div>
</template>

<style scoped>
.slider {
  --thumb: 1.5rem;
  --fill: linear-gradient(90deg, color-mix(in oklab, var(--ui-primary) 45%, transparent), var(--ui-primary)) no-repeat 0 / calc(var(--thumb) / 2 + var(--p) * (100% - var(--thumb)))
    100%;
  --knob: radial-gradient(var(--ui-primary) 26%, var(--ui-bg) 32%);
  display: block;
  width: 100%;
  height: 2.25rem;
  background: none;
  cursor: pointer;
  appearance: none;
}

.slider:focus {
  outline: none;
}

.slider::-webkit-slider-runnable-track {
  height: 0.5rem;
  border-radius: 9999px;
  background: var(--fill);
  box-shadow: var(--neu-in-sm);
}

.slider::-moz-range-track {
  height: 0.5rem;
  border-radius: 9999px;
  background: var(--fill);
  box-shadow: var(--neu-in-sm);
}

.slider::-webkit-slider-thumb {
  width: var(--thumb);
  height: var(--thumb);
  margin-top: -0.5rem;
  border-radius: 9999px;
  background: var(--knob);
  box-shadow: var(--neu-sm);
  appearance: none;
}

.slider::-moz-range-thumb {
  width: var(--thumb);
  height: var(--thumb);
  border: 0;
  border-radius: 9999px;
  background: var(--knob);
  box-shadow: var(--neu-sm);
}

.slider:focus-visible::-webkit-slider-thumb {
  outline: 2px solid var(--ui-primary);
  outline-offset: 2px;
}

.slider:focus-visible::-moz-range-thumb {
  outline: 2px solid var(--ui-primary);
  outline-offset: 2px;
}
</style>
