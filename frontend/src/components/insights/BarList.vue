<script setup>
import { computed } from "vue";
import { formatNumber, percent } from "../../lib/insights.js";

/**
 * A ranked list of horizontal bars. One series, so one colour: the bar length
 * carries the magnitude and the visible number carries the exact value, which
 * makes the list its own table view — nothing here hides behind a hover.
 */
const props = defineProps({
  items: { type: Array, required: true },
  /** Denominator for the share column; defaults to the sum of the items. */
  total: { type: Number, default: 0 },
  emptyText: { type: String, default: "Nothing to show yet." },
  label: { type: String, required: true },
});

const sum = computed(
  () => props.total || props.items.reduce((acc, item) => acc + item.count, 0),
);
const max = computed(() =>
  props.items.reduce((acc, item) => Math.max(acc, item.count), 0),
);
</script>

<template>
  <p v-if="!items.length || !max" class="barlist__empty">{{ emptyText }}</p>
  <ul v-else class="barlist" :aria-label="label">
    <li v-for="item in items" :key="item.key" class="barlist__row">
      <span class="barlist__label" :title="item.label || item.key">
        <slot name="label" :item="item">{{ item.label || item.key }}</slot>
      </span>
      <span class="barlist__value">
        {{ formatNumber(item.count) }}
        <span class="barlist__share">{{ percent(item.count, sum) }}%</span>
      </span>
      <span class="barlist__track" aria-hidden="true">
        <span
          class="barlist__bar"
          :style="{ width: `${(item.count / max) * 100}%` }"
        ></span>
      </span>
    </li>
  </ul>
</template>

<style scoped>
.barlist {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: var(--s-3);
}

.barlist__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px var(--s-3);
  align-items: baseline;
  padding: 2px 0;
  border-radius: var(--radius-sm);
}

.barlist__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
  font-size: 0.9rem;
}

.barlist__value {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  font-size: 0.9rem;
  color: var(--text);
}

.barlist__share {
  margin-left: var(--s-2);
  font-weight: 400;
  color: var(--viz-ink-2);
  font-size: 0.8rem;
}

.barlist__track {
  grid-column: 1 / -1;
  display: block;
  height: 8px;
}

.barlist__bar {
  display: block;
  height: 100%;
  min-width: 2px;
  background: var(--viz-1);
  /* Square at the baseline, rounded at the data end. */
  border-radius: 0 4px 4px 0;
  transition: filter 0.15s ease;
}

.barlist__row:hover .barlist__bar {
  filter: brightness(1.2);
}

.barlist__empty {
  margin: 0;
  color: var(--text-dim);
  font-size: 0.9rem;
}

@media (prefers-reduced-motion: reduce) {
  .barlist__bar {
    transition: none;
  }
}
</style>
