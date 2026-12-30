# challenge-guide contract

Behavioural contract for `challenge-guide` (`challenge-guide.bsh` and its
standalone Go implementation), sharing `rules.json` (schema
`challenge-rules-1`) and `state.json` (schema `challenge-guide-state-1`)
with the sibling `validate.bsh` and `remind.bsh` skill-scripts. Every
assertion below is verified offline by `GOWORK=off go test ./...` with
stand-in data, stand-in scripts, fixed clocks, and fictitious people.

## Shared files

- `rules.json` — one file per challenge, schema `challenge-rules-1`
  (`name`, `site`, `url`, `rules_urls`, `read_on`, `starts`, `ends` as
  RFC 3339 with zone, `winners_on`, `team`, `min_age`, `ai_allowed`,
  `language`, `prompts[]`, `prizes[]`, `credit_prior_work`, `notes[]`),
  or `challenge-finder`'s detailed `data/<id>.rules.json` record (mapped
  into `challenge-rules-1` in memory). Any fact absent from the
  challenge's own pages is `"not found"`, never guessed.
- `state.json` — one small resumable file per challenge, schema
  `challenge-guide-state-1` (`ready_on`, `stage`, `submitted`, `sent`,
  plus the decisions, ideas, votes, links, and validation hashes recorded
  across the nine stages).

## guide (`challenge-guide.bsh`)

- G-01 `challenge-guide.bsh --skill` prints the skill frontmatter
  (`name: challenge-guide`) and guide text and exits 0; `--help` prints
  usage and exits 0. Every error message names both the cause and the
  next command to fix it, and exits non-zero (2 for bad input or stage
  order, 1 for a failed check).
- G-02 `state.json` defaults to
  `$CHALLENGE_GUIDE_DIR/<challenge-id>/state.json` (or `--state FILE`),
  written atomically with mode `0600` in a `0700` directory. Updating
  `state.json` preserves `sent` and any unknown top-level JSON fields so
  `remind.bsh` can share the exact same file. A missing or non-JSON
  `rules.json`, or a `schema` other than `challenge-rules-1`, exits 2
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
- G-05 Stage 1 (`rules`): `init --rules FILE` checks `read_on` 30-day
  freshness (`read` within 0..30 days, `stale` after 30 days, `unread`
  otherwise) and verifies `ends` has not passed. When `rules.team` is
  `"no"`, the guide states that teams are not allowed, selects mode
  `alone`, and refuses `--mode team` (exit 2). When `rules.team` is
  `"yes"`, it accepts `alone` or `team` (defaulting to `team` when two or
  more `--participants` are given). Advancing past `rules` requires
  explicit person confirmation (`rules confirm`) of eligibility, age,
  residence, employer policy, and IP licence terms.
- G-06 Stage 2 (`idea`, mode `alone`): `idea propose` records up to three
  candidate ideas for a `prompt_id` present in `rules.json` (title, what
  people see, which data become public, days needed, judging notes, and
  optional recommendation). An unknown `prompt_id` exits 2. The guide
  waits for the person's choice (`idea choose ID`); no `plan` or `build`
  transition is allowed while `chosen_idea_id` is empty.
- G-07 Stage 2 (`idea`, mode `team`): participants add ideas while
  writing is open (`idea propose --by PERSON ...`), `idea reveal` shows
  all ideas at once and locks idea edits, and `idea vote --by PERSON
  --picks ID[,ID,ID]` records up to three distinct votes per participant
  (at most one vote per idea). `idea close-vote` tallies the round: a
  unique top score wins once confirmed (`idea confirm`), while a tie for
  first place automatically opens a Round 2 runoff restricted to the
  tied ideas until resolved and confirmed.
- G-08 Existing examples are started in place and never copied: `tools`,
  `team-setup`, `team-backup`, and `launch TOOL [ARGS...]` locate
  sibling examples under `$CHALLENGE_GUIDE_EXAMPLES_DIR`
  (`challenge-finder`, `brainstorm`, `whiteboard`, `film`, `video`,
  `demo-queue`, `founder-bootcamp`, `team-space`, `notepad`, `viewer`,
  `form`, `board`, `calendar`, `remind`, `validate`) and invoke them via
  `$CHALLENGE_GUIDE_BASHY_BIN`. Missing tools and known limits
  (`whiteboard` has no read-only mode; `klatch` needs its own server;
  `brainstorm` browser voting suits a cooperating group) are stated
  plainly with the command to run.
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
- G-13 Stage 7 (`validate`): `validate` executes `validate.bsh`
  (`$CHALLENGE_GUIDE_VALIDATOR`, else `<guide-dir>/validate.bsh`) on
  `rules.json`, `entry_dir`, and `prompt_id`. If `validate.bsh` is
  missing, exits non-zero, or prints any `missing` line, validation is
  recorded as `passed: false` (exit 1). On exit 0 with zero `missing`
  lines, the guide records `passed: true`, the `you must check` lines,
  the SHA-256 of `post.md`, and the git `HEAD` commit of `code` /
  `repo_dir`. Any subsequent change to `post.md` or `code` marks the
  validation out of date until `validate` passes again.
- G-14 Stage 8 (`submit`) hard gate and stop-before-Submit: the guide
  never offers `submit` and refuses to enter or run `submit` while
  `validation.passed` is false, the post/code hashes are out of date, or
  person-only checks have not been confirmed (`confirm-person`). Once
  unlocked, `submit` stops before publishing: it prints the person-only
  sign-in, terms, side-survey, and publish checklist and refuses any
  `--publish`, `--sign-in`, or automated submission flag (exit 2).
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

## validate (`validate.bsh`)

Defined and tested by the `entry-validator` story (`validate.bsh` against
`challenge-rules-1` and `entry/post.md` + `entry/code`).

## remind (`remind.bsh`)

Defined and tested by the `challenge-reminders` story (`remind.bsh`
against `challenge-rules-1` and `challenge-guide-state-1`).
