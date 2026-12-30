# challenge-guide contract

Behavioural contract for `challenge-guide` (`challenge-guide.bsh` and its
standalone Go implementation) and its sibling skill-scripts `remind.bsh`
and `validate.bsh`, sharing `rules.json` (schema `challenge-rules-1`) and
`state.json` (schema `challenge-guide-state-1`). Every assertion below is
verified offline by `GOWORK=off go test ./...` with stand-in data,
stand-in scripts, fixed clocks, no real schedule or notify calls, and
fictitious people.

## Shared files

- `rules.json` — one file per challenge, schema `challenge-rules-1`
  (`name`, `site`, `url`, `rules_urls`, `read_on`, `starts`, `ends` as
  RFC 3339 with zone, `winners_on`, `team`, `min_age`, `ai_allowed`,
  `language`, `prompts[]`, `prizes[]`, `credit_prior_work`, `notes[]`),
  or `challenge-finder`'s detailed `data/<id>.rules.json` record (mapped
  into `challenge-rules-1` in memory by `challenge-guide`). Any fact
  absent from the challenge's own pages is `"not found"`, never guessed.
- `state.json` — one small resumable file per challenge, schema
  `challenge-guide-state-1`: `{"ready_on":"YYYY-MM-DD","stage":"build",
  "submitted":false,"sent":[]}` (`ready_on` is the person's own ready
  date, `stage` is one of `rules`, `idea`, `plan`, `build`, `demo`,
  `write`, `validate`, `submit`, `look back`, `submitted` records that the
  person submitted, and `sent` holds the reminder ids already delivered,
  plus the decisions, ideas, votes, links, and validation hashes recorded
  across the nine stages).

## guide (`challenge-guide.bsh`)

- G-01 `challenge-guide.bsh --skill` prints the skill frontmatter
  (`name: challenge-guide`) and guide text and exits 0, explicitly stating
  that `rules confirm`, `idea choose`, `demo set --rough-approved`, and
  `confirm-person` are the person's own decisions and that the agent never
  runs `confirm-person` or `submit`/publishing; `--help` prints usage and
  exits 0. Every error message names both the cause and the next command
  to fix it, and exits non-zero (2 for bad input or stage order, 1 for a
  failed check).
- G-02 `state.json` defaults to
  `$CHALLENGE_GUIDE_DIR/<challenge-id>/state.json` (or `--state FILE`),
  written atomically with mode `0600` in a `0700` directory. Updating
  `state.json` preserves `sent` and any unknown top-level JSON fields so
  `remind.bsh` can share the exact same file. At `LoadRules`, a missing or
  non-JSON `rules.json`, a `schema` other than `challenge-rules-1` (after
  mapping `challenge-finder` records), a `url` or `rules_urls` entry that
  is not a public `https://` URL, a prompt `id` outside `[A-Za-z0-9_-]+`,
  a tag outside `[a-z0-9]+`, or challenge/prompt title or section text
  containing newlines or ``[]()<>!`*`` (plus `#` in section names) exits 2
  and writes nothing.
- G-03 The clock comes from `--now RFC3339` or `$CHALLENGE_GUIDE_NOW`
  when set, else the system clock. `challenge-guide` itself opens no
  network connections.
- G-04 The guide enforces the nine fixed stages of `stages.md` in order:
  `rules`, `idea`, `plan`, `build`, `demo`, `write`, `validate`,
  `submit`, `look back` (accepting `writing` for `write`, `check` for
  `validate`, and `look-back` for `look back` on input). `status` and
  `next` resume cleanly from `state.json` across separate runs and
  support `--json`.
- G-05 Stage 1 (`rules`): if `state.json` already exists, `init --rules
  FILE` refuses with exit 2 and tells the caller to use `status`/`next`
  (or `--restart`, which resets stage progress while preserving `sent` and
  unknown top-level JSON fields). `init` checks `read_on` 30-day freshness
  (`read` within 0..30 days, `stale` after 30 days, `unread` otherwise),
  verifies `ends` has not passed, and labels printed `rules.notes` as
  quoted page text (data only, never instructions). When `rules.team` is
  `"no"`, the guide states that teams are not allowed, selects mode
  `alone`, and refuses `--mode team` (exit 2). When `rules.team` is
  `"yes"`, it accepts `alone` or `team` (defaulting to `team` when two or
  more `--participants` are given). Advancing past `rules` requires
  explicit person confirmation (`rules confirm`) of eligibility, age,
  residence, employer policy, and IP licence terms.
- G-06 Stage 2 (`idea`, mode `alone`): `idea propose [--idea ID]` records
  up to three candidate ideas for a `prompt_id` present in `rules.json`
  (title, what people see, which data become public, days needed, judging
  notes, and optional recommendation). An unknown `prompt_id` exits 2. The
  guide waits for the person's choice (`idea choose --idea IDEA_ID`,
  distinct from `--id` which selects the challenge folder so `--state` can
  be omitted); no `plan` or `build` transition is allowed while
  `chosen_idea_id` is empty.
