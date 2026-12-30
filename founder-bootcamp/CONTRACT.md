# Founder bootcamp: profile and programs contract

One assertion per case, for the new `profile` and `programs` verbs. The
existing company/patent/funding/launch tracks (README.md) are unchanged by
this contract.

1. `profile` asks ten fixed questions and writes the answers only to
   `$BOOTCAMP_DIR/profile.json`, mode 600; it reads from and writes to no
   other file, makes no network call, and the ten answers are never printed
   to a program's page, sent to a program, or written anywhere outside that
   one file.
2. `programs` and `programs --json` make no network call. They read the
   list cached under `$BOOTCAMP_DIR/cache/programs.json` (seeded, with no
   network, from the pinned copy shipped in `data/programs.json` the first
   time the cache is missing) and the curated `data/checked.json`, both on
   local disk only.
3. `programs refresh` is the only command in this contract that reaches the
   network, and only runs when the founder types it; it fetches a newer
   copy of the public MIT-licensed list, never anything else, and never
   sends the profile, `data/checked.json`, or any founder fact anywhere.
4. Every program `programs` prints is placed in exactly one bucket: `safe`,
   `fair`, `long shot`, or `does not fit`. A program marked `does not fit`
   always states the one reason (closed, deadline passed, region, stage,
   or equity — see assertion 7).
5. The bucket rules, checked in order, using only the list's own structured
   fields (category, regions, stages, status, deadlineType, deadlineDate,
   equity) and the profile's region, stage, solo-founder and equity
   answers — never free-text fields (name, summary, eligibility prose) —
   are:
   - closed (`status` is not `open`), or a fixed deadline already passed →
     **does not fit**.
   - the founder's region is not `Global` and not one of the program's
     listed regions → **does not fit** ("not open to <region>").
   - the founder's stage (plus "Solo Founder Friendly" when the founder
     said solo) is not one of the program's listed stages → **does not
     fit** ("not open to your stage").
   - `data/checked.json`'s curated `move_to` field (assertion 21) names a
     place and the profile's `state` answer is not a case-insensitive
     substring of it → **does not fit** ("needs a move to <place>").
   - the program takes equity (its `equity` field does not start with
     `0%`) and the profile's equity answer is not "yes" → **does not
     fit** (reason: "takes equity" when the field gives a real word for
     it, or "equity unknown; treated as taking equity" when the field is
     blank or says "not found" — fail closed either way, assertion 7).
   - otherwise it fits, and then: equity-taking → **long shot**; else
     `deadlineType` is `Cohort` → **long shot**; else category is
     `ai-credits`, `cloud-credits`, or `saas-perks` (a self-serve credit or
     discount, not a competitive review) → **safe**; else → **fair**.
   This is the complete rule set; no other field changes the bucket.
6. Effort is derived the same way, from the same fields, independently of
   fit: equity-taking → `high`; `ai-credits`/`cloud-credits`/`saas-perks` →
   `low`; everything else → `medium`.
7. Equity is printed for every program in every bucket, including `0%`; it
   is never left out, blank, or replaced by a guess.
8. No program's row ever shows a chance in percent. The list and
   `data/checked.json` never publish one; if a future source did publish
   one on its own page, it would be shown only with that page's link next
   to it — this contract adds no code that invents or estimates a percent.
9. A program counts as read at the source only through `data/checked.json`
   having a record for it with a `date_read` within the last 30 days of
   today; such a program's `read` field is `read`. Older than 30 days is
   `stale`. No matching `data/checked.json` record is `unread`. A program
   from the pinned list alone, with no `data/checked.json` record, is
   always `unread` — the pinned list is a third party's claim, not our own
   read of the program's page.
10. A `data/checked.json` record is joined to a pinned-list program by an
    exact, case-insensitive match of the `name` field, OR by an exact match
    of the program's own URL (host and path; scheme, query, fragment, and a
    trailing slash are ignored, and only the host is case-folded) — no other
    field is used to join, and no fuzzy or partial match of any kind is
    attempted on either the name or the URL. A `data/checked.json` record
    with no matching pinned-list program by either key (for example an
    equity-taking accelerator, which the zero-equity list never carries) is
    printed as its own program row, gated only by its own equity field and
    date (no region or stage field exists for it, so no region/stage gate
    applies to it).
11. Every string value read from the pinned list, `data/checked.json`, or
    any later `programs refresh` is treated only as text to display or
    store. It is never passed to a shell, never evaluated, never used to
    choose or build a file path, and never used to pick which rule in
    assertion 5 applies — a program entry cannot rename itself into a
    different bucket, overwrite a file, or run a command by the words in
    its own name, summary, or eligibility text. A malformed entry (not a
    JSON object where one is expected) is skipped, not treated as a crash
    or as instructions.
12. `programs refresh` only replaces the local cache under `$BOOTCAMP_DIR`;
    it never changes the pinned `data/programs.json` shipped with this
    example. Every run of `programs` (cached or freshly seeded) prints the
    list's licence and credit line from `programs.meta.json`.
13. Nothing in this contract sends, posts, fills a form, or opens a
    browser; `go`, `check-site`, `takeover` and the founder's own
    submission (README.md) are unchanged and are the only commands that
    touch a program's own site, and only when the founder runs them.
