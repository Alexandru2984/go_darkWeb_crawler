<script setup>
import { computed, onMounted, ref } from "vue";
import { apiJSON } from "../lib/api.js";

const SCOPES = {
  read: "Read: list, search, inspect and export your graph",
  crawl: "Crawl: everything in Read, plus queueing addresses",
};
const STATE_LABELS = {
  active: "Active",
  expired: "Expired",
  disabled: "Disabled",
};

const keys = ref([]);
const max = ref(10);
const loading = ref(true);
const error = ref("");
const creating = ref(false);
const busy = ref(false);
const form = ref({ name: "", scope: "read", days: 30, password: "" });
const formError = ref("");
/** The secret of a key just created. Shown once, never stored. */
const issued = ref(null);
const copied = ref(false);
const confirming = ref(0);

const atLimit = computed(() => keys.value.length >= max.value);
const origin = globalThis.location?.origin || "";

async function load() {
  loading.value = true;
  error.value = "";
  const { ok, data } = await apiJSON("/api/auth/api-keys");
  loading.value = false;
  if (!ok) {
    error.value = data.error || "Could not load your API keys.";
    return;
  }
  keys.value = data.keys;
  max.value = data.max;
}

function startCreate() {
  form.value = { name: "", scope: "read", days: 30, password: "" };
  formError.value = "";
  creating.value = true;
}

async function create() {
  busy.value = true;
  formError.value = "";
  const { ok, data } = await apiJSON("/api/auth/api-keys", {
    method: "POST",
    json: {
      name: form.value.name,
      scope: form.value.scope,
      expires_in_days: Number(form.value.days),
      password: form.value.password,
    },
  });
  busy.value = false;
  form.value.password = "";
  if (!ok) {
    formError.value =
      data.error === "Invalid credentials"
        ? "That password is not correct."
        : data.error || "The key could not be created.";
    return;
  }
  creating.value = false;
  copied.value = false;
  issued.value = { name: data.key.name, token: data.token };
  load();
}

async function copyToken() {
  try {
    await navigator.clipboard.writeText(issued.value.token);
    copied.value = true;
  } catch {
    copied.value = false;
  }
}

async function remove(id) {
  busy.value = true;
  const { ok, data } = await apiJSON(`/api/auth/api-keys/${id}`, {
    method: "DELETE",
  });
  busy.value = false;
  confirming.value = 0;
  if (!ok) {
    error.value = data.error || "The key could not be deleted.";
    return;
  }
  keys.value = keys.value.filter((k) => k.id !== id);
}

onMounted(load);
</script>

