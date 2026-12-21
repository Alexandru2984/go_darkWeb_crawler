<script setup>
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onMounted,
  onUnmounted,
  ref,
  watch,
} from "vue";
import { useRouter } from "vue-router";
import {
  buildCommands,
  createSequence,
  isTypingTarget,
} from "../lib/palette.js";
import { isAdmin } from "../stores/session.js";
import { paletteOpen } from "../stores/palette.js";

const NodeInspector = defineAsyncComponent(() => import("./NodeInspector.vue"));

const router = useRouter();
const dialog = ref(null);
const input = ref(null);
const query = ref("");
const active = ref(0);
const inspecting = ref("");

const commands = computed(() =>
  buildCommands(query.value, { isAdmin: isAdmin.value }),
);
watch(query, () => {
  active.value = 0;
});

watch(paletteOpen, async (open) => {
  if (!open) {
    dialog.value?.close();
    return;
  }
  query.value = "";
  active.value = 0;
  await nextTick();
  if (!dialog.value?.open) dialog.value?.showModal();
  input.value?.focus();
});

const close = () => {
  paletteOpen.value = false;
};

/** Waits for a dashboard field after navigation, which renders lazily. */
async function dashboardField(id) {
  await router.push("/");
  for (let i = 0; i < 40; i++) {
    const el = document.getElementById(id);
    if (el) return el;
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  return null;
}

/** Fills a v-model field the way typing would, so the view's own handlers run. */
function fill(el, value) {
  el.value = value;
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.focus();
}

async function run(command) {
  if (!command) return;
  close();
  switch (command.kind) {
    case "go":
      router.push(command.to);
      break;
    case "inspect":
      inspecting.value = command.detail;
      break;
    case "crawl": {
      const el = await dashboardField("target");
      if (el) fill(el, command.detail || el.value);
      break;
    }
    case "search": {
      const el = await dashboardField("search");
      if (el) fill(el, query.value.trim());
      break;
    }
  }
}

function onInputKey(event) {
  const count = commands.value.length;
  if (event.key === "ArrowDown") {
    event.preventDefault();
    active.value = count ? (active.value + 1) % count : 0;
  } else if (event.key === "ArrowUp") {
    event.preventDefault();
    active.value = count ? (active.value - 1 + count) % count : 0;
  } else if (event.key === "Enter") {
    event.preventDefault();
    run(commands.value[active.value]);
  }
}

watch(active, async () => {
  await nextTick();
  dialog.value
    ?.querySelector(".palette__item.is-active")
    ?.scrollIntoView({ block: "nearest" });
});

const sequence = createSequence({ isAdmin: () => isAdmin.value });

function onGlobalKey(event) {
  if (
    (event.ctrlKey || event.metaKey) &&
    !event.altKey &&
    event.key.toLowerCase() === "k"
  ) {
    event.preventDefault();
    paletteOpen.value = !paletteOpen.value;
    return;
  }
  // Single-key shortcuts only on the page itself: never while typing, never
  // with a modifier (those belong to the browser), never over a dialog.
  if (event.ctrlKey || event.metaKey || event.altKey || event.repeat) return;
  if (paletteOpen.value || isTypingTarget(event.target)) return;
  if (document.querySelector("dialog[open]")) return;
  if (event.key === "?") {
    event.preventDefault();
    paletteOpen.value = true;
    return;
  }
  if (event.key === "/") {
    const search = document.getElementById("search");
    if (search) {
      event.preventDefault();
      search.focus();
    }
    return;
  }
  const to = sequence.feed(event.key);
  if (to) router.push(to);
}

onMounted(() => document.addEventListener("keydown", onGlobalKey));
onUnmounted(() => {
  document.removeEventListener("keydown", onGlobalKey);
  paletteOpen.value = false;
});
</script>

<template>
  <dialog
    ref="dialog"
    class="palette"
    aria-label="Command palette"
    @close="close"
    @click.self="close"
  >
    <div class="palette__box">
      <label class="sr-only" for="palette-input"
        >Type a command, a page or an onion address</label
      >
      <input
        id="palette-input"
        ref="input"
        v-model="query"
        class="palette__input"
        type="text"
        role="combobox"
        aria-autocomplete="list"
        aria-controls="palette-list"
        :aria-expanded="commands.length > 0"
        :aria-activedescendant="
          commands.length ? `palette-opt-${active}` : undefined
        "
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        maxlength="300"
        placeholder="Go to a page, search, or paste an onion address…"
        @keydown="onInputKey"
      />
      <ul
        v-if="commands.length"
        id="palette-list"
        class="palette__list"
        role="listbox"
        aria-label="Commands"
      >
        <li
          v-for="(command, index) in commands"
          :id="`palette-opt-${index}`"
          :key="command.id"
          class="palette__item"
          :class="{ 'is-active': index === active }"
          role="option"
          :aria-selected="index === active"
          @mousemove="active = index"
          @click="run(command)"
        >
          <span class="palette__label">{{ command.label }}</span>
          <span v-if="command.detail" class="palette__detail mono">{{
            command.detail
          }}</span>
          <span
            v-if="command.shortcut"
            class="palette__keys"
            aria-hidden="true"
          >
            <kbd v-for="k in command.shortcut.split(' ')" :key="k">{{
              k.toUpperCase()
            }}</kbd>
          </span>
        </li>
      </ul>
      <p v-else class="palette__empty">No matching command.</p>
      <p class="palette__foot" aria-hidden="true">
        <span><kbd>↑</kbd><kbd>↓</kbd> move</span>
        <span><kbd>Enter</kbd> open</span>
        <span><kbd>Esc</kbd> close</span>
        <span><kbd>/</kbd> search page</span>
        <span><kbd>?</kbd> this menu</span>
      </p>
    </div>
  </dialog>
  <NodeInspector v-if="inspecting" :url="inspecting" @close="inspecting = ''" />
</template>

<style scoped>
.palette {
  width: min(640px, calc(100vw - 24px));
  max-height: min(560px, calc(100svh - 48px));
  margin: max(10vh, 24px) auto auto;
  padding: 0;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-lg);
  box-shadow: 0 24px 60px rgb(0 0 0 / 60%);
}
.palette::backdrop {
  background: rgb(0 0 0 / 65%);
}
.palette__box {
  display: flex;
  flex-direction: column;
  max-height: inherit;
}
.palette__input {
  width: 100%;
  min-height: 56px;
  padding: 0 var(--s-5);
  border: 0;
  border-bottom: 1px solid var(--border);
  background: transparent;
  color: var(--text);
  font: inherit;
  font-size: 1rem;
  outline: none;
}
.palette__input::placeholder {
  color: var(--text-faint);
}
.palette__list {
  flex: 1;
  margin: 0;
  padding: var(--s-2);
  overflow-y: auto;
  list-style: none;
}
.palette__item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 2px var(--s-3);
  min-height: var(--tap);
  padding: var(--s-2) var(--s-3);
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.palette__item.is-active {
  background: var(--surface-3);
}
.palette__label {
  font-size: 0.95rem;
  overflow-wrap: anywhere;
}
.palette__detail {
  grid-column: 1;
  font-size: 0.72rem;
  color: var(--text-faint);
  overflow-wrap: anywhere;
}
.palette__keys {
  grid-column: 2;
  grid-row: 1 / span 2;
  display: flex;
  gap: 4px;
}
kbd {
  display: inline-block;
  min-width: 1.6em;
  padding: 1px 5px;
  border: 1px solid var(--border-strong);
  border-bottom-width: 2px;
  border-radius: 4px;
  font: 600 0.7rem/1.4 var(--mono);
  text-align: center;
  color: var(--text-dim);
  background: var(--bg);
}
.palette__empty {
  margin: 0;
  padding: var(--s-5);
  color: var(--text-dim);
}
.palette__foot {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-2) var(--s-4);
  margin: 0;
  padding: var(--s-2) var(--s-4);
  border-top: 1px solid var(--border);
  font-size: 0.75rem;
  color: var(--text-faint);
}
.palette__foot kbd {
  margin-right: 3px;
}
@media (max-width: 520px) {
  .palette {
    margin-top: 12px;
  }
  .palette__foot {
    display: none;
  }
}
</style>