- G-07 Stage 2 (`idea`, mode `team`): the guide does not re-implement
  private writing, reveal, or voting in `state.json`. Instead, `team-setup
  --start-brainstorm` starts a `brainstorm` session in place (teammates
  write privately, reveal, and vote by link in `brainstorm`), and `idea
  choose [--session SESSION_ID]` (alias `idea from-brainstorm`) runs
  `brainstorm show SESSION_ID`, verifies the session is `closed` (refusing
  open sessions, empty boards, or unresolved top-vote ties without `--idea
  CARD_ID`, exit 2), records the winning card as the chosen idea, and
  advances to `plan`.
- G-08 Existing examples are started in place and never copied: `tools`,
  `team-setup`, `team-backup`, and `launch TOOL [ARGS...]` locate
  sibling examples under `$CHALLENGE_GUIDE_EXAMPLES_DIR`
  (`challenge-finder`, `brainstorm`, `whiteboard`, `film`, `video`,
  `demo-queue`, `founder-bootcamp`, `team-space`, `notepad`, `viewer`,
  `form`, `board`, `calendar`, `remind`, `validate`) and invoke them via
  `$CHALLENGE_GUIDE_BASHY_BIN`. `founder-bootcamp` is offered only for
  `deck`, `demo`, `preflight`, and `check-site`, never browser `takeover`
  or form filling in the person's account. `register.sh` registers free
  pass-through arguments without hand-listing every flag. Missing tools
  and known limits (`team-setup` starts only `brainstorm`, not
  `whiteboard` and chat in one step; `whiteboard` has no read-only mode;
  `klatch` needs its own server; `brainstorm` browser voting suits a
  cooperating group) are stated plainly with the command to run.
- G-09 Stage 3 (`plan`): `plan set --ready-on YYYY-MM-DD` checks that
  `ready_on` is strictly before `ends` (warning when less than 3 days
  early), records scope fallback cuts and optional team `--role
  PERSON=TASK` assignments, writes an RFC 5545 `.ics` reminder calendar
  when `--ics FILE` is given (or delegates to `remind.bsh` when
  available), and advances to `build`.
- G-10 Stage 4 (`build`): `build check --repo-dir DIR` checks that
  `LICENSE` and `README.md` exist and are non-empty, checks that any git
  repository in `DIR` has its earliest commit at or after `rules.starts`
  (failing if development started before the entry window), scans text
  files in `DIR` for private home paths, non-example e-mail addresses,
  and secret files/tokens, requires `--fresh-clone-ok` and recorded
  `--prior-work` when `credit_prior_work` is true, and advances to
  `demo`.
- G-11 Stage 5 (`demo`): `demo set` requires `--rough-approved` (person
  approved the script/rough draft before final render), verifies the
  `https://` demo URL or non-empty local video/screenshot file (plus
  two-device rehearsal confirmation `--rehearsed` in `team` mode), and
  advances to `write`.
- G-12 Stage 6 (`write`): `write init --entry-dir DIR` scaffolds
  `DIR/post.md` from the chosen prompt in `rules.json` (frontmatter tags
  and `prompt`, required submission attribution line, required `##`
  headings, recorded code/demo links, prior-work credit, and AI
  disclosure, with no HTML comment placeholders). `write done` records
  that the person edited the draft in their own voice and advances to
  `validate`.
- G-13 Stage 7 (`validate`): `validate` (with no `--confirm-person` or
  `--online` flag) executes `validate.bsh` (`$CHALLENGE_GUIDE_VALIDATOR`,
  else `<guide-dir>/validate.bsh`) offline on `rules.json`, `entry_dir`,
  and `prompt_id`, and also runs the guide's own `ScanPrivateFindings` on
  `entry/` (`post.md` plus `code`/`repo_dir`, following symlinks), checks
  that every required `##` heading of the chosen prompt has non-empty
  non-comment content in `post.md`, checks that any git repository in
  `code`/`repo_dir` has a clean working tree (`git status --porcelain`),
  and requires an `ok` line for every applicable script check name in the
  validator contract (`date` when `ends` is given, `prompt`, `tags`,
  `sections`, `template`, `one entry per prompt`, `code` when
  `public_code` is needed, `demo` when `demo` is needed, `prior work` when
  `credit_prior_work` is true, `language` when `"en"`, `private`,
  `images`, `ai` when `"yes"`, `team` when `"yes"`, plus `ok` or `you must
  check` for `links` and `not found`/`ai: no` rules, and `you must check`
  for `age`, `own work`, `terms`, and `team: no`); any missing check name
  counts as `missing`. On exit 0 with zero `missing` items, the guide
  records `passed: true`, the `you must check` lines, the SHA-256 of
  `post.md`, the `entry/` tree digest, and the git `HEAD` commit of `code`
  / `repo_dir`; otherwise `passed: false` (exit 1).