<template>
  <section class="card" aria-labelledby="keys-heading">
    <div class="head">
      <h2 id="keys-heading" class="section-title">API keys</h2>
      <button
        v-if="!creating && !issued"
        class="btn btn--secondary btn--sm"
        type="button"
        :disabled="loading || atLimit"
        @click="startCreate"
      >
        New key
      </button>
    </div>
    <p class="muted body">
      Use a key to reach your graph from scripts. A key acts as your account,
      sees only your own data and cannot change account settings. Every key
      stops working when you change your password or two-factor settings, or
      sign out everywhere.
    </p>

    <div v-if="issued" class="issued" role="status">
      <p class="issued__title">
        Copy the key for <strong>{{ issued.name }}</strong> now. It will not be
        shown again.
      </p>
      <code class="issued__token mono">{{ issued.token }}</code>
      <div class="row">
        <button class="btn btn--sm" type="button" @click="copyToken">
          {{ copied ? "Copied" : "Copy key" }}
        </button>
        <button
          class="btn btn--ghost btn--sm"
          type="button"
          @click="issued = null"
        >
          Done
        </button>
      </div>
      <p class="muted usage">
        Send it as a bearer token, for example:<br />
        <code class="mono"
          >curl -H "Authorization: Bearer {{ issued.token.slice(0, 12) }}…"
          {{ origin }}/api/insights</code
        >
      </p>
    </div>

    <form v-if="creating" class="stack create" @submit.prevent="create">
      <div>
        <label class="label" for="key-name">Name</label>
        <input
          id="key-name"
          v-model="form.name"
          class="field"
          maxlength="60"
          placeholder="Nightly export"
          autocomplete="off"
          :disabled="busy"
          required
        />
      </div>
      <fieldset class="scopes" :disabled="busy">
        <legend class="label">Access</legend>
        <label v-for="(text, value) in SCOPES" :key="value" class="scope">
          <input
            v-model="form.scope"
            type="radio"
            name="scope"
            :value="value"
          />
          <span>{{ text }}</span>
        </label>
      </fieldset>
      <div>
        <label class="label" for="key-expiry">Expires after</label>
        <select
          id="key-expiry"
          v-model.number="form.days"
          class="field"
          :disabled="busy"
        >
          <option :value="7">7 days</option>
          <option :value="30">30 days</option>
          <option :value="90">90 days</option>
          <option :value="365">1 year</option>
        </select>
      </div>
      <div>
        <label class="label" for="key-password">Current password</label>
        <input
          id="key-password"
          v-model="form.password"
          class="field"
          type="password"
          autocomplete="current-password"
          :disabled="busy"
          required
        />
      </div>
      <p v-if="formError" class="msg msg--error" role="alert">
        {{ formError }}
      </p>
      <div class="row">
        <button class="btn" type="submit" :disabled="busy">
          {{ busy ? "Creating…" : "Create key" }}
        </button>
        <button
          class="btn btn--ghost"
          type="button"
          :disabled="busy"
          @click="creating = false"
        >
          Cancel
        </button>
      </div>
    </form>

    <p v-if="error" class="msg msg--error" role="alert">{{ error }}</p>
    <p v-if="loading" class="muted">Loading keys…</p>
    <ul v-else-if="keys.length" class="keys">
      <li v-for="k in keys" :key="k.id" class="key">
        <div class="key__main">
          <span class="key__name">
            {{ k.name }}
            <span class="tag" :class="`tag--${k.state}`">{{
              STATE_LABELS[k.state] || k.state
            }}</span>
            <span class="tag">{{ k.scope }}</span>
          </span>
          <span class="key__meta muted mono">{{ k.prefix }}…</span>
          <span class="key__meta muted">
            Created {{ k.created_at }} · expires {{ k.expires_at }} ·
            {{ k.last_used_at ? `last used ${k.last_used_at}` : "never used" }}
          </span>
        </div>
        <div v-if="confirming === k.id" class="row">
          <button
            class="btn btn--danger btn--sm"
            type="button"
            :disabled="busy"
            @click="remove(k.id)"
          >
            Delete key
          </button>
          <button
            class="btn btn--ghost btn--sm"
            type="button"
            @click="confirming = 0"
          >
            Keep
          </button>
        </div>
        <button
          v-else
          class="btn btn--ghost btn--sm"
          type="button"
          :aria-label="`Delete API key ${k.name}`"
          @click="confirming = k.id"
        >
          Delete
        </button>
      </li>
    </ul>
    <p v-else-if="!creating && !issued" class="muted">You have no API keys.</p>
    <p v-if="atLimit && !loading" class="muted limit">
      You have the maximum of {{ max }} keys. Delete one to create another.
    </p>
  </section>
</template>

<style scoped>
.head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-3);
  align-items: center;
  justify-content: space-between;
  margin-bottom: var(--s-3);
}
.section-title {
  font-size: 1.05rem;
}
.body {
  margin: 0 0 var(--s-4);
  font-size: 0.92rem;
}
.row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-2);
}

.issued {
  display: grid;
  gap: var(--s-3);
  margin-bottom: var(--s-4);
  padding: var(--s-4);
  border: 1px solid var(--border-strong);
  border-left: 3px solid var(--warn);
  border-radius: var(--radius-sm);
  background: var(--bg);
}
.issued__title {
  margin: 0;
}
.issued__token {
  display: block;
  padding: var(--s-3);
  overflow-wrap: anywhere;
  font-size: 0.85rem;
  border-radius: var(--radius-sm);
  background: var(--surface-2);
  user-select: all;
}
.usage {
  margin: 0;
  font-size: 0.8rem;
  overflow-wrap: anywhere;
}

.create {
  margin-bottom: var(--s-4);
}
.scopes {
  margin: 0;
  padding: 0;
  border: 0;
  display: grid;
  gap: var(--s-2);
}
.scope {
  display: flex;
  gap: var(--s-2);
  align-items: flex-start;
  min-height: var(--tap);
  padding: var(--s-2) var(--s-3);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  font-size: 0.9rem;
  cursor: pointer;
}
.scope:has(input:checked) {
  border-color: var(--border-strong);
  background: var(--surface-2);
}
.scope input {
  margin-top: 3px;
}

.keys {
  list-style: none;
  margin: 0;
  padding: 0;
}
.key {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--s-3) 0;
  border-top: 1px solid var(--border);
}
.key__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.key__name {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-2);
  align-items: center;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.key__meta {
  font-size: 0.8rem;
}
.tag {
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--text-dim);
  background: var(--surface-3);
}
.tag--active {
  color: var(--ok);
  background: rgba(61, 220, 132, 0.14);
}
.tag--expired,
.tag--disabled {
  color: var(--warn);
  background: rgba(255, 200, 87, 0.1);
}
.limit {
  margin: var(--s-3) 0 0;
  font-size: 0.85rem;
}
</style>
