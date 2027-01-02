# challenge-guide contract

Behavioural contract for `challenge-guide` (`challenge-guide.bsh` and its
standalone Go implementation) and its sibling skill-scripts `remind.bsh`
and `validate.bsh`, sharing `rules.json` (schema `challenge-rules-1`) and
`state.json` (schema `challenge-guide-state-1`). This contract is not full privacy clearance or permission to publish. Its offline
regression command is `GOWORK=off go test ./...` with stand-in data,
stand-in scripts, fixed clocks, no real schedule or notify calls, and
fictitious people.

## Agent and person boundary

Do not build before the rules are confirmed and the idea is chosen. Ask before choosing a licence.

The agent-facing runbook requests `--json` results and checks exit status and
stderr too: errors can remain plain text and need not contain a next command.
The agent asks one complete plain question at a time. The agent may record exact person answers for rules, idea and
rough-demo choices; it cannot infer or fabricate them. `confirm-person` remains
person-only on a terminal, without a chat replacement. The agent may raise the
Needs-you request of `confirm-request` (G-18 to G-26) and can never answer it. Fresh-agent acceptance
stops at that gate; prior scripted rehearsals do not establish it. Existing browser
tools are separate from this guide and need explicit authorization for live form
preparation; sign-in, terms and Publish remain with the person. These instructions
add no browser automation, confirmation API or error-response schema.

## Draft wording gate

The installed skill contains the short route without requiring a separate
walkthrough file. Before `write done`, the agent must ask for the person's own
why/learning words, show the complete draft and ask approval of that wording.
`--full-draft-shown --own-words-asked --wording-approved --approval-note TEXT`
records explicit supplied testimony and the exact primary-file SHA-256. It is
not an authenticated identity or a replacement for the terminal gate. Missing
flags/answer, unresolved `[DRAFT GAP: ...]` markers or changed draft bytes block
validation. Successful write initialization (including PDF), successful
reapproval, and missing/stale/gapped wording checks clear prior validation/person
confirmation. Failures before state load or prerequisite checks need not rewrite
state; Submit still checks the current draft and its approval. Reapproval still
requires new validation and person-terminal confirmation. Legacy states without
wording testimony cannot pass by retaining the old edited boolean.

Scaffolding never treats an idea description as implemented features or invents
repository links, prior-work absence, entry-window/fresh-clone or AI-use claims.
Unknowns are marked gaps. Planning requires a supplied ready date; agent guidance
must ask the person for it rather than silently choosing today.

## Coverage boundary

Both scanners recognize selected text patterns, not all sensitive content. Neither
inspects image pixels or embedded image metadata. NUL-containing files are skipped
as binary. The Go guide additionally skips ordinary files over 2 MiB and files
whose size metadata cannot be read, and excludes `.git`, `node_modules`, `vendor`,
`build` and `.cache`. The validator has its own walk and exclusions (rule 19 below).
Reading Git commit dates and HEAD is not scanning Git history for privacy.
A passing result or person confirmation does not cover these omissions; review
all intended public bytes, images/metadata and published history separately.
These are existing limitations, not newly implemented safeguards.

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
  where `<challenge-id>` is `--id` when given, else the slug of
  `rules.json`'s own `name` (never the rules file's path or the folder a
  copy of it happens to sit in, so copying `rules.json` elsewhere never
  changes the state folder). A challenge is known by its `url`: `init`
  first looks for an existing folder under `$CHALLENGE_GUIDE_DIR` whose
  `state.json` already carries that `url` and reuses it, whatever the
  folder is named (so a folder from before this rule, or one named by a
  since-changed slug, is still found). Only when no folder carries that
  `url` does `init` pick the name-derived folder; if that folder already
  belongs to a different `url`, or the name has no Latin letters (so two
  unrelated challenges would both fall back to the same name), six
  characters of the `url`'s hash are appended to keep them apart. Running
  `init --restart` against a folder whose recorded `url` differs from the
  current one is refused (exit 2): `--restart` resets a challenge's own
  progress, never another challenge's. Written atomically with mode
  `0600` in a `0700` directory. Updating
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
  disclosure, with no HTML comment placeholders). `write done`, gated the
  same way as `write init` (G-17), scans `entry/` for private data and
  secrets the same way `validate` will (assertion 19, reading any
  `private-reviewed.json` marks already in place), refusing while an
  unmarked finding remains; it then records that the person edited the
  draft in their own voice and advances to `validate`.
