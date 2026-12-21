<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { apiJSON } from "../lib/api.js";
import { categoryLabel } from "../lib/categories.js";

const props = defineProps({ url: { type: String, default: "" } });
const emit = defineEmits(["close"]);
const dialog = ref(null);
const node = ref(null);
const links = ref(null);
const loading = ref(false);
const error = ref("");
const linksError = ref("");
const notice = ref("");
const linkView = ref("outbound");
/** The record on screen. Starts at the url prop and follows the link explorer. */
const current = ref("");
/** Records visited through the explorer, for the Back button. Kept in memory
 *  only: onion addresses never go into the page URL or browser history. */
const trail = ref([]);
let request;

const metadata = computed(() => {
  try {
    return JSON.parse(node.value?.metadata || "{}") || {};
  } catch {
    return {};
  }
});
const shownLinks = computed(() =>
  linkView.value === "inbound"
    ? links.value?.inbound || []
    : links.value?.outbound || [],
);
const shownTotal = computed(() =>
  linkView.value === "inbound"
    ? links.value?.inbound_total || 0
    : links.value?.outbound_total || 0,
);

const close = () => emit("close");

async function load(url) {
  const controller = new AbortController();
  request = controller;
  loading.value = true;
  try {
    const [record, neighbours] = await Promise.all([
      apiJSON("/api/node", {
        method: "POST",
        json: { url },
        signal: controller.signal,
      }),
      apiJSON("/api/node/links", {
        method: "POST",
        json: { url },
        signal: controller.signal,
      }),
    ]);
    if (request !== controller) return;
    if (record.ok) node.value = record.data;
    else error.value = record.data.error || "Could not load the crawl record.";
    if (neighbours.ok) links.value = neighbours.data;
    else linksError.value = neighbours.data.error || "Links are unavailable.";
  } catch (err) {
    if (err.name !== "AbortError" && request === controller) {
      error.value = "Could not reach the server.";
    }
  } finally {
    if (request === controller) loading.value = false;
  }
}

function show(url) {
  request?.abort();
  request = null;
  node.value = null;
  links.value = null;
  error.value = "";
  linksError.value = "";
  notice.value = "";
  current.value = url;
  load(url);
  dialog.value?.querySelector(".inspector-header h2")?.focus();
}

function explore(url) {
  trail.value.push(current.value);
  show(url);
}

function back() {
  if (trail.value.length) show(trail.value.pop());
}

async function copyAddress() {
  try {
    await navigator.clipboard.writeText(current.value);
    notice.value = "Address copied.";
  } catch {
    notice.value = "Select the address above and copy it.";
  }
}

watch(
  () => props.url,
  async (url) => {
    request?.abort();
    request = null;
    trail.value = [];
    linkView.value = "outbound";
    if (!url) {
      current.value = "";
      dialog.value?.close();
      return;
    }
    await nextTick();
    if (props.url !== url) return;
    if (!dialog.value?.open) dialog.value?.showModal();
    show(url);
  },
  { immediate: true },
);

onUnmounted(() => request?.abort());
</script>

