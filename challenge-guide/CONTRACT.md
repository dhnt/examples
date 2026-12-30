# challenge-guide contract

Behavioural contract for the challenge-guide skill-scripts. This file is
shared: the "remind" part below belongs to `remind.bsh`; the "validate"
part is added by the entry-validator card. Each part has one assertion
per rule, checked by that script's Go tests (no network, no real clock,
no real schedule or notify in tests).

Inputs shared by both parts:

- `rules.json` — one file per challenge, schema `challenge-rules-1`
  (name, site, url, read_on, starts, ends, winners_on, team, min_age,
  ai_allowed, language, prompts, prizes, credit_prior_work, notes).
  A fact not on the challenge page is "not found", never guessed.
- `state.json` — one small file per challenge, schema
  `challenge-guide-state-1`: `{"ready_on":"YYYY-MM-DD","stage":"build",
  "submitted":false,"sent":[]}`. `ready_on` is the person's own ready
  date, `stage` is one of rules, idea, plan, build, demo, write,
  validate, submit, look back, `submitted` records that the person
  submitted, and `sent` holds the reminder ids already delivered.

## remind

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

## validate

Added by the entry-validator card.