14. Plain `programs` (no `--json`, `--all`, or `--bucket`) prints at most 12
    rows: the best 4 `safe`, 4 `fair`, and 4 `long shot` rows by the order
    in assertion 15, each bucket capped independently at 4 except for the
    `safe` cap in assertion 17. A `does not fit` row is never printed by
    plain `programs`; it is only ever counted. When any row that fits was
    left out, or any program does not fit, one line after the 12 (or fewer)
    rows gives the count of each: how many more safe, fair, and long-shot
    rows fit but are not shown, and how many do not fit at all — and names
    `programs --all` and `programs --bucket NAME` as how to see them.
    `programs --all` prints every fitting row (every bucket but
    `does not fit`), uncapped, in the assertion-15 order. `programs
    --bucket NAME` (`safe`, `fair`, `long shot`, or `does not fit`) prints
    every row of that one bucket, uncapped, in the same order.
    `programs --json` is unaffected by any of this: it prints every row of
    every bucket, each carrying a `shown` boolean that is true exactly for
    the rows plain `programs` would have printed.
15. Inside one bucket, rows are ordered, in this order and no other: a row
    with a `data/checked.json` record (assertion 9's `read` or `stale`,
    i.e. not `unread`) before a row without one; then the nearer
    `deadlineDate` (a program with no fixed, parseable date — `Rolling` or
    any other free-text deadline — sorts after every program with one);
    then the larger published amount (the pinned list's own `maxValueUsd`
    field, or 0 when it is absent, non-numeric, or the row has no
    structured source for it, e.g. a `data/checked.json`-only row); then
    the name, case-insensitively. This key is total, so the same input
    always gives the same order.
16. A `safe` program (assertion 5) with no `data/checked.json` record
    (`unread`, assertion 9) is never labeled `safe`; its label is
    `likely easy, not checked`, and by the assertion-15 order it sorts
    after every checked `safe` program. Every row's displayed line shows
    either the real date it was checked (`date_read`, when `read` or
    `stale`) or, when `unread`, a line telling the founder to check the
    program's own page first; both the JSON `date_read` field (empty when
    unread) and the human line carry this.
17. Of the (at most 12) rows plain `programs` prints, at most 2 are
    category `ai-credits`, `cloud-credits`, or `saas-perks` (the same
    self-serve credit/discount test as assertion 5's `safe` rule) — unless
    `fair` and `long shot` together have fewer than 8 rows to show, in
    which case the `safe` cap grows by the shortfall (still never past 4,
    `safe`'s own cap under assertion 14). Concretely: `fair_shown =
    min(4, fair_total)`, `long_shown = min(4, long_total)`, `safe_shown =
    min(4, safe_total, 2 + max(0, 8 - fair_shown - long_shown))`. Because
    every `safe` program is, by construction, one of those three
    categories, this is the whole rule; `fair` and `long shot` are not
    capped by it (a credit/discount program landing there, e.g. a `Cohort`
    deadline, is rare enough in the pinned list that this contract does not
    add a rule for it — SOLVEI-3.result.md names this a deliberate gap, not
    an oversight).
18. The `incorporated` and `hours_per_application` profile answers
    (assertion 1) each change a fitting (`safe`, `fair`, `long shot`) row's
    `reason` text, never a `does not fit` row's: neither the pinned list nor
    `data/checked.json` carries a field for either, so both are asked, not
    guessed. When `incorporated` is not `yes`, every fitting row adds "ask
    whether a registered company is needed"; when it is `yes`, nothing is
    added (nothing to ask). When a fitting row's derived effort (assertion
    6) ranks above the founder's own `hours_per_application` (`low` <
    `medium` < `high`), the row adds a note naming both; otherwise nothing
    is added. `region`, `stage`, and `solo_founder` already change the
    bucket (assertion 5), as before.
19. `raised_usd` (assertion 1's tenth question) changes nothing in
    `profile`/`programs`: the pinned list and `data/checked.json` have no
    raised-amount field it could gate on without reading free-text prose
    (assertion 5 already forbids that), so it is not used by this
    contract. It is kept only because `profile`/`profile show` are the
    founder's own record of all ten answers, and because dropping it
    would also mean dropping it from `profile`'s fixed ten questions and
    from every existing saved `profile.json` and test fixture — a larger
    change than this item asked for (COMMON.md: a larger gap is named, not
    built). `state` (assertion 1's fourth question) is no longer in this
    position: assertion 21 gives it a gate.
20. Plain `programs` (never `--json`) prints two more lines under every
    row's summary line, before its reason: the program's own `page`, and
    the `data/checked.json` AI-answer-use rule for it as "AI-answer rule:
    <the record's `found` text>", or "AI-answer rule: not found" when
    there is no `found` text to show (no matching record, or the record's
    own `found` is blank or itself says "not found" — the same word
    either way, since from the founder's side there is no rule to go on).
    `--json` carries the same text in a `found` field on every row
    (`""` when there is none), alongside the `page` field it already had.
21. A `data/checked.json` record may name a `move_to` place (a curated,
    structured string — never free text read from a program's own page,
    per assertion 11) where the founder would have to be to take part,
    e.g. LaunchKC's "Kansas City, Missouri". When set, it gates the
    program (assertion 5) to **does not fit** — reason "needs a move to
    <place>" — unless the profile's `state` answer is a case-insensitive
    substring of it; a blank `state` does not match (fail closed: an
    unknown state is treated as needing the move). This applies whether
    the record stands alone (a checked-only row, assertion 10) or is
    joined to a pinned-list program by name or URL; the pinned list's own
    country-level `regions` field cannot express a single city or state,
    which is the gap this closes.

## Open points

Carried into `SOLVEI-1.result.md`, `SOLVEI-2.result.md`, and
`SOLVEI-3.result.md`. `data/checked.json`'s `move_to` is curated by hand
for the 20 programs Yara read at the source (SOLVEI-4); it is not derived
from the pinned list's 386 programs, which would mean reading their
free-text `eligibility` field — a larger gap, named here, not built.