<template>
  <dialog
    ref="dialog"
    class="inspector"
    aria-labelledby="record-title"
    @close="close"
    @cancel="close"
  >
    <header class="inspector-header">
      <h2 id="record-title" tabindex="-1">Crawl record</h2>
      <div class="inspector-actions">
        <button
          v-if="trail.length"
          class="btn btn--ghost"
          type="button"
          @click="back"
        >
          ← Back
        </button>
        <button class="btn btn--ghost" type="button" @click="close">
          Close
        </button>
      </div>
    </header>
    <p class="address mono">{{ current }}</p>
    <button
      class="btn btn--secondary btn--sm"
      type="button"
      @click="copyAddress"
    >
      Copy address
    </button>
    <p v-if="notice" class="muted" role="status">{{ notice }}</p>
    <p v-if="loading" class="muted" role="status">Loading record…</p>
    <p v-else-if="error" class="msg msg--error" role="alert">{{ error }}</p>
    <template v-else-if="node">
      <h3>{{ node.title || "Untitled" }}</h3>
      <p v-if="metadata.description" class="description">
        {{ metadata.description }}
      </p>
      <dl class="record-fields">
        <div>
          <dt>Crawl status</dt>
          <dd>{{ node.processing_status }}</dd>
        </div>
        <div>
          <dt>HTTP response</dt>
          <dd>{{ node.status_code || "Unavailable" }}</dd>
        </div>
        <div>
          <dt>Category</dt>
          <dd>{{ categoryLabel(node.category) }}</dd>
        </div>
        <div>
          <dt>Server</dt>
          <dd>{{ node.server_header || "Unavailable" }}</dd>
        </div>
        <div>
          <dt>First seen</dt>
          <dd>{{ node.discovered_at || "Unavailable" }} UTC</dd>
        </div>
        <div>
          <dt>Last crawled</dt>
          <dd>
            {{
              node.last_crawled_at
                ? node.last_crawled_at + " UTC"
                : "Awaiting first crawl"
            }}
          </dd>
        </div>
      </dl>
      <details v-if="node.content">
        <summary>Stored page text</summary>
        <pre class="page-text">{{ node.content }}</pre>
      </details>
      <p v-else class="muted">No page text is stored for this record.</p>
      <details v-if="node.content_hash">
        <summary>Content fingerprint</summary>
        <code class="fingerprint">{{ node.content_hash }}</code>
      </details>

      <section class="links" aria-labelledby="links-title">
        <h3 id="links-title" class="links__title">Link explorer</h3>
        <p v-if="linksError" class="muted">{{ linksError }}</p>
        <template v-else-if="links">
          <div class="links__tabs" role="group" aria-label="Link direction">
            <button
              type="button"
              class="links__tab"
              :aria-pressed="linkView === 'outbound'"
              @click="linkView = 'outbound'"
            >
              Links to
              <span class="links__count">{{ links.outbound_total }}</span>
            </button>
            <button
              type="button"
              class="links__tab"
              :aria-pressed="linkView === 'inbound'"
              @click="linkView = 'inbound'"
            >
              Linked from
              <span class="links__count">{{ links.inbound_total }}</span>
            </button>
          </div>
          <p v-if="!shownLinks.length" class="muted links__empty">
            {{
              linkView === "inbound"
                ? "No crawled page links here yet."
                : "This page links to no other onion page."
            }}
          </p>
          <ul v-else class="links__list">
            <li v-for="link in shownLinks" :key="link.url">
              <button
                v-if="link.status"
                type="button"
                class="links__item"
                @click="explore(link.url)"
              >
                <span class="links__name">{{ link.title || link.url }}</span>
                <span class="links__meta mono"
                  >{{ link.status }} · {{ link.url }}</span
                >
              </button>
              <span v-else class="links__item links__item--static">
                <span class="links__name">{{ link.url }}</span>
                <span class="links__meta">Not in your graph</span>
              </span>
            </li>
          </ul>
          <p v-if="shownTotal > shownLinks.length" class="muted links__more">
            Showing {{ shownLinks.length }} of {{ shownTotal }}.
          </p>
        </template>
      </section>
    </template>
  </dialog>
</template>

<style scoped>
.inspector {
  width: min(760px, calc(100vw - 24px));
  max-height: calc(100svh - 32px);
  padding: var(--s-5);
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-lg);
}

.inspector::backdrop {
  background: rgb(0 0 0 / 75%);
}

.inspector-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-2);
}

.inspector-header h2 {
  font-size: 1.25rem;
  outline: none;
}
.inspector-actions {
  display: flex;
  gap: var(--s-2);
}

.links {
  margin-top: var(--s-3);
  padding-top: var(--s-4);
  border-top: 1px solid var(--border);
}
.inspector .links__title {
  margin: 0 0 var(--s-3);
  font-size: 1rem;
}
.links__tabs {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--bg);
}
.links__tab {
  min-height: 36px;
  padding: 0 var(--s-3);
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-dim);
  font: inherit;
  font-size: 0.85rem;
  font-weight: 600;
  cursor: pointer;
}
.links__tab[aria-pressed="true"] {
  background: var(--surface-3);
  color: var(--text);
}
.links__count {
  margin-left: 4px;
  font-variant-numeric: tabular-nums;
  color: var(--text-faint);
}
.links__empty,
.links__more {
  margin: var(--s-3) 0 0;
  font-size: 0.88rem;
}
.links__list {
  list-style: none;
  margin: var(--s-3) 0 0;
  padding: 0;
  max-height: 320px;
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}
.links__list li + li {
  border-top: 1px solid var(--border);
}
.links__item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  width: 100%;
  min-height: var(--tap);
  padding: var(--s-2) var(--s-3);
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
button.links__item:hover {
  background: var(--surface-2);
}
.links__item--static {
  cursor: default;
}
.links__name {
  font-size: 0.9rem;
  color: var(--link);
  overflow-wrap: anywhere;
}
.links__item--static .links__name {
  color: var(--text-dim);
}
.links__meta {
  font-size: 0.72rem;
  color: var(--text-faint);
  overflow-wrap: anywhere;
}

.address,
.fingerprint {
  overflow-wrap: anywhere;
  font-size: 0.8rem;
}

.inspector h3 {
  margin-top: var(--s-5);
}

.description {
  color: var(--text-dim);
}

.record-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr));
  gap: var(--s-4);
  margin: var(--s-5) 0;
}

.record-fields dt {
  font-size: 0.8rem;
  color: var(--text-dim);
}
.record-fields dd {
  margin: var(--s-1) 0 0;
  overflow-wrap: anywhere;
}

details {
  padding: var(--s-3) 0;
  border-top: 1px solid var(--border);
}

summary {
  cursor: pointer;
  min-height: var(--tap);
  display: list-item;
  align-content: center;
}
.fingerprint {
  display: block;
  padding: var(--s-3) 0;
}

.page-text {
  max-height: 360px;
  overflow: auto;
  padding: var(--s-3);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--bg);
  font: 0.85rem/1.65 var(--sans);
  border-radius: var(--radius-sm);
}
</style>
