// Command palette and keyboard shortcuts. Pure functions, so ranking and key
// handling are unit-tested without a browser.

/** Pages reachable from the palette, with their "g then key" shortcut. */
export const PAGES = [
  { to: "/", label: "Dashboard", key: "d", keywords: "home list map graph" },
  { to: "/insights", label: "Insights", key: "i", keywords: "charts stats" },
  { to: "/queue", label: "Queue", key: "q", keywords: "jobs pending pause" },
  { to: "/collections", label: "Collections", key: "c", keywords: "tags" },
  { to: "/bookmarks", label: "Bookmarks", key: "b", keywords: "saved notes" },
  { to: "/changes", label: "Changes", key: "w", keywords: "watch alerts" },
  {
    to: "/security",
    label: "Account security",
    key: "s",
    keywords: "password two-factor sessions api keys",
  },
  {
    to: "/privacy",
    label: "Privacy",
    key: "p",
    keywords: "export delete data",
  },
  {
    to: "/admin",
    label: "Administration",
    key: "a",
    keywords: "users blacklist",
    admin: true,
  },
];

const ONION_V3 =
  /^(?:https?:\/\/)?[a-z2-7]{56}\.onion(?::\d{1,5})?(?:\/\S*)?$/i;

/** True when text is a v3 onion address, with or without scheme and path. */
export function looksLikeOnion(text) {
  return ONION_V3.test(text.trim());
}

/** Adds http:// when missing, the scheme the crawler and API expect. */
export function withScheme(text) {
  const t = text.trim();
  return /^https?:\/\//i.test(t) ? t : `http://${t}`;
}

/**
 * Builds the command list for a query. Navigation always appears; actions
 * that take the query as input appear once there is one.
 */
export function buildCommands(query, { isAdmin = false } = {}) {
  const q = query.trim();
  const commands = [];
  if (q && looksLikeOnion(q)) {
    commands.push(
      {
        id: "inspect",
        kind: "inspect",
        label: "Open the crawl record",
        detail: withScheme(q),
      },
      {
        id: "crawl",
        kind: "crawl",
        label: "Crawl this address",
        detail: withScheme(q),
      },
    );
  }
  if (q) {
    commands.push({
      id: "search",
      kind: "search",
      label: `Search your graph for “${q.length > 40 ? `${q.slice(0, 39)}…` : q}”`,
      detail: "Full-text search",
    });
  }
  for (const page of PAGES) {
    if (page.admin && !isAdmin) continue;
    commands.push({
      id: `go:${page.to}`,
      kind: "go",
      label: page.label,
      to: page.to,
      shortcut: `g ${page.key}`,
      keywords: page.keywords,
    });
  }
  if (!q || !looksLikeOnion(q)) {
    commands.push({
      id: "crawl-new",
      kind: "crawl",
      label: "Crawl a new address",
      detail: "",
    });
  }
  return rank(commands, q);
}

/** Score of a command for a query: lower is better, null hides it. */
function score(command, q) {
  if (command.kind !== "go" && command.id !== "crawl-new") return -1;
  if (!q) return 0;
  const label = command.label.toLowerCase();
  const needle = q.toLowerCase();
  if (label.startsWith(needle)) return 1;
  if (label.split(/\s+/).some((w) => w.startsWith(needle))) return 2;
  if (label.includes(needle)) return 3;
  if ((command.keywords || "").split(/\s+/).some((w) => w.startsWith(needle)))
    return 4;
  let i = 0;
  for (const c of label) if (c === needle[i]) i++;
  return i === needle.length ? 5 : null;
}

function rank(commands, q) {
  return commands
    .map((c, order) => ({ c, s: score(c, q), order }))
    .filter((x) => x.s !== null)
    .sort((a, b) => a.s - b.s || a.order - b.order)
    .map((x) => x.c);
}

/** True when a keystroke belongs to a text field rather than to the page. */
export function isTypingTarget(el) {
  if (!el || el.nodeType !== 1) return false;
  if (el.isContentEditable) return true;
  const tag = el.tagName;
  if (tag === "TEXTAREA" || tag === "SELECT") return true;
  if (tag !== "INPUT") return false;
  const type = (el.getAttribute("type") || "text").toLowerCase();
  return ![
    "checkbox",
    "radio",
    "button",
    "submit",
    "reset",
    "range",
    "color",
    "file",
  ].includes(type);
}

/**
 * Tracks "g then key" sequences. feed() returns the page path to open, or ""
 * when the keystroke completes nothing. A sequence expires after `timeoutMs`.
 */
export function createSequence({
  isAdmin = () => false,
  timeoutMs = 1200,
  now = () => Date.now(),
} = {}) {
  let armed = false;
  let armedAt = 0;
  return {
    feed(key) {
      const k = key.toLowerCase();
      if (armed && now() - armedAt <= timeoutMs) {
        armed = false;
        const page = PAGES.find((p) => p.key === k && (!p.admin || isAdmin()));
        return page ? page.to : "";
      }
      armed = k === "g";
      armedAt = now();
      return "";
    },
    reset() {
      armed = false;
    },
  };
}
