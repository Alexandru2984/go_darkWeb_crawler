<script setup>
import { computed, onMounted, ref } from "vue";
import { apiJSON } from "../lib/api.js";
import {
  FAILURE_LABELS,
  FRESHNESS_LABELS,
  HTTP_LABELS,
  STATUS_LABELS,
  formatNumber,
  labelled,
  percent,
} from "../lib/insights.js";
import { CATEGORY_LABELS } from "../lib/categories.js";
import BarList from "../components/insights/BarList.vue";
import DiscoveryChart from "../components/insights/DiscoveryChart.vue";
import SegmentedBar from "../components/insights/SegmentedBar.vue";
import NodeInspector from "../components/NodeInspector.vue";

const data = ref(null);
const loading = ref(false);
const error = ref("");
const inspecting = ref("");

async function load() {
  loading.value = true;
  error.value = "";
  const { ok, data: body } = await apiJSON("/api/insights");
  loading.value = false;
  if (!ok) {
    // Keep the previous figures on screen: a failed refresh should not
    // replace a page of numbers with a blank one.
    error.value = body.error || "Insights could not be loaded.";
    return;
  }
  data.value = body;
}
onMounted(load);

const totals = computed(() => data.value?.totals || {});
const empty = computed(() => data.value && !totals.value.nodes);
const discovered = computed(() =>
  (data.value?.discoveries || []).reduce((sum, d) => sum + d.count, 0),
);
const reachableShare = computed(() =>
  percent(totals.value.reachable, totals.value.attempted),
);

const statuses = computed(() => labelled(data.value?.statuses, STATUS_LABELS));
const httpClasses = computed(() =>
  labelled(data.value?.http_classes, HTTP_LABELS),
);
const failures = computed(() => labelled(data.value?.failures, FAILURE_LABELS));
const freshness = computed(() =>
  labelled(data.value?.freshness, FRESHNESS_LABELS),
);
const categories = computed(() =>
  labelled(data.value?.categories, CATEGORY_LABELS),
);
const servers = computed(() => data.value?.servers || []);
const hubs = computed(() => data.value?.hubs || []);
const hubMax = computed(() =>
  hubs.value.reduce((max, hub) => Math.max(max, hub.inbound), 0),
);
</script>

