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

Each row has nine fields. Bundled rows use independent factual notes; live refresh uses source-link fallbacks for descriptive fields:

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

## Sources, provenance and reuse limits

The bundled records contain independently written factual notes from previously recorded challenge information, plus source links and machine-readable dates/constraints. Their original `date_read` values remain historical; this rewrite does not claim a fresh fact check. Event names, required tags/headings and literal template-attribution fields are retained only where needed to identify a challenge or interoperate with its submission format.

DEV terms: https://dev.to/terms (section2). Devfolio terms: https://devfolio.co/terms-of-use. A personal reading allowance is not a redistribution licence. A robots directive also does not grant copyright permission. Provider page prose, fetched HTML and claims of reuse clearance are **excluded pending rights review**. Prior functional acceptance of the parser does not settle those rights. The bundled factual notes are not a complete legal or eligibility decision; follow each source link for authoritative conditions.

Explicit personal `refresh` remains available. It retains source identifiers, deadlines and known/unknown status, but replaces extracted project, award, eligibility and AI-policy paragraphs with fixed source-link fallback text before saving the cache. Fee/ID warnings remain generic warnings. This loses descriptive detail deliberately rather than guessing an independent interpretation. Reading a page does not authorize redistributing any old cache or transcript containing its prose. Existing user caches are not silently rewritten; review or replace them before sharing. Review current access terms separately before using a provider.

The adapters are DEV and Devfolio; Devpost and lablab.ai/starfieldlabs.ai are not implemented sources here. See `data/challenges.meta.json` for provenance boundaries. No provider content was downloaded for this rewrite.

Every HTML file under `testdata/` is a newly authored synthetic parser fixture, not a captured provider page. Some route names, DOM selectors and embedded-JSON keys imitate adapter interfaces; all event prose is invented. The Devfolio fixtures and older source-like regression sentences were rewritten too. Synthetic fixtures are not evidence of a current provider contract or permission.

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

All tests use synthetic pages and stand-in loopback fixtures (`127.0.0.1`), with no external network calls.
