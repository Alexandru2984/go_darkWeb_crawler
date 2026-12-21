<script setup>
import { computed } from "vue";
import { useRouter } from "vue-router";
import { session, isLoggedIn, isAdmin, signOut } from "../stores/session.js";
import { unseenChanges } from "../stores/changes.js";
import StatusBar from "./StatusBar.vue";
import { paletteOpen } from "../stores/palette.js";

const modKey = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform || "")
  ? "⌘"
  : "Ctrl";

const props = defineProps({ open: { type: Boolean, default: false } });
const emit = defineEmits(["update:open"]);

const router = useRouter();
const open = computed({
  get: () => props.open,
  set: (v) => emit("update:open", v),
});

const links = computed(() => [
  { to: "/", label: "Dashboard" },
  { to: "/insights", label: "Insights" },
  { to: "/queue", label: "Queue" },
  { to: "/collections", label: "Collections" },
  { to: "/bookmarks", label: "Bookmarks" },
  { to: "/changes", label: "Changes", badge: unseenChanges },
  { to: "/security", label: "Security" },
  { to: "/privacy", label: "Privacy" },
  ...(isAdmin.value ? [{ to: "/admin", label: "Admin" }] : []),
]);

const handleSignOut = async () => {
  await signOut();
  router.push({ name: "login" });
};
</script>

<template>
  <header class="header">
    <div class="header__inner">
      <RouterLink to="/" class="brand">
        <span class="brand__mark" aria-hidden="true">🕷️</span>
        <span class="brand__text">
          <span class="brand__name">Onion Spider</span>
          <span class="brand__tag">Deep web explorer</span>
        </span>
      </RouterLink>

      <button
        v-if="isLoggedIn"
        class="palette-toggle"
        type="button"
        aria-keyshortcuts="Control+K Meta+K"
        @click="paletteOpen = true"
      >
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
          <circle
            cx="11"
            cy="11"
            r="6.5"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
          />
          <path
            d="m16 16 4.5 4.5"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
          />
        </svg>
        <span class="sr-only">Open the command palette</span>
        <kbd class="palette-toggle__hint" aria-hidden="true"
          >{{ modKey }} K</kbd
        >
      </button>

      <!-- The drawer toggle is only meaningful on small screens, where the nav
           collapses. aria-expanded/aria-controls keep it announced correctly. -->
      <button
        v-if="isLoggedIn"
        class="drawer-toggle"
        type="button"
        :aria-expanded="open"
        aria-controls="primary-nav"
        @click="open = !open"
      >
        <span class="sr-only">{{ open ? "Close menu" : "Open menu" }}</span>
        <span
          class="drawer-toggle__bars"
          :class="{ 'is-open': open }"
          aria-hidden="true"
        >
          <span></span><span></span><span></span>
        </span>
      </button>

      <nav
        v-if="isLoggedIn"
        id="primary-nav"
        class="nav"
        :class="{ 'nav--open': open }"
      >
        <RouterLink
          v-for="link in links"
          :key="link.to"
          :to="link.to"
          class="nav__link"
        >
          {{ link.label }}
          <!-- The count is in the accessible name too, not only the visual
               badge: "Changes, 3 unread" is what a screen reader should say. -->
          <span v-if="link.badge?.value" class="nav__badge">
            <span aria-hidden="true">{{
              link.badge.value > 99 ? "99+" : link.badge.value
            }}</span>
            <span class="sr-only">, {{ link.badge.value }} unread</span>
          </span>
        </RouterLink>
        <span class="nav__user" :title="session.email">{{
          session.email
        }}</span>
        <button
          class="btn btn--ghost btn--sm nav__signout"
          type="button"
          @click="handleSignOut"
        >
          Sign out
        </button>
      </nav>
    </div>

    <StatusBar v-if="isLoggedIn" />
  </header>
</template>

<style scoped>
.header {
  border-bottom: 1px solid var(--border);
  background: var(--bg);
  position: sticky;
  top: 0;
  z-index: 20;
}

.header__inner {
  display: flex;
  align-items: center;
  gap: var(--s-4);
  flex-wrap: wrap;
  width: 100%;
  max-width: var(--content-max);
  margin: 0 auto;
  padding: var(--s-3) var(--s-4);
}