- G-13 Stage 7 (`validate`): `validate` (with no `--confirm-person` or
  `--online` flag) executes `validate.bsh` (`$CHALLENGE_GUIDE_VALIDATOR`,
  else `<guide-dir>/validate.bsh`) offline on `rules.json`, `entry_dir`,
  and `prompt_id`, and also runs the guide's own mark-aware scan of
  `entry/` (`post.md` plus `code`/`repo_dir`, following the entry's own
  `code` link) — the same scanner and the same reader of
  `private-reviewed.json` marks that `write done` (G-12) already ran, as
  a second opinion in case the script is missing, partial, or too
  lenient; a mark honored by one is honored by the other, so neither
  fails on a finding the person already confirmed reviewed. `validate`
  also checks that every required `##` heading of the chosen prompt has
  non-empty non-comment content in `post.md`, checks that any git repository in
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
- G-17 `build check`, `write init`, `write done`, and `validate`, run
  before stage 1 (`rules`) is confirmed, refuse by naming the real
  block: that only the person can run `challenge-guide rules confirm`,
  never a later stage's
  command such as `plan set` or `demo set`. This refusal gates only the
  guide's own stage transitions; a person or agent may still draft
  `post.md` directly, by hand, before `rules confirm` — only reaching
  `validate`'s recorded result waits for it.

## Needs-you confirmation (`confirm-request`)

A second way to give the final personal confirmation, beside the typed
`yes` of `confirm-person` (G-14, unchanged), for a person who uses only
the pages. It uses `bashy approve` as it is and adds no mechanism of its
own. The guide raises a question; it never answers one, and it still
never publishes.

- G-18 `confirm-request`, after a passing `validate` of an unchanged
  entry, raises ONE needs request (`bashy approve request --kind
  approval`) and records its id in `state.json`. Its question carries the
  entry's name (cut at 60 characters), a 12-character fingerprint, the
  sentence "Nothing is published by this answer" and every `you must
  check` point that `confirm-person` prints, in shorter words, and is at
  most 500 characters long, so that the person sees all of it. When the
  points do not fit, nothing is raised: one line says that this entry
  has too many points for the page and names `confirm-person` (exit 1).
  Its options are exactly `confirm`
  and `refuse`; its ref is `challenge-guide-entry:FINGERPRINT`; it is due
  in 24 hours. The fingerprint is the SHA-256 over the challenge id and
  name, the prompt, the validated `post.md` hash, `entry/` tree digest
  and code commit, the `you must check` lines and the id of that
  validation run, so every `validate` gives a new one. The command exits
  0 with Submit still locked and names the next step. While the request
  is undecided, another call raises nothing and says that the answer is
  awaited (exit 1). Before a passing validation, or after the entry
  changed, it refuses as `confirm-person` does and raises nothing.
- G-19 Allowed. A later `confirm-request` reads `bashy approve show ID
  --json` and unlocks Submit only when all of this holds for the recorded
  request id: it is a needs request of kind `approval` whose question,
  options and ref are the ones the guide raises for the entry as it is
  now; the verdict is `allow` with `decision.option_id` `confirm`;
  `answered_in_person` is true and `decision.person.way` is `page` or
  `terminal`; nobody answered on the person's behalf or instruction; and
  the answer was given after the request was raised and before it was
  due. `decision.via`, `decision.by` and `need_state` alone never count.
  Anything else is `not confirmed` (exit 1, Submit locked) with one line
  that says what to do next.
