# Security and product review — 2026-12-21

| | |
| --- | --- |
| Scope | Whole repository (`backend/`, `frontend/`, `deploy/`, `.github/`), the production host configuration for `go.micutu.com` and its onion vhost, the production database schema and the GitHub repository settings |
| Base revision | `258eafd` (`origin/main` when the review started) |
| Result revision | the commits listed under [Changes](#changes), on top of the base |
| Method | Manual code review; read-only production checks (journal, `BEGIN READ ONLY` queries, nginx config diff); scanners; integration tests against PostgreSQL; headless-browser checks under the production CSP |
| Deployment | Deployed to `go.micutu.com` and the onion vhost on 2026-12-21; see [Deployment record](#deployment-record) |

## Summary

The application's security design held up: authentication, CSRF, SQL,
tenant isolation, TOTP and session handling were sound and no exploitable
vulnerability was found in them. The serious problems were in **data
integrity**. The crawler wrote text PostgreSQL rejects, and the production
schema had drifted from the migrations. Together they lost about 1,400 page
saves and left 282 pages stuck. Smaller defects covered exports, tablet
layout, CI supply chain and repository settings. All of them are fixed in the
repository except the items marked as operator actions.

The review also added features; their security design is recorded in
[New features](#new-features-security-design).

## Findings

Severity reflects impact on this deployment. "Fixed" means fixed and
verified in the repository; production picks it up on deploy.

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| 1 | High | Scraped text was not valid UTF-8 and titles exceeded the production column width, so page saves failed | Fixed `4687e07`, `89f7fbf` |
| 2 | Medium | Production schema drifted from the migrations | Fixed `89f7fbf` (migration 13) |
| 3 | Medium | PDF exports printed accented titles as mojibake; failed exports were sent as truncated files with HTTP 200 | Fixed `f2e1e91` |
| 4 | Medium | `main` is unprotected: force-push and deletion are possible and CI is not required | Fixed: branch protection applied after the push |
| 5 | Low | CI actions were referenced by mutable major tags, `actions/checkout` persisted the token, jobs had no time limit, and CI ran PostgreSQL 16 against production 18 | Fixed `e8b5884` |
| 6 | Low | Private vulnerability reporting was disabled although `SECURITY.md` names it as the preferred channel | Fixed: enabled |
| 7 | Low | Anonymous page loads always called `/api/auth/me` and logged a 401 | Fixed `a493845` |
| 8 | Low | At tablet widths the whole page scrolled sideways by 139 px | Fixed `c964f68` |
| 9 | Low | Known dependency advisories in five open Dependabot PRs, including an npm `semver` ReDoS | Fixed by merging #5, #19, #20, #21, #22 |
| 10 | Low | The favicon was the Vite template logo; a `public/icons.svg` template sprite shipped unused | Fixed `cc7edb9` |
| 11 | Info | Cloudflare injects a Web Analytics beacon and NEL/Report-To headers | Accepted by the operator; the CSP keeps blocking the beacon |
| 12 | Info | 28 open CodeQL alerts after the post-push scan (26 `go/log-injection`, 1 `go/email-injection`, 1 `go/weak-sensitive-data-hashing`) | False positives, each dismissed with its justification; 0 open |
| 13 | Info | A copy of the backend secrets file sits in the working tree | Fixed: deleted; its mail account no longer exists |
| 14 | Info | Commits are authored with a hostname-derived e-mail address | Fixed: identity set and this review's commits re-authored |
| 15 | Info | Hashed assets were cached for only 4 hours | Fixed `b0007df` |

### 1. Unstorable scraped text (High)

**Evidence.** The API journal on the production host contained 810
`invalid byte sequence for encoding "UTF8"` and 591
`value too long for type character varying(255)` save failures. A read-only
query found 278 nodes in `failed` and 4 in `pending` with
`last_failure_code = 'storage'`.

**Cause.**
- `scrapePage` read the body without decoding the declared charset, so
  windows-1251 and ISO-8859-1 pages produced invalid UTF-8.
- NUL bytes were never removed.
- Titles were truncated by bytes, which can split a rune, and only to a
  length the production column could not always hold.

**Fix.**
- Bodies are decoded with `golang.org/x/net/html/charset` from the
  `Content-Type` header or `<meta>`, inside the existing 1 MiB limit.
- NUL bytes are stripped and invalid sequences replaced.
- Titles and the `Server` header are cut on rune boundaries to their column
  limits.
- Migration 13 requeues every page that failed with `storage`.

**Verification.** Unit tests for each charset path, NUL removal, the title
cap and rune-safe truncation.

### 2. Production schema drift (Medium)

**Evidence.** A schema-only dump of production showed four differences from
the migrations:
- `nodes.title` was `varchar(255)` while the migrations create `text`.
- `nodes.search_vector` was a generated column, so the trigger the
  migrations rely on never ran.
- A duplicate GIN index, `idx_search_vector` (155 MB, 0 scans), existed
  beside `idx_nodes_search_vector`.
- `idx_nodes_queue` (7.8 MB) was unused.

**Fix.** Migration 13 brings the schema in line with the migrations:
- It drops the generation expression (keeping the stored values) and widens
  the title column.
- It recreates the trigger function, so cached plans see the new column type.
- It drops the two redundant indexes and requeues the storage failures.

Its down migration is a deliberate no-op: restoring the drift would
reintroduce the bug.

**Verification.**
- `TestReconcileLegacySchema` builds the legacy shape, migrates and checks
  the result.
- The migration also ran on a PostgreSQL 18.6 restore of the production
  schema. Full-text search returned results, the requeued row was pending,
  and only one GIN index remained.

### 3. PDF and spreadsheet exports (Medium)

The PDF writer used the core fonts without a code-page translator, so titles
such as `Café Ünïcode` printed as mojibake. When the database cursor failed
mid-export, the handler still sent the partial file with status 200. The
translator is now applied, a 5,000-row cap stops cleanly, and PDF and XLSX
failures answer 500.

**Verification.** A test inflates the PDF streams and finds the cp1252 bytes.
It failed before the fix.

### 4. Unprotected default branch (Medium)

`main` had no branch protection or ruleset, so any token with write access
could force-push or delete it, and merges did not need passing CI. After the
push, and after CI and CodeQL passed on it, `main` got this protection:
- all 13 CI and CodeQL checks required, without requiring branches to be up
  to date;
- force pushes and deletion blocked;
- administrators not enforced, so the owner can still push a fix or recover.

Two required checks carry a toolchain version in their names: `Backend (Go
1.26.12)` and `Frontend (Node 22/24)`. When the CI matrix changes, update the
required checks in the same change, or pull requests wait on a check that no
longer runs.

### 5. CI supply chain (Low)

Actions are now pinned to full commit SHAs, with the version in a comment so
Dependabot keeps updating them. Checkouts no longer persist the token, every
job has a time limit, and the database service is PostgreSQL 18. A new
`Public site checks` step validates the indexable build output (see
[New features](#public-site-and-seo)).

### 11. Cloudflare-injected beacon and NEL (Info, operator action)

Responses through Cloudflare carry `NEL` and `Report-To` headers, and HTML
gets a Web Analytics beacon. The CSP blocks the beacon (a console error on
every page), but its presence contradicts the explicit "no analytics" stance
in `index.html`. NEL also sends network-error reports to Cloudflare. Both are
zone settings and cannot be changed from the repository: disable Web
Analytics / RUM and Network Error Logging for the zone.

The operator kept the zone settings as they are. The beacon and Cloudflare's
other inline script cannot run under `script-src 'self'`. Their hashes change
on every request, so the only way to let them run would be `'unsafe-inline'`,
which would remove the CSP's protection against XSS.

### 12. CodeQL alerts (Info, false positives)

The scan of the pushed revision reported 28 open alerts. Each was checked at
its current line and dismissed as a false positive, with the reason below in
the dismissal comment. No alert is open.

- **`go/log-injection`.** Every flagged sink is a structured `slog` call.
  - Production logs through `slog.JSONHandler`, the default when
    `LOG_FORMAT` is unset, as on the host. It escapes control characters, so
    a value cannot forge a record.
  - The privacy filter additionally replaces `email`, `ip`, `url`, `domain`,
    `to` and query attributes with keyed references.
- **`go/email-injection`.** The recipient is rejected if it contains
  CR, LF or NUL and is parsed with `net/mail`. The subject has CR/LF removed.
  The body is a server-side template with normalized line endings.
- **`go/weak-sensitive-data-hashing`** (new, `hashAPIKey`). The input is a
  256-bit random API key, not a password. There is no dictionary to
  brute-force, and a slow KDF would add an Argon2 computation to every API
  request. SHA-256 is the usual choice for high-entropy tokens.

### 13. Secrets copy in the working tree (Info)

`backend/.env.bak-mailcow-20260816T221809Z` was created on the host outside
this project's tooling. It is mode `0600`, owned by the service user and
matched by `.gitignore` (`.env.bak*`), so it is not exposed or committed.
It is still a second copy of every backend secret. Delete it once it is no
longer needed, and rotate the SMTP password if the mail migration it came
from changed who knows it. It was not opened during this review.

Resolved on 2026-12-21. Only its key names were compared with `.env`: they
differed only in the mail settings, which belonged to the retired self-hosted
mail server. That mail account no longer exists, so there was nothing to
rotate, and the file was deleted. The application and
Alertmanager send through Resend; its SMTP login was confirmed without
sending a message.

### 14. Commit identity (Info)

`git config user.email` is unset on the host, so commits record a
hostname-derived address. Set the intended identity before the next commits;
this review did not change it.

Resolved on 2026-12-21, at the owner's request. The global identity now uses
the address of the owner's GitHub account. The commits of this review were
re-authored with it: the trees are unchanged and the Dependabot commits are
untouched. They were force-pushed with a lease, after briefly lifting the
force-push block; the block was then restored.

## Reviewed and found sound

- **Authentication.**
  - JWT algorithm, issuer, audience and lifetime are pinned; role and
    revocation are read from the database on every request.
  - Per-device sessions; Argon2id password hashing (legacy bcrypt hashes
    still verify) with timing-safe failure paths; TOTP with replay protection and an encrypted, rotatable keyring.
- **CSRF.** Double-submit token compared in constant time, enforced only for
  cookie credentials.
- **SQL.** Every query is parameterized; tenant filters follow the
  `(user_id = $1 OR $2)` pattern with the administrator flag derived from
  the database and the MFA policy.
- **Crawler SSRF.** Only cryptographically valid v3 onion addresses, fetched
  through Tor with a bounded redirect policy and size-limited bodies.
- **Privacy.**
  - Onion addresses travel in POST bodies, never in request lines.
  - Responses are `no-store`.
  - nginx access logs are off, and application logs are pseudonymized.
- **Exposure.** `/metrics` is not reachable from the internet, including
  through path-normalization tricks; PostgreSQL and the API listen on
  loopback only.

## New features: security design

### Insights (`GET /api/insights`)

- Tenant-scoped like every other read; the global view requires
  administrator access with MFA.
- Runs in one read-only, repeatable-read transaction with an 8-second
  statement timeout, so a large graph cannot hold a connection.
- 20 requests per minute per account. Returns host names and titles of
  linked sites, never page text.

### Link explorer (`POST /api/node/links`)

- The address is in the body. A page outside the caller's graph answers 404,
  whether or not another account crawled it.
- Neighbour titles and statuses are joined on the edge owner's rows only, so
  another account's crawl never leaks a title.
- Each list is capped at 50 entries; the totals are counts.

### Personal API keys (migration 14)

- **The key.** `osk_` followed by 32 random bytes. Only the SHA-256 is
  stored; the prefix shown in the list carries 48 of its 256 bits.
- **Reach.** An exact method-and-path allowlist, enforced before routing.
  - `read`: listing, search, record, links, insights, export.
  - `crawl` adds queueing.
  - Every account, session, two-factor, privacy, annotation and
    administration route answers 403.
- **No administrator access.** A key acts as an ordinary account even for an
  administrator, so a leaked key cannot read other tenants.
- **Lifetime.**
  - Creation requires the current password and shares the 10-per-hour
    password-confirmed limit.
  - Expiry is mandatory (7–365 days) and each account holds at most 10 keys.
  - A key is bound to the owner's `token_version`, so a password change, a
    two-factor change or "sign out everywhere" disables every key.
- **Lifecycle records.** Creation, failed creation and deletion go to the
  authentication audit. Keys appear in the personal data export and are
  removed with the account.
- **CSRF.** Not applicable: a key is a header credential, never sent
  automatically by a browser.

### Command palette

Pasted onion addresses open the record dialog or fill the crawl form in
memory; they never reach the URL bar or history. Shortcuts are ignored while
typing in a field, with modifiers, or while a dialog is open.

### Public site and SEO

- **Landing redirect.** nginx sends visitors without an `os_session` cookie
  from `/` to the indexable `/about/` with a relative 302.
  - The dashboard shell stays `noindex`.
  - Cookie presence only selects the page; it grants nothing.
- **Landing metadata.** `/about/` gained Open Graph and Twitter metadata and
  `WebApplication` and `FAQPage` structured data.
  - The structured data are data blocks, so `script-src 'self'` is
    unchanged.
  - The page loads no third-party resource; CI enforces this.
- **Crawl and disclosure files.** `sitemap.xml` has `lastmod`, and
  `/.well-known/security.txt` lists the channels from `SECURITY.md`.
  - CI fails 30 days before `Expires`, so renewal is a reminder, not an
    outage.
- **Installability.** A web manifest without a service worker: nothing from
  the graph is cached for offline use.

## Verification

| Check | Result |
| --- | --- |
| `go test -race ./...` against PostgreSQL | pass |
| `golangci-lint` v2.15.0 | 0 issues |
| `govulncheck` v1.6.0 (source) | no vulnerabilities |
| `npm audit` | 0 vulnerabilities |
| ESLint (`--max-warnings=0`), Vitest | pass (44 tests) |
| `vite build`, public-site checks | pass; entry chunk 47.0 kB gzip, graph chunk 154.8 kB gzip |
| `nginx -t` on scratch copies of both vhosts and the Docker config | pass |
| Landing redirect on a throwaway local nginx | 302 to `/about/` without a session cookie, 200 with one |
| Headless Chromium at 375, 768, 1024, 1200, 1366, 1440 px under the production CSP | no horizontal overflow, no unexpected console errors; palette, link explorer, API-key creation and use exercised end to end |
| Web manifest via DevTools protocol | parsed, no installability errors |

## Changes

The 16 commits after the Dependabot merges, oldest first:

1. `4687e07` Decode page charsets and keep scraped text storable
2. `89f7fbf` Reconcile legacy production schema and requeue lost crawls
3. `f2e1e91` Print accented PDF export titles and fail incomplete exports
4. `a493845` Skip the session probe for anonymous visitors
5. `1ce6328` Add an insights page with graph health and link-hub charts
6. `9d0519a` Explore inbound and outbound links from the crawl record dialog
7. `d67e224` Add scoped personal API keys for scripts and integrations
8. `c964f68` Stop table scrollers from widening the page on tablets
9. `001dc96` Add a command palette and keyboard shortcuts
10. `cc7edb9` Replace the template favicon with an app icon and add a web manifest
11. `a5ff251` Guide new accounts with a getting-started checklist
12. `ec21f6b` Point anonymous visitors at the landing page and enrich its metadata
13. `b0007df` Cache fingerprinted assets for a year and 404 missing ones
14. `e8b5884` Pin CI actions by commit, bound job time and check the public site
15. `505465c` Load the command palette only after sign-in
16. `57e63f8` Document insights, link explorer, palette and API keys

## Deploying

1. **Back up first.** Take a database backup with the existing backup job.
2. **Deploy the API.** Build the API binary and replace the service binary.
   On start it applies migrations 13 and 14.
   - Migration 13 rewrites `nodes.search_vector` metadata and drops 163 MB of
     indexes.
   - It requeues the pages that failed with `storage`.
3. **Deploy the frontend.** Build it and replace `frontend/dist`. The current
   `dist` contains root-owned files, so this needs the same privileges the
   last deployment used.
4. **Update nginx.** Copy `deploy/nginx/onion_spider.conf` and
   `onion_spider_onion.conf` to their live paths, then run `nginx -t` and
   `systemctl reload nginx`.
5. **Check the site.**
   - Anonymous `/` answers 302 to `/about/`, and a signed-in browser still
     gets the dashboard.
   - `/assets/*` carries `Cache-Control: max-age=31536000`.
   - The journal shows no new storage failures.

## Deployment record

Deployed on 2026-12-21 between 18:40 and 18:43 EET, following the steps above.

| Step | What happened |
| --- | --- |
| Backup | `onion-spider-backup.service` run by hand: local copy written, off-site copy verified |
| API | Binary built with `CGO_ENABLED=0 -trimpath`, swapped in and the service restarted. The old process drained its workers; the new one applied migrations 13 and 14 (`migrate_complete version=14 dirty=false`) |
| Frontend | Built beside the live `dist` and swapped in atomically (`mv --exchange -T`), so `dist` was never missing |
| nginx | Both vhosts copied from `deploy/nginx/`, `nginx -t` passed on the full host config, then `systemctl reload nginx` |

Production schema, checked read-only before and after:

| | Before | After |
| --- | --- | --- |
| Migration version | 12 | 14, not dirty |
| `nodes.title` | `varchar(255)` | `text` |
| `nodes.search_vector` | generated column | trigger-maintained column; full-text search answers |
| Duplicate `idx_search_vector` | present | dropped |
| Pages failed with `storage` | 280 (plus 4 pending) | 0; the 276 requeued pages became due at once |
| `api_keys` table | absent | present |

Checked on the live site after the reload:
- Anonymous `/` answers 302 to `/about/`, both on `go.micutu.com` and on the
  onion vhost. With a session cookie, `/` serves the dashboard.
- `/assets/*` carries `Cache-Control: max-age=31536000` and keeps the
  security headers. A missing asset answers 404.
- `/about/` serves the Open Graph tags and image. `security.txt`,
  `manifest.json`, `sitemap.xml` and the new favicon are served.
- Unauthenticated `/api/insights` and `/api/auth/api-keys` answer 401. A
  well-formed but unknown API key answers `Invalid or expired API key`.
- `/login` and `/about/` render at 375 and 1366 px with no horizontal
  overflow and no console error from the application.
- In the first minutes, 47 pages were crawled and saved, with no storage
  failure and no warning or error in the journal.

Cloudflare adds an inline script to proxied pages. The CSP blocks it as
intended and the console reports the block; it does not come from the
application.

### Rollback

The previous binary, `dist` and vhost files were kept on the host. The
previous binary embeds migrations only up to 12, and `golang-migrate` refuses
to start on a database at version 14. Roll back in this order:
1. Stop `onion-spider.service`.
2. Undo migration 14 and reset the version:
   `DROP TABLE api_keys; UPDATE schema_migrations SET version = 12, dirty = false;`
   Migration 13 stays applied, because its down step is intentionally a
   no-op: the previous release works with the normalized schema.
3. Restore the previous binary and start the service.
4. Restore the previous `dist` and vhosts, run `nginx -t`, then reload nginx.

## Repository state after the push

- All five Dependabot pull requests (#5, #19–#22) show as merged; none are
  open.
- CI and CodeQL passed on the pushed head, the first green CI run on `main`
  since 2026-12-14.
- Branch protection is on `main`, private vulnerability reporting is
  enabled, and no code-scanning alert is open.

## Remaining work

- Roadmap stages 1, 2, 7 and the open parts of 3–6 and 8–11 in
  [`production-roadmap.md`](production-roadmap.md), notably passkeys,
  browser/accessibility checks in CI and container image scanning.