.brand {
  display: flex;
  align-items: center;
  gap: var(--s-3);
  color: inherit;
  text-decoration: none;
  margin-right: auto;
  min-height: var(--tap);
}
.brand:hover {
  text-decoration: none;
}
.brand__mark {
  font-size: 1.6rem;
  line-height: 1;
}
.brand__text {
  display: flex;
  flex-direction: column;
}
.brand__name {
  color: var(--accent);
  font-size: 1.25rem;
  font-weight: 800;
  letter-spacing: -0.03em;
}
.brand__tag {
  color: var(--text-faint);
  font-size: 0.68rem;
  text-transform: uppercase;
  letter-spacing: 0.16em;
  font-weight: 600;
}

.palette-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--s-2);
  min-width: var(--tap);
  height: var(--tap);
  padding: 0 var(--s-3);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--surface-2);
  color: var(--text-dim);
  cursor: pointer;
}
.palette-toggle:hover {
  color: var(--text);
}
.palette-toggle__hint {
  display: none;
  font: 600 0.7rem/1 var(--mono);
  color: var(--text-faint);
}
@media (min-width: 720px) {
  .palette-toggle__hint {
    display: inline;
  }
}

.drawer-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--tap);
  height: var(--tap);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--surface-2);
  cursor: pointer;
}
.drawer-toggle__bars {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 18px;
}
.drawer-toggle__bars span {
  height: 2px;
  background: var(--text);
  border-radius: 2px;
  transition:
    transform 0.18s ease,
    opacity 0.18s ease;
}
.drawer-toggle__bars.is-open span:nth-child(1) {
  transform: translateY(6px) rotate(45deg);
}
.drawer-toggle__bars.is-open span:nth-child(2) {
  opacity: 0;
}
.drawer-toggle__bars.is-open span:nth-child(3) {
  transform: translateY(-6px) rotate(-45deg);
}

/* Mobile first: the nav is a stacked drawer, hidden until toggled. */
.nav {
  display: none;
  width: 100%;
  flex-direction: column;
  gap: var(--s-1);
  padding-top: var(--s-3);
}
.nav--open {
  display: flex;
}

.nav__link {
  display: flex;
  align-items: center;
  gap: var(--s-2);
  min-height: var(--tap);
  padding: 0 var(--s-3);
  border-radius: var(--radius-sm);
  color: var(--text-dim);
  font-weight: 600;
}

.nav__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  height: 20px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  background: var(--accent);
  color: #0a0a0a;
  font-size: 0.7rem;
  font-weight: 800;
  line-height: 1;
}
.nav__link:hover {
  background: var(--surface-2);
  color: var(--text);
  text-decoration: none;
}
.nav__link.router-link-exact-active {
  color: var(--text);
  background: var(--surface-3);
}

.nav__user {
  display: flex;
  align-items: center;
  min-height: var(--tap);
  padding: 0 var(--s-3);
  color: var(--link);
  font-size: 0.85rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav__signout {
  align-self: flex-start;
  margin: var(--s-1) var(--s-3) var(--s-2);
}

/* Keep the drawer until the expanded navigation has room. Long account names
   can wrap the wide layout without hiding the sign-out control. */
@media (min-width: 1200px) {
  .drawer-toggle {
    display: none;
  }
  .nav {
    display: flex;
    flex-direction: row;
    flex-wrap: wrap;
    max-width: 100%;
    min-width: 0;
    align-items: center;
    width: auto;
    gap: var(--s-2);
    padding-top: 0;
  }
  .nav__user {
    max-width: 200px;
  }
  .nav__signout {
    align-self: auto;
    margin: 0;
  }
}

/* Nine links, the account and Sign out only share one row from about 1440px;
   below that, tighten the links rather than wrap Sign out onto a third row. */
@media (min-width: 1200px) and (max-width: 1439px) {
  .nav {
    gap: var(--s-1);
  }
  .nav__link {
    padding: 0 var(--s-2);
  }
  .nav__user {
    max-width: 150px;
  }
}
</style>
