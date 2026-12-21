<script setup>
import { computed, ref } from "vue";
import { formatNumber, percent } from "../../lib/insights.js";

/**
 * Part-to-whole at a glance: one tall bar split into at most six parts, with a
 * legend that carries every name, value and share in text. Each entity keeps
 * its colour slot whatever its size (colour follows the entity, not its rank),
 * and empty parts drop out of the bar but stay listed with a zero.
 */
const props = defineProps({
  items: { type: Array, required: true },
  label: { type: String, required: true },
});

const total = computed(() =>
  props.items.reduce((sum, item) => sum + item.count, 0),
);
const parts = computed(() =>
  props.items
    .map((item, index) => ({ ...item, slot: (index % 6) + 1 }))
    .filter((item) => item.count > 0),
);
const hovered = ref("");
</script>

<template>
  <div class="sbar">
    <div
      v-if="total"
      class="sbar__bar"
      role="img"
      :aria-label="`${label}: ${items
        .map((i) => `${i.label} ${formatNumber(i.count)}`)
        .join(', ')}`"
    >
      <span
        v-for="(part, index) in parts"
        :key="part.key"
        class="sbar__part"
        :class="[
          `sbar__part--${part.slot}`,
          {
            'is-first': index === 0,
            'is-last': index === parts.length - 1,
            'is-dim': hovered && hovered !== part.key,
          },
        ]"
        :style="{ flexGrow: part.count }"
        @pointerenter="hovered = part.key"
        @pointerleave="hovered = ''"
      ></span>
    </div>
    <div v-else class="sbar__bar sbar__bar--empty" aria-hidden="true"></div>

    <ul class="sbar__legend" :aria-label="`${label} legend`">
      <li
        v-for="(item, index) in items"
        :key="item.key"
        class="sbar__item"
        :class="{ 'is-dim': hovered && hovered !== item.key }"
        @pointerenter="item.count && (hovered = item.key)"
        @pointerleave="hovered = ''"
      >
        <span
          class="sbar__swatch"
          :class="`sbar__part--${(index % 6) + 1}`"
          aria-hidden="true"
        ></span>
        <span class="sbar__name">{{ item.label }}</span>
        <span class="sbar__num"
          >{{ formatNumber(item.count) }}
          <span class="sbar__share"
            >{{ percent(item.count, total) }}%</span
          ></span
        >
      </li>
    </ul>
  </div>
</template>

<style scoped>
.sbar__bar {
  display: flex;
  gap: 2px;
  height: 28px;
}
.sbar__bar--empty {
  border-radius: 4px;
  background: var(--surface-3);
}

.sbar__part {
  flex: 1 1 0;
  min-width: 3px;
  transition: opacity 0.15s ease;
}
.sbar__part.is-first {
  border-radius: 4px 0 0 4px;
}
.sbar__part.is-last {
  border-radius: 0 4px 4px 0;
}
.sbar__part.is-first.is-last {
  border-radius: 4px;
}
.sbar__part.is-dim,
.sbar__item.is-dim {
  opacity: 0.35;
}

.sbar__part--1 {
  background: var(--viz-1);
}
.sbar__part--2 {
  background: var(--viz-2);
}
.sbar__part--3 {
  background: var(--viz-3);
}
.sbar__part--4 {
  background: var(--viz-4);
}
.sbar__part--5 {
  background: var(--viz-5);
}
.sbar__part--6 {
  background: var(--viz-6);
}

.sbar__legend {
  list-style: none;
  margin: var(--s-4) 0 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: var(--s-2) var(--s-4);
}

.sbar__item {
  display: grid;
  grid-template-columns: 12px minmax(0, 1fr);
  grid-template-rows: auto auto;
  column-gap: var(--s-2);
  align-items: center;
  transition: opacity 0.15s ease;
}

.sbar__swatch {
  width: 12px;
  height: 12px;
  border-radius: 3px;
}

.sbar__name {
  font-size: 0.82rem;
  color: var(--viz-ink-2);
}

.sbar__num {
  grid-column: 2;
  font-size: 1.05rem;
  font-weight: 650;
  color: var(--text);
}

.sbar__share {
  margin-left: 6px;
  font-size: 0.78rem;
  font-weight: 400;
  color: var(--viz-ink-2);
}

@media (prefers-reduced-motion: reduce) {
  .sbar__part,
  .sbar__item {
    transition: none;
  }
}
</style>