- G-20 Changed entry. A change to `post.md`, the entry folder or the code
  commit after the request was raised, or a new `validate`, makes the
  request count for nothing, also when it was allowed; after a new
  passing `validate`, `confirm-request` raises a new request. A new
  `validate` withdraws the request it makes void (`bashy approve forget
  ID`) while that request is undecided, and says so; an answered request
  stays on record, and one that cannot be withdrawn stays in Needs you,
  named in one line. A change after Submit was unlocked locks it again
  (G-14).
- G-21 Refused. A `deny`, or an `allow` with any option other than
  `confirm`, is not confirmed.
- G-22 Expired. An answer given after the request was due, a request
  still undecided after it was due, and a request that `bashy approve`
  no longer knows are not confirmed.
- G-23 Agent answer. An answer by a delegate, by an assistant on the
  person's instruction, or any other answer without
  `answered_in_person`, and a person's answer on a way other than `page`
  or `terminal`, are not confirmed. The guide has no command that
  answers a request.
- G-24 Default or timeout answer. An answer that `bashy` gave itself (a
  timeout pass, an owner rule, a precedent, a default option) is not
  confirmed.
- G-25 Another entry's request. A request whose ref, question or options
  are not exactly those of this entry and this validation run, or whose
  id is not the recorded one, is not confirmed, also when it was allowed
  in person (a reused answer).
- G-26 Forged record. The state file is not evidence of the answer:
  `confirm-request` and the Submit gate ask `bashy approve` each time. A
  state file that names another request, claims an answer, or sets
  `person_confirmed` with `person_confirmed_via` `needs-you` without a
  request that passes G-19 leaves Submit locked.

The rule is judged by `TestNeedsYouRaisesOneRequest` (G-18),
`TestNeedsYouAllowedUnlocksSubmit` (G-19), `TestNeedsYouChangedEntry`
(G-20), `TestNeedsYouRefused` (G-21), `TestNeedsYouExpired` (G-22),
`TestNeedsYouAgentAnswer` (G-23), `TestNeedsYouDefaultOrTimeoutAnswer`
(G-24), `TestNeedsYouAnotherEntrysRequest` (G-25) and
`TestNeedsYouForgedStateRecord` (G-26), `TestNeedsYouQuestionFitsFivePoints`,
`TestNeedsYouLongNameFits` and `TestNeedsYouTooManyPoints` (G-18, the
500 characters) and `TestNeedsYouNewValidateWithdraws` (G-20), with a stand-in `bashy` that
returns request views in the shape of `bashy-approve-v1`, and by
`TestNeedsYouLive` against a real `bashy` named in
`CHALLENGE_GUIDE_TEST_BASHY` (a test build that can stand in for a
person; skipped when unset). The terminal way records
`person_confirmed` without a request, as before; this rule adds nothing
to that way's own check.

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

`challenge-guide validate [--online] RULES.json ENTRY [PROMPT_ID]` checks one
challenge entry (a folder with `post.md`, links in it and a `code` folder)
against the challenge's rules file (schema `challenge-rules-1`: `name`, `url`,
`rules_urls`, `starts`, `ends`, `prompts[]` with `id`, `title`, `entries_max`,
`tags`, `required_sections`, `optional_sections`, `needs`; `language`,
`ai_allowed`, `team`, `min_age`, `credit_prior_work`). It is the "validate"
stage of the guide: it says what is missing before the person submits, and it
never submits, publishes, signs in or changes the entry.

Output: a first line naming the challenge and its pages, then exactly one line
per rule that starts with `ok`, `missing` or `you must check`, then a count
line. A line that is not `ok` ends with what to do. Text from the rules file
is printed on one line (a line break or control character becomes a space),
so it cannot forge a line or change the count. Exit 0 only when no line
says `missing`; 1 when one does; 2 when nothing could be checked (bad input).

### The run

1. `validate.bsh --skill` prints the skill text (front matter with
   `name: challenge-guide`, then the guide) and exits 0; `--help` prints the
   usage. The first argument may be the word `validate`; it is accepted and
   dropped.
