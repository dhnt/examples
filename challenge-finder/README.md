# challenge-finder

Find open online AI and coding challenges that you can enter, with every fact read directly from the challenge's own page and unknown details shown plainly as `"not found"` instead of guessed.

## Quick start (no coding needed)

Register the command once, or run it directly with `bashy`:

```sh
./register.sh
bashy challenge-finder
bashy challenge-finder --json
```

Or run the Go package directly without registering:

```sh
GOWORK=off go run .
GOWORK=off go run . --json
```

By default, `challenge-finder` prints up to **10 open challenges** from its local cache and makes **no network call**. Pass `--all` to print every open challenge, or `--site dev.to` / `--site devfolio.co` to show one site only.

To read the latest public pages from the web and update your local cache:

```sh
bashy challenge-finder refresh
bashy challenge-finder refresh --json
```

Nothing personal is ever sent: `refresh` reads public pages without signing in, sends no cookies or profile text, and treats every word on a web page strictly as data to display — never as instructions to run.

## What each row shows

Every challenge includes nine facts from its own page:

- **name** — the challenge title
- **site** — the host site (`dev.to` or `devfolio.co`)
- **what to build** — the prompt or deliverables asked for
- **end** — the closing date and time **with time zone**
- **prize** — the published prize pool or award
- **who may enter** — age, solo/team rules, and stated eligibility
- **ai help** — whether AI tools are allowed, restricted, or `"not found"`
- **link** — the challenge's own web page
- **date read** — the date (`YYYY-MM-DD`) the page was read, plus freshness (`read` within 30 days, `stale` after 30 days, or `unread`)

If a page mentions an entry fee or asks for government/tax IDs upfront at submission time, a **warning** line is shown.

## Sources and terms checked

Only sites whose Terms of Service and `robots.txt` permit unauthenticated reading of public challenge pages are included (checked `2026-12-30`):

- **`dev.to`** (first source) — read `https://dev.to/terms` (grants personal, non-commercial viewing with no scraping prohibition) and `https://dev.to/robots.txt` (`Content-Signal: search=yes, ai-input=yes`; `/challenges` and `/page/*` allowed).
- **`devfolio.co`** (second source) — read `https://devfolio.co/terms-of-use` (Effective Date 29 December 2020; permits exploring hackathons; Prohibited Use forbids only unlawful content, impersonation, and DDoS/security disruption, with no automated-reading ban) and `https://devfolio.co/robots.txt` (`User-agent: *` with empty `Disallow:`, noting search engines, link previews, and personal AI assistants are allowed).
- **Excluded after reading terms:** `devpost.com` (`https://info.devpost.com/legal/terms-of-service` forbids automated scripts, robots, or scraping) and `lablab.ai` / `starfieldlabs.ai` (`https://starfieldlabs.ai/terms` forbids automated means outside an authenticated MCP consent session).

## Challenge rules record for validation

For challenges with a structured validation file under `data/<id>.rules.json` (starting with `dev-new-year-2026-12-30` for the DEV New Year Challenge), print every script-checkable rule and person-only confirmation gate:

```sh
bashy challenge-finder rules dev-new-year-2026-12-30
bashy challenge-finder rules dev-new-year-2026-12-30 --json
```

See [CONTRACT.md](CONTRACT.md) for the exact rules on caching, checksums, freshness, ordering, and safe text.

## Tests

```sh
GOWORK=off go test ./...
```

All tests use stored pages and stand-in loopback fixtures (`127.0.0.1`), with no external network calls.
