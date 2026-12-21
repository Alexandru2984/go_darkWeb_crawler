// Checks the public, indexable part of a production build: the landing page,
// crawler directives, structured data and security.txt. Run after `vite build`:
//   node scripts/check-public-site.mjs dist
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

const dist = process.argv[2] || "dist";
const ORIGIN = "https://go.micutu.com";
const failures = [];
const check = (ok, message) => {
  if (!ok) failures.push(message);
};
const read = (path) => {
  const file = join(dist, path);
  if (!existsSync(file)) {
    failures.push(`${path} is missing from the build`);
    return "";
  }
  return readFileSync(file, "utf8");
};
const meta = (html, attr, name) =>
  html.match(
    new RegExp(`<meta\\s+${attr}="${name}"\\s+content="([^"]*)"`),
  )?.[1];

// The dashboard shell must stay out of search results.
const shell = read("index.html");
check(
  /<meta name="robots" content="noindex/.test(shell),
  "index.html must be noindex",
);
check(
  shell.includes('rel="manifest"'),
  "index.html must link the web manifest",
);

// The landing page is the one indexable page.
const about = read("about/index.html");
check(!/noindex/.test(about), "about/index.html must be indexable");
check(
  about.includes(`<link rel="canonical" href="${ORIGIN}/about/"`),
  "about page needs its canonical URL",
);
for (const [attr, name] of [
  ["name", "description"],
  ["property", "og:title"],
  ["property", "og:description"],
  ["property", "og:image"],
  ["name", "twitter:card"],
]) {
  check(meta(about, attr, name), `about page is missing ${name}`);
}
const ogImage = meta(about, "property", "og:image") || "";
check(
  ogImage.startsWith(`${ORIGIN}/`) &&
    existsSync(join(dist, ogImage.slice(ORIGIN.length))),
  `og:image ${ogImage} is not in the build`,
);
// Everything the page loads comes from this origin: no third-party requests.
for (const [, url] of about.matchAll(
  /<(?:script|link|img)\b[^>]*\b(?:src|href)="([^"]+)"/g,
)) {
  check(
    !/^(https?:)?\/\//.test(url) || url.startsWith(`${ORIGIN}/`),
    `about page loads a third-party resource: ${url}`,
  );
}
const blocks = [
  ...about.matchAll(
    /<script type="application\/ld\+json">([\s\S]*?)<\/script>/g,
  ),
];
check(blocks.length > 0, "about page has no structured data");
for (const [, json] of blocks) {
  try {
    const items = [].concat(JSON.parse(json));
    check(
      items.every(
        (item) => item["@context"] === "https://schema.org" && item["@type"],
      ),
      "structured data needs @context and @type",
    );
  } catch (err) {
    failures.push(`structured data is not valid JSON: ${err.message}`);
  }
}

const robots = read("robots.txt");
check(
  /^Disallow: \/api\/$/m.test(robots),
  "robots.txt must keep crawlers out of /api/",
);
check(
  robots.includes(`Sitemap: ${ORIGIN}/sitemap.xml`),
  "robots.txt must point at the sitemap",
);

const sitemap = read("sitemap.xml");
const locs = [...sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1]);
check(locs.length > 0, "sitemap.xml lists no URLs");
for (const loc of locs) {
  check(loc.startsWith(`${ORIGIN}/`), `sitemap URL outside the site: ${loc}`);
  const path = loc.slice(ORIGIN.length);
  check(
    existsSync(join(dist, path.endsWith("/") ? `${path}index.html` : path)),
    `sitemap URL has no page in the build: ${loc}`,
  );
}

// RFC 9116: Contact and Expires are required, and an expired file is invalid.
// Failing 30 days early turns the expiry into a reminder instead of an outage.
const securityTxt = read(".well-known/security.txt");
check(/^Contact: /m.test(securityTxt), "security.txt needs a Contact");
const expires = Date.parse(securityTxt.match(/^Expires: (.+)$/m)?.[1] || "");
check(Number.isFinite(expires), "security.txt needs an Expires date");
check(
  expires - Date.now() > 30 * 24 * 3600 * 1000,
  "security.txt expires within 30 days: renew it",
);

try {
  const manifest = JSON.parse(read("manifest.json") || "{}");
  check(
    manifest.name && manifest.start_url,
    "manifest.json needs name and start_url",
  );
  for (const icon of manifest.icons || []) {
    check(
      existsSync(join(dist, icon.src)),
      `manifest icon missing: ${icon.src}`,
    );
  }
} catch (err) {
  failures.push(`manifest.json is not valid JSON: ${err.message}`);
}

if (failures.length) {
  console.error(`Public site checks failed:\n- ${failures.join("\n- ")}`);
  process.exit(1);
}
console.log("Public site checks passed.");
