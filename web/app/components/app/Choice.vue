<script setup lang="ts" generic="T extends string | number">
/** One choice out of a few, side by side: native radio buttons, so the arrow keys move between them. */
const props = defineProps<{
  legend: string;
  items: readonly { value: T; label: string; icon?: string }[];
  /** Only for screen readers: what is around it already says it. */
  hideLegend?: boolean;
}>();
const model = defineModel<T>({ required: true });
const name = useId();
</script>

<template>
  <fieldset class="min-w-0">
    <legend :class="props.hideLegend ? 'sr-only' : 'mb-2 text-sm font-medium text-toned'">{{ props.legend }}</legend>
    <div class="flex flex-wrap gap-1 rounded-xl p-1 shadow-(--neu-in-sm)">
      <label
        v-for="item in props.items"
        :key="item.value"
        class="relative flex grow cursor-pointer items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-center text-sm text-muted transition-[color,box-shadow] duration-200 outline-primary hover:text-highlighted has-checked:bg-default has-checked:text-highlighted has-checked:shadow-(--neu-xs) has-focus-visible:outline-2"
      >
        <input v-model="model" type="radio" :name="name" :value="item.value" class="sr-only" />
        <UIcon v-if="item.icon" :name="item.icon" class="size-4 shrink-0" :class="{ 'text-primary': item.value === model }" />
        {{ item.label }}
      </label>
    </div>
  </fieldset>
</template>