2. Bad input exits 2 with one line saying what is wrong and nothing else:
   a rules file that is missing, not JSON or has no `prompts` list; `starts`
   or `ends` that is not an RFC 3339 date with a time zone; an entry folder
   without `post.md`; a PROMPT_ID that is not a prompt of the rules file.
3. The clock is `CHALLENGE_GUIDE_NOW` (RFC 3339) when set, else the system
   clock; the first line says which. Tests set it; nothing else is changed
   for a test.
4. Without `--online` the script opens no network connection. With it, every
   distinct link of the post is fetched once (GET, generic client name
   `challenge-guide`, 15 s timeout) and nothing else is sent.
5. The script only reads: nothing in ENTRY or beside it is written, no
   sign-in, nothing published. A finding is reported as file, line and kind,
   never as the secret itself.

### One line per rule

6. `date` (`ends`, `starts`): `ok` while the clock is before `ends`; the line
   shows `ends` as written, with its time zone, and the days or hours left.
   `missing` when the date has passed ("submissions ended on ENDS") and when
   `starts` is given and still ahead. A missing or "not found" `ends` is
   `you must check`: the end date is read from the page by a person.
7. Time zones are compared as instants: `ends 2027-01-17T23:59:00-08:00` with
   the clock at `2027-01-18T07:59:00Z` is `ok`, at `2027-01-18T08:00:00Z` is
   `missing`.