<template>
  <div class="insights" :class="{ 'is-refreshing': loading && data }">
    <header class="insights__head">
      <div>
        <h1>Insights</h1>
        <p class="muted">
          What your crawls have found so far, from one consistent snapshot.
          <span v-if="data?.scope === 'all'" class="scope-badge"
            >All accounts</span
          >
        </p>
      </div>
      <button
        class="btn btn--secondary"
        type="button"
        :disabled="loading"
        @click="load"
      >
        {{ loading ? "Refreshing…" : "Refresh" }}
      </button>
    </header>

    <p v-if="error" class="msg msg--error" role="alert">
      {{ error }}
      <button class="btn btn--ghost btn--sm" type="button" @click="load">
        Try again
      </button>
    </p>

    <div v-if="!data && loading" class="insights__loading">
      <span class="sr-only">Loading insights</span>
      <span class="spinner" aria-hidden="true"></span>
    </div>

    <section v-else-if="empty" class="card empty">
      <h2>No crawl data yet</h2>
      <p class="muted">
        Add an onion address on the dashboard. As soon as the first pages are
        crawled, this page shows where your graph is growing, which sites are
        most linked and how healthy the crawl is.
      </p>
      <RouterLink class="btn" :to="{ name: 'dashboard' }"
        >Add your first address</RouterLink
      >
    </section>

    <template v-else-if="data">
      <section class="tiles" aria-label="Headline figures">
        <article class="tile">
          <h2 class="tile__label">Pages tracked</h2>
          <p class="tile__value">{{ formatNumber(totals.nodes) }}</p>
          <p class="tile__note">
            across {{ formatNumber(totals.hosts) }} onion sites
          </p>
        </article>
        <article class="tile">
          <h2 class="tile__label">Links mapped</h2>
          <p class="tile__value">{{ formatNumber(totals.edges) }}</p>
          <p class="tile__note">between the pages you crawled</p>
        </article>
        <article class="tile">
          <h2 class="tile__label">Reachable</h2>
          <p class="tile__value">{{ reachableShare }}%</p>
          <p class="tile__note">
            {{ formatNumber(totals.reachable) }} of
            {{ formatNumber(totals.attempted) }} crawl attempts answered
          </p>
        </article>
        <article class="tile">
          <h2 class="tile__label">New in 30 days</h2>
          <p class="tile__value">{{ formatNumber(discovered) }}</p>
          <p class="tile__note">pages discovered</p>
        </article>
      </section>

      <section class="card panel panel--wide" aria-labelledby="disc-h">
        <h2 id="disc-h" class="panel__title">Discoveries per day</h2>
        <DiscoveryChart :days="data.discoveries" />
      </section>

      <section class="card panel panel--wide" aria-labelledby="status-h">
        <h2 id="status-h" class="panel__title">Crawl status</h2>
        <SegmentedBar :items="statuses" label="Crawl status" />
      </section>

      <div class="grid">
        <section class="card panel" aria-labelledby="hubs-h">
          <h2 id="hubs-h" class="panel__title">Most-linked sites</h2>
          <p class="panel__hint">Ranked by how many other sites link here.</p>
          <p v-if="!hubs.length" class="muted panel__empty">
            Links between different sites will appear here.
          </p>
          <ol v-else class="hubs">
            <li v-for="(hub, index) in hubs" :key="hub.host" class="hub">
              <span class="hub__rank" aria-hidden="true">{{ index + 1 }}</span>
              <div class="hub__body">
                <button
                  v-if="hub.url"
                  class="hub__name"
                  type="button"
                  :title="hub.host"
                  @click="inspecting = hub.url"
                >
                  {{ hub.title || hub.host }}
                </button>
                <span v-else class="hub__name hub__name--static">{{
                  hub.host
                }}</span>
                <span class="hub__host mono">{{ hub.host }}</span>
                <span class="hub__track" aria-hidden="true">
                  <span
                    class="hub__bar"
                    :style="{ width: `${(hub.inbound / hubMax) * 100}%` }"
                  ></span>
                </span>
              </div>
              <span class="hub__count"
                >{{ formatNumber(hub.inbound) }}
                <span class="sr-only">sites link here</span></span
              >
            </li>
          </ol>
        </section>

        <section class="card panel" aria-labelledby="cat-h">
          <h2 id="cat-h" class="panel__title">Categories</h2>
          <p class="panel__hint">Crawled pages by detected topic.</p>
          <BarList
            :items="categories"
            label="Pages by category"
            empty-text="Categories appear once pages are crawled."
          />
        </section>

        <section class="card panel" aria-labelledby="http-h">
          <h2 id="http-h" class="panel__title">Responses</h2>
          <p class="panel__hint">HTTP status of the latest crawl.</p>
          <BarList :items="httpClasses" label="Pages by response class" />
        </section>

        <section class="card panel" aria-labelledby="fresh-h">
          <h2 id="fresh-h" class="panel__title">Freshness</h2>
          <p class="panel__hint">When each page was last crawled.</p>
          <BarList :items="freshness" label="Pages by last crawl" />
        </section>

        <section class="card panel" aria-labelledby="srv-h">
          <h2 id="srv-h" class="panel__title">Server software</h2>
          <p class="panel__hint">As announced in the Server header.</p>
          <BarList
            :items="servers"
            label="Pages by server software"
            empty-text="No site announced its server software."
          />
        </section>

        <section class="card panel" aria-labelledby="fail-h">
          <h2 id="fail-h" class="panel__title">Why crawls failed</h2>
          <p class="panel__hint">Failed pages by their last reason.</p>
          <BarList
            :items="failures"
            label="Failed pages by reason"
            empty-text="No failed crawls. Nice."
          />
          <RouterLink
            v-if="failures.length"
            class="btn btn--ghost btn--sm panel__action"
            :to="{ name: 'queue' }"
            >Review failures in the queue</RouterLink
          >
        </section>
      </div>
    </template>

    <NodeInspector :url="inspecting" @close="inspecting = ''" />
  </div>