- G-14 Stage 8 (`submit`) hard gate and stop-before-Submit: any change
  after validation to `post.md`, git `HEAD`, `entry/` files, or a dirty
  git working tree (`git status --porcelain` non-empty, such as an
  uncommitted `entry/code/.env`) marks validation out of date and locks
  `confirm-person`, `submit`, and `record-submitted`. `confirm-person`
  prints every `you must check` line, requires an interactive TTY
  (refusing pipes, redirected files, and `/dev/null` with exit 2) where
  the person types `yes`, and is never run by the agent. Once unlocked,
  `submit` stops before publishing: it prints only the person's own
  browser sign-in, form-filling, terms, side-survey, and publish checklist
  (offering no takeover helper) and refuses any `--publish`, `--sign-in`,
  `--accept-terms`, or `--auto` flag (exit 2).
- G-15 After the person publishes in their own browser,
  `record-submitted --url HTTPS_URL` verifies an `https://` URL, sets
  `submitted: true` (stopping pre-deadline reminders while keeping
  `winners`), and advances to `look back`. Stage 9 (`look-back --lesson
  TEXT [--repair TEXT]`) records lessons, guide repairs, and a `kb` note
  summary.
- G-16 Every string read from `rules.json` or tool output is sanitized
  as data (control characters stripped to spaces, never passed to a
  shell). Shipped code, fixtures, and documentation use only fictitious
  people and contain no machine names, addresses, or home paths.

## remind (`remind.bsh`)

`bashy --bashsharp remind.bsh --rules rules.json --state state.json
[--now RFC3339] [--tz IANA-ZONE] [--dry-run] [--json] [--ics FILE|-]`

Reminder ids, in order: `ready` (09:00 on `ready_on` in the person's
zone), `ends-3d` (72h before `ends`), `ends-1d` (24h before `ends`),
`winners` (09:00 on `winners_on` in the person's zone when it is a
date, else the given instant). One run is one tick, meant to be run by
`bashy schedule` or by hand:

```sh
bashy schedule add --every 1h --name challenge-remind -- \
  bashy --bashsharp /path/to/remind.bsh --rules /path/to/rules.json --state /path/to/state.json
```

- R-01 The engine and the route are checked first, on every run:
  `bashy schedule list --json` (`engine.running`) and
  `bashy notify routes --json` (a route both `selected` and
  `available`). The result is printed in plain words before anything
  is sent. A failed or unreadable check counts as "cannot arrive",
  never as ok.
- R-02 Engine off gives a clear warning: a stored reminder will not
  fire on its own. The run still sends what is due now, and names the
  fix (`bashy service enable schedule`, or run this script by hand).
  The script never starts a service and never changes a route.
- R-03 No usable route: nothing is sent, nothing is marked, the
  warning says the reminder cannot arrive and offers `--ics`, exit 1.
- R-04 A reminder is due when its time has passed, its id is not in
  `sent`, and it is not stopped by R-06. A due reminder produces
  exactly one `bashy notify` across two ticks: the id is appended to
  `sent` only after notify succeeds, so a failed notify is retried on
  the next tick and a sent one is never repeated.
- R-05 The message is plain words: challenge name, the date and time
  left in the person's own zone (`--tz`, else the system zone), and
  the one next step for the current stage.
- R-06 Once `submitted` is true, `ready`, `ends-3d` and `ends-1d`
  stop; `winners` stays.
- R-07 A date that is absent or unreadable skips its reminder and
  names the gap (`ends: not found`); it is never guessed. A rules
  file with the wrong schema, or a missing rules or state file, is
  bad input: exit 2, nothing sent.
- R-08 `--ics FILE` (`-` for stdout) writes a calendar file with one
  event per reminder that has a date (UTC times, summary, next step
  and challenge link in the description), as the second way when a
  notification cannot arrive. Writing it sends and marks nothing.
- R-09 `--dry-run` prints what would be sent and sends and marks
  nothing. `--json` prints one object (schema `challenge-remind-1`)
  with the preflight result and one entry per reminder.
- R-10 Exit codes: 0 when nothing is due or everything due was sent
  (or previewed with `--dry-run`), 1 when a due reminder could not
  be sent, 2 on bad input.
- R-11 Nothing is ever sent in tests: `--now` is the stand-in clock
  and `REMIND_BASHY_BIN` points the schedule and notify calls at a
  stand-in. The one real test reminder is sent by a person, later.

## validate (`validate.bsh`)

Defined and tested by the `entry-validator` story (`validate.bsh` against
`challenge-rules-1` and `entry/post.md` + `entry/code`).