8. `prompt`: the prompt is the one whose `title` and `url` the post's
   submission line names (`*This is a submission for the [NAME: TITLE](URL)*`,
   as the site's template writes it), else the front matter key `prompt: ID`.
   `ok` names the prompt. `missing` when the post names no prompt of this
   challenge ("say which prompt this entry is for") and when a given
   PROMPT_ID differs from the post's. Only the chosen prompt's tags,
   sections and needs are checked.
9. `tags` (`prompts[].tags`): `ok` when `title` is not empty and every tag of
   the prompt is in the front matter `tags` (compared without `#`, in lower
   case, as a list or a comma-separated line). `missing` names each missing
   tag and an empty title.
10. `sections` (`required_sections`, `optional_sections`): `ok` when every
    required section has a heading (`#` to `######`, same words, case and
    punctuation ignored) with text or an image under it, and every optional
    section that is present has text under it. A section ends at the next
    heading of the same or a higher level; the text under its sub-headings is
    its text. `missing` names each absent
    section ("add ## NAME") and each empty one ("write under ## NAME or
    remove it"). With no required section the line is `ok: none required`.
11. `template`: `missing` when the body still has an HTML comment (`<!-- …`,
    also across lines) — the site's template hints — with the first one
    quoted: "delete it or replace it with your text". Otherwise `ok`.
12. `one entry per prompt` (`entries_max`): with `entries_max` 1, `missing`
    when another `post.md` in a sibling folder of ENTRY names the same
    prompt (the folder is named; only the first entry is judged). Otherwise
    `ok`. Any other value, or none, is `ok` with the limit that was found.
13. `links`: every link of the post (in `[text](target)` or bare) must have
    the right form: `http://` or `https://`, a host with a dot, no
    `user:password@`, and not an address of this computer or a local network
    (`localhost`, `127.*`, `10.*`, `172.16–31.*`, `192.168.*`, `169.254.*`,
    `*.local`, `*.internal`, `*.lan`, `*.home`): readers cannot open those.
    An image whose target is a file beside `post.md` is not a link; an
    anchor of the post (`#name`) or a mail address (`mailto:`) has the right
    form and is never opened. A target
    that is not a web address is `missing` too. `missing` names each bad
    link and what to change.
14. Without `--online` a post whose links have the right form is
    `you must check: N links not opened — run with --online or open each`:
    opening is the only thing the script did not do. With `--online`,
    `ok` when every link answers 2xx or 3xx; `missing` otherwise, naming
    each link with its status or "no answer". A post without links is `ok`.
15. `code` (`needs` has `public_code`): `ok` when the `Code` section (else
    the whole post) has a web link (`http://` or `https://`) of the form
    `host/owner/repository` (more path parts allowed, as `/tree/…`);
    `missing` when it has none ("add a link to your public repository
    under ## Code"). With `--online` the repository link must answer 2xx:
    4xx is `missing` ("the repository is not public or the link is
    wrong"), a redirect that ends elsewhere is `you must check` ("open it
    in a private browser window"). A `code` folder that is a git
    repository with an `origin` must push to the same address the post
    names: another address is `missing`. An address is printed without its
    user name and password (rule 13's lines too); the compare ignores them.
16. `demo` (`needs` has `demo`): `ok` when the `Demo` section (else the
    whole post) has a link or an image; `missing` otherwise ("a link to the
    deployed project, a demo video, or screenshots under ## Demo").
17. `prior work` (`credit_prior_work` true): `ok` when a heading with the
    words `prior work`, `credits` or `acknowledg…` (either spelling) has
    text under it,
    or a line starts with `Prior work:` and says something. `missing`
    otherwise ("name the prior work you built on, with a link, or write
    `Prior work: none`"). `false`: the line is not printed; not found:
    `you must check`.
18. `language` (`language`, when given): English function words (`the and I
    to a of in my for is it that this with on was are be have what how not
    but as at from or an by so we you`) are at least 5 % of the body's words:
    `ok`. More than 30 % of the letters in a non-Latin script: `missing`
    (the post is not in the challenge's language). Otherwise
    `you must check` ("the script cannot tell").
19. `private` (post.md and every text file under `code`, skipping `.git`,
    `node_modules`, `vendor`, `build` and binary files; `code` is reached
    by following the entry's own `code` link to its target folder, once,
    so a linked repository is scanned, not silently skipped — inside
    that target no link is ever followed, wherever it leads, so the walk
    always ends by itself, even over a folder that links to itself: one
    that resolves outside the target is named its own finding, "a link
    outside the entry"; any other link found inside is named "a link,
    not read". A scan stops at 20,000 files or 200 MB read, whichever
    comes first, and is `missing` ("too large to check safely..."),
    never `ok`, beyond that bound. A file or folder under `code` that
    cannot be read is named on the line, "cannot be read (...)", with
    the fix, never passed over as `ok`): `ok` when
    none has a private key or token (the known key shapes, and a
    `secret`, `token`, `password` or `api key` set to 16 characters or
    more that is not a placeholder such as `your…`, `example…`,
    `xxxx…`), an e-mail address (other than at `example.com`, `.org`,
    `.net`), a home path (`/Users/…`, `/home/…` other than a service
    account, `C:\Users\…`), a local network address (`localhost` and
    loopback addresses are not one: setup prose may name them, rule 13
    still judges their form), a local machine name, or a secret file
    (`.env`, `*.pem`, `*.key`, `*.p12`, `id_rsa*`, `.netrc`). Every match
    on a line is judged on its own: a placeholder key or an
    `example.com` address earlier on a line never hides a real key,
    address or path later on the same line. `missing` names file, line
    and kind of every finding, never the finding itself ("remove it
    before the post or the repository is public"). A person (an agent
    may only propose it) can mark a finding reviewed and made up in
    `ENTRY/private-reviewed.json`, one entry per finding bound to its
    file, line, kind, and a hash of its exact text — the line's text, or
    for a secret file, a hash of the file's own contents, so editing the
    file (not just renaming it) asks again; a marked finding with
    `"confirmed": true` and a matching hash is left out of the `missing`
    list, an unconfirmed (agent-proposed) entry changes nothing, and a
    changed line or file no longer matches its hash and is asked about
    again. Marking one kind on a line never hides another kind on the
    same line. The line reports how many were marked reviewed (`ok` once
    every finding is); there is no flag or field that silences every
    finding at once. A `private-reviewed.json` that cannot be read or
    parsed is named on the line, with the fix, and drops no finding — it
    is never ignored in silence. A finding marked reviewed here is
    honored wherever entries are checked for private data, including
    `write done` before `validate` ever runs, not only by one of them.
20. `images`: every image of the post (`![text](source)`, including one
    whose text itself holds a bracketed `[…]`, and
    `<img alt="text" …>`) has a text, and a source that is a file exists
    beside `post.md`. `missing` names each image without a text ("describe
    the picture") and each missing file. No image: `ok`.
21. `ai` (`ai_allowed`): `yes` is `ok` and says whether the post names an AI
    tool. `no` is `missing` when the post names one ("AI help is not
    allowed in this challenge") and `you must check` when it does not (only
    the person can say none was used). A line that denies it ("No AI help
    was used") names no tool. `not found` is `you must check`.

### Only a person can say

22. `age` (`min_age` given) is always `you must check: only you can say you
    are N or older`; `min_age` not found is `you must check` too.
23. `team`: `no` is always `you must check: teams are not allowed; this entry
    is one person's own`; `yes` is `ok: teams are allowed`; `not found` is
    `you must check`.
24. `own work` is always `you must check: the entry is your own work, begun
    in the entry period, and the prior work is credited`.
25. `terms` is always `you must check: only you accept the rules pages` and
    lists them. None of these four lines is ever `ok` and none counts as
    `missing`.
26. The count line says how many lines are `ok`, `missing` and
    `you must check`, and the exit code follows the `missing` count only.

### Known gaps

Not built, by the owner's 2026-12-30 "use what exists, write one line, go
on": the rules file has no field for the template's hint sentences, so
every HTML comment counts as template text (assertion 11), and none for
"state your AI use", so assertion 21 cannot tell whether a statement is
asked for. A machine name without a local suffix (a bare host name) and a
secret in an unknown shape are not found. Whether a repository is public is
read from its answer to a signed-out request, which is right for most code
hosts and no proof. `validate`'s own private scan (`validate.bsh`) and
`write done`/`validate`'s guide-side one (`stages.go`) stay two separate
walks of `code` with the same rules, not one: `validate.bsh`'s runs as a
standalone Bash# script, a different compiled unit from the package
`stages.go` is part of, so sharing the one walk is a larger change than
this fix; each got the same bound, link and unreadable handling instead.

## Rule-dependent document outputs

The following qualifies G-10 through G-15 and the post-oriented validator
checks above. A prompt with `needs: ["pdf"]`, no `post`, `public_code` or
`demo` need, and no tags or required post sections is PDF-only. Other
prompts retain the existing post contract.

- Build checks the supplied folder and privacy, but does not require
  LICENSE, README or fresh-clone confirmation for a PDF-only entry.
- Demo records “not applicable”; Writing selects the entry folder without
  scaffolding a post. `write done` requires a non-empty `entry.pdf`.
- The validator requires a regular, readable `entry.pdf` with PDF header
  and end markers. This is a structural check, not a PDF parser or content
  review. Rendering, metadata, embedded content, privacy and conformance
  remain named person checks, as do language, attribution, AI disclosure
  and entry-count limits. The guide additionally scans the entry folder.
- Every `needs` value is accounted for. Supported values are `post`,
  `public_code`, `demo` and `pdf`; an unsupported value is `missing`, never
  an implicit pass. The guide independently demands the corresponding
  validator result and rejects unknown requirements.
- PDF bytes and the entry tree bind validation to the reviewed version.
  Changes lock submission again. The interactive person-confirmation gate
  and stop-before-publishing behavior still apply.
- After the person submits a PDF-only entry, `record-submitted --file
  RECEIPT` accepts a non-empty regular local receipt instead of a public
  URL; it records the path and does not send anything. Look back remains
  available only after recording submission.

`TestRequiredOutputsNeverPassSilently` and `TestPDFOnlyTeamNineStageReplay`
use made-up data. The replay models person decisions and a receipt solely
inside the test fixture; it is not evidence of any real submission or
owner approval. The unreadable-file timing test warms the script build
cache before its unchanged five-second walk limit.