</template>

<style scoped>
/* Chart palette, validated for the dark card surface (#111): categorical
   slots 1–6 pass lightness, chroma, CVD (worst adjacent ΔE 10.1) and 3:1
   contrast. Chart text always uses text inks, never a series colour. */
.insights {
  --viz-1: #338ced;
  --viz-2: #e76624;
  --viz-3: #00a888;
  --viz-4: #d28e05;
  --viz-5: #e24d8b;
  --viz-6: #0aac23;
  --viz-grid: #303030;
  --viz-axis: #474747;
  --viz-ink-2: #9c9c9c;
  display: flex;
  flex-direction: column;
  gap: var(--s-5);
  transition: opacity 0.2s ease;
}
.insights.is-refreshing {
  opacity: 0.6;
}

.insights__head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-3);
  align-items: flex-start;
  justify-content: space-between;
}
.insights__head h1 {
  margin: 0 0 var(--s-1);
  font-size: 1.6rem;
}
.insights__head p {
  margin: 0;
}

.scope-badge {
  display: inline-block;
  margin-left: var(--s-2);
  padding: 1px 8px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-pill);
  font-size: 0.75rem;
  color: var(--text);
}

.insights__loading {
  display: flex;
  justify-content: center;
  padding: var(--s-7) 0;
}
.spinner {
  width: 28px;
  height: 28px;
  border: 3px solid var(--border-strong);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--s-3);
}
.empty h2 {
  margin: 0;
}
.empty p {
  margin: 0;
  max-width: 60ch;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-3);
}
.tile {
  padding: var(--s-4);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--surface);
}
.tile__label {
  margin: 0;
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--text-dim);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.tile__value {
  margin: var(--s-1) 0 0;
  font-size: 1.9rem;
  font-weight: 700;
  line-height: 1.15;
  color: var(--text);
}
.tile__note {
  margin: var(--s-1) 0 0;
  font-size: 0.8rem;
  color: var(--text-dim);
}

.panel__title {
  margin: 0 0 var(--s-1);
  font-size: 1rem;
}
.panel__hint {
  margin: 0 0 var(--s-4);
  font-size: 0.82rem;
  color: var(--text-dim);
}
.panel--wide .panel__title {
  margin-bottom: var(--s-5);
}
.panel__empty {
  margin: 0;
  font-size: 0.9rem;
}
.panel__action {
  margin-top: var(--s-4);
}

.grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--s-5);
}

.hubs {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: var(--s-3);
}
.hub {
  display: grid;
  grid-template-columns: 1.6rem minmax(0, 1fr) auto;
  gap: var(--s-3);
  align-items: start;
}
.hub__rank {
  font-variant-numeric: tabular-nums;
  color: var(--text-faint);
  font-size: 0.85rem;
  padding-top: 2px;
}
.hub__body {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 2px;
}
.hub__name {
  padding: 0;
  border: 0;
  background: none;
  color: var(--link);
  font: inherit;
  font-size: 0.92rem;
  font-weight: 600;
  text-align: left;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hub__name:hover {
  text-decoration: underline;
}
.hub__name--static {
  color: var(--text);
  cursor: default;
}
.hub__host {
  font-size: 0.72rem;
  color: var(--text-faint);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hub__track {
  display: block;
  height: 6px;
  margin-top: 4px;
}
.hub__bar {
  display: block;
  height: 100%;
  min-width: 2px;
  background: var(--viz-1);
  border-radius: 0 4px 4px 0;
}
.hub__count {
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}

@media (min-width: 640px) {
  .tiles {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

@media (min-width: 900px) {
  .grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (min-width: 1200px) {
  .grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (prefers-reduced-motion: reduce) {
  .insights {
    transition: none;
  }
}
</style>
