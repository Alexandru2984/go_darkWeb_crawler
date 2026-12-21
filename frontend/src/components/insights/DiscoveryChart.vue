<script setup>
import { computed, ref } from "vue";
import {
  describeSeries,
  formatNumber,
  niceMax,
  shortDay,
} from "../../lib/insights.js";

/**
 * Daily column chart. Built from HTML boxes rather than a scaled SVG so the
 * text stays at a readable size on a 320px phone while the bars flex.
 *
 * The whole band of a day is its hit target, not the painted column, and the
 * chart is one tab stop: arrow keys move between days and the readout is
 * announced, so keyboard users get exactly what pointer users get.
 */
const props = defineProps({ days: { type: Array, required: true } });

const active = ref(-1);
const top = computed(() =>
  niceMax(props.days.reduce((m, d) => Math.max(m, d.count), 0)),
);
const ticks = computed(() => [top.value, top.value / 2, 0]);
const summary = computed(() => describeSeries(props.days));
const current = computed(() => props.days[active.value] || null);

const onKey = (event) => {
  const last = props.days.length - 1;
  if (last < 0) return;
  const moves = {
    ArrowRight: Math.min(last, active.value + 1),
    ArrowLeft: Math.max(0, active.value < 0 ? last : active.value - 1),
    Home: 0,
    End: last,
  };
  if (event.key in moves) {
    event.preventDefault();
    active.value = moves[event.key];
  } else if (event.key === "Escape") {
    active.value = -1;
  }
};
const onFocus = () => {
  if (active.value < 0) active.value = props.days.length - 1;
};
</script>

<template>
  <div class="dchart">
    <div
      class="dchart__plot"
      tabindex="0"
      role="group"
      :aria-label="`${summary}. Use the arrow keys to read each day.`"
      @keydown="onKey"
      @focus="onFocus"
      @blur="active = -1"
      @pointerleave="active = -1"
    >
      <div class="dchart__grid" aria-hidden="true">
        <div v-for="tick in ticks" :key="tick" class="dchart__gridline">
          <span class="dchart__tick">{{ formatNumber(tick) }}</span>
        </div>
      </div>
      <div class="dchart__bands">
        <div
          v-for="(day, index) in days"
          :key="day.date"
          class="dchart__band"
          :class="{ 'is-active': index === active }"
          aria-hidden="true"
          @pointerenter="active = index"
        >
          <span
            class="dchart__col"
            :class="{ 'dchart__col--zero': !day.count }"
            :style="{ height: `${(day.count / top) * 100}%` }"
          ></span>
        </div>
      </div>
      <div
        v-if="current"
        class="dchart__tip"
        :class="
          active > days.length * 0.6
            ? 'dchart__tip--left'
            : 'dchart__tip--right'
        "
        :style="{ left: `${((active + 0.5) / days.length) * 100}%` }"
        aria-hidden="true"
      >
        <strong>{{ formatNumber(current.count) }}</strong>
        <span>new on {{ shortDay(current.date) }}</span>
      </div>
    </div>
    <div class="dchart__axis" aria-hidden="true">
      <span>{{ days.length ? shortDay(days[0].date) : "" }}</span>
      <span>{{
        days.length ? shortDay(days[Math.floor(days.length / 2)].date) : ""
      }}</span>
      <span>{{ days.length ? shortDay(days[days.length - 1].date) : "" }}</span>
    </div>
    <p class="sr-only" aria-live="polite">
      {{
        current
          ? `${shortDay(current.date)}: ${formatNumber(current.count)} new sites`
          : ""
      }}
    </p>
    <details class="dchart__table">
      <summary>Show as table</summary>
      <table>
        <thead>
          <tr>
            <th scope="col">Day</th>
            <th scope="col">New sites</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="day in days" :key="day.date">
            <td>{{ shortDay(day.date) }}</td>
            <td>{{ formatNumber(day.count) }}</td>
          </tr>
        </tbody>
      </table>
    </details>
  </div>
</template>

<style scoped>
.dchart__plot {
  position: relative;
  height: 180px;
  margin-left: 36px;
  border-radius: var(--radius-sm);
  outline-offset: 6px;
}

.dchart__grid {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  pointer-events: none;
}

.dchart__gridline {
  position: relative;
  border-top: 1px solid var(--viz-grid);
}
.dchart__gridline:last-child {
  border-top-color: var(--viz-axis);
}

.dchart__tick {
  position: absolute;
  right: calc(100% + 8px);
  top: -0.6em;
  font-size: 0.72rem;
  line-height: 1.2;
  color: var(--viz-ink-2);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.dchart__bands {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: flex-end;
}

.dchart__band {
  flex: 1 1 0;
  height: 100%;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  /* Half of the 2px surface gap on each side. */
  padding: 0 1px;
}

.dchart__col {
  display: block;
  width: 100%;
  max-width: 24px;
  min-height: 0;
  background: var(--viz-1);
  border-radius: 4px 4px 0 0;
  transition: filter 0.15s ease;
}

.dchart__col--zero {
  height: 0 !important;
}

.dchart__band.is-active {
  background: rgba(255, 255, 255, 0.04);
}
.dchart__band.is-active .dchart__col {
  filter: brightness(1.25);
}

/* Beside the active day, inside the plot's top edge: above the plot it would
   cover the panel title, and centred it would cover the column it describes. */
.dchart__tip {
  position: absolute;
  top: 4px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 6px 10px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--surface-3);
  box-shadow: var(--shadow);
  font-size: 0.78rem;
  color: var(--viz-ink-2);
  white-space: nowrap;
  pointer-events: none;
  z-index: 2;
}
.dchart__tip strong {
  color: var(--text);
  font-size: 0.95rem;
}
.dchart__tip--left {
  transform: translateX(calc(-100% - 8px));
}
.dchart__tip--right {
  transform: translateX(8px);
}

.dchart__axis {
  display: flex;
  justify-content: space-between;
  margin: var(--s-2) 0 0 36px;
  font-size: 0.72rem;
  color: var(--viz-ink-2);
}

.dchart__table {
  margin-top: var(--s-3);
  font-size: 0.85rem;
  color: var(--text-dim);
}
.dchart__table summary {
  cursor: pointer;
  min-height: var(--tap);
  display: inline-flex;
  align-items: center;
}
.dchart__table table {
  width: 100%;
  max-width: 360px;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
}
.dchart__table th,
.dchart__table td {
  padding: 4px 8px;
  text-align: left;
  border-bottom: 1px solid var(--border);
}

@media (prefers-reduced-motion: reduce) {
  .dchart__col {
    transition: none;
  }
}
</style>
