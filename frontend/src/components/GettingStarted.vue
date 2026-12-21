<script setup>
import { computed, onMounted, ref } from "vue";
import { apiJSON } from "../lib/api.js";

// Only a "hidden" flag is kept, and only in this browser: it names no account,
// site or search, unlike everything the project keeps out of browser storage.
const HIDDEN_KEY = "os:getting-started-hidden";
const readHidden = () => {
  try {
    return globalThis.localStorage?.getItem(HIDDEN_KEY) === "1";
  } catch {
    return false;
  }
};

const hidden = ref(readHidden());
const loaded = ref(false);
const facts = ref({
  crawled: false,
  mfa: false,
  watching: false,
  saved: false,
});
const modKey = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform || "")
  ? "⌘"
  : "Ctrl";

const steps = computed(() => [
  {
    id: "crawl",
    done: facts.value.crawled,
    title: "Queue your first onion address",
    text: "Paste a v3 address in Crawl a new address. Links it finds are crawled too.",
    action: "focus",
  },
  {
    id: "mfa",
    done: facts.value.mfa,
    title: "Turn on two-factor authentication",
    text: "An authenticator app keeps your research private even if a password leaks.",
    to: "/security",
  },
  {
    id: "watch",
    done: facts.value.watching,
    title: "Watch a site for changes",
    text: "Open a result's Bookmark, tags & note panel and turn on watching.",
  },
  {
    id: "save",
    done: facts.value.saved,
    title: "Save a search",
    text: "Search or filter the list, then keep it under Saved searches.",
  },
]);
const doneCount = computed(() => steps.value.filter((s) => s.done).length);
const complete = computed(() => doneCount.value === steps.value.length);

async function load() {
  const [status, totp, watches, saved] = await Promise.all([
    apiJSON("/api/status"),
    apiJSON("/api/auth/totp"),
    apiJSON("/api/watches"),
    apiJSON("/api/saved-searches"),
  ]);
  const d = status.data || {};
  facts.value = {
    crawled:
      (d.nodes_crawled || 0) + (d.pending_nodes || 0) + (d.failed_nodes || 0) >
      0,
    mfa: !!totp.data?.enabled,
    watching: Array.isArray(watches.data) && watches.data.length > 0,
    saved: (saved.data?.searches || []).length > 0,
  };
  loaded.value = status.ok;
}

function hide() {
  hidden.value = true;
  try {
    globalThis.localStorage?.setItem(HIDDEN_KEY, "1");
  } catch {
    // Storage disabled: hidden for this visit only.
  }
}

function focusCrawl() {
  const target = document.getElementById("target");
  target?.scrollIntoView({ block: "center" });
  target?.focus();
}

onMounted(() => {
  if (!hidden.value) load();
});
</script>

<template>
  <section
    v-if="!hidden && loaded && !complete"
    class="card onboard"
    aria-labelledby="onboard-heading"
  >
    <div class="onboard__head">
      <div>
        <h2 id="onboard-heading" class="section-title">Getting started</h2>
        <p class="muted onboard__progress">
          {{ doneCount }} of {{ steps.length }} done
        </p>
      </div>
      <button class="btn btn--ghost btn--sm" type="button" @click="hide">
        Hide
      </button>
    </div>
    <div
      class="onboard__bar"
      role="progressbar"
      :aria-valuenow="doneCount"
      aria-valuemin="0"
      :aria-valuemax="steps.length"
      aria-label="Getting started progress"
    >
      <span :style="{ width: `${(doneCount / steps.length) * 100}%` }"></span>
    </div>
    <ol class="onboard__steps">
      <li
        v-for="step in steps"
        :key="step.id"
        class="step"
        :class="{ 'step--done': step.done }"
      >
        <span class="step__check" aria-hidden="true">{{
          step.done ? "✓" : ""
        }}</span>
        <div class="step__body">
          <span class="step__title">
            {{ step.title }}
            <span class="sr-only">{{ step.done ? "(done)" : "(to do)" }}</span>
          </span>
          <span v-if="!step.done" class="step__text">{{ step.text }}</span>
        </div>
        <template v-if="!step.done">
          <button
            v-if="step.action === 'focus'"
            class="btn btn--secondary btn--sm"
            type="button"
            @click="focusCrawl"
          >
            Start
          </button>
          <RouterLink
            v-else-if="step.to"
            class="btn btn--secondary btn--sm"
            :to="step.to"
            >Open</RouterLink
          >
        </template>
      </li>
    </ol>
    <p class="muted onboard__tip">
      Tip: press <kbd>{{ modKey }}</kbd> <kbd>K</kbd> anywhere to jump to a
      page, search, or open an address.
    </p>
  </section>
</template>

<style scoped>
.onboard__head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: var(--s-3);
}
.section-title {
  font-size: 1.05rem;
}
.onboard__progress {
  margin: var(--s-1) 0 0;
  font-size: 0.85rem;
}
.onboard__bar {
  height: 6px;
  margin: var(--s-3) 0 var(--s-4);
  border-radius: 3px;
  background: var(--surface-3);
  overflow: hidden;
}
.onboard__bar span {
  display: block;
  height: 100%;
  background: var(--accent);
  border-radius: 3px;
  transition: width 0.3s ease;
}
.onboard__steps {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: var(--s-2);
}
.step {
  display: grid;
  grid-template-columns: 24px minmax(0, 1fr) auto;
  gap: var(--s-3);
  align-items: center;
  padding: var(--s-3);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}
.step__check {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border: 2px solid var(--border-strong);
  border-radius: 50%;
  font-size: 0.75rem;
  font-weight: 800;
}
.step--done .step__check {
  border-color: var(--ok);
  background: var(--ok);
  color: var(--bg);
}
.step__body {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.step__title {
  font-weight: 600;
  font-size: 0.93rem;
}
.step--done .step__title {
  color: var(--text-dim);
  text-decoration: line-through;
}
.step__text {
  font-size: 0.82rem;
  color: var(--text-dim);
}
.onboard__tip {
  margin: var(--s-4) 0 0;
  font-size: 0.82rem;
}
kbd {
  padding: 1px 5px;
  border: 1px solid var(--border-strong);
  border-bottom-width: 2px;
  border-radius: 4px;
  font: 600 0.72rem/1.4 var(--mono);
  color: var(--text-dim);
  background: var(--bg);
}
@media (max-width: 560px) {
  .step {
    grid-template-columns: 24px minmax(0, 1fr);
    align-items: start;
  }
  .step > .btn {
    grid-column: 2;
    justify-self: start;
  }
}
/* The tip is about a keyboard shortcut; touch screens have the header button. */
@media (hover: none) {
  .onboard__tip {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .onboard__bar span {
    transition: none;
  }
}
</style>
