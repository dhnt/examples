# challenge-guide

Walk from an online coding or AI challenge's rules to a validated, ready-to-publish entry in **nine fixed stages** — either **alone** or as a **team** — with one small resumable file per challenge.

`challenge-guide` never signs in, never accepts terms, never votes or comments, and **stops before Submit**. It does not offer **Submit** until the entry validator (`validate.bsh`) passes and you confirm the person-only checks yourself.

## Quick start (plain steps)

Register the command and skill once, or run `challenge-guide.bsh` directly:

```sh
./register.sh
bashy challenge-guide init --rules challenges/dev-new-year-2026/rules.json
bashy challenge-guide status
bashy challenge-guide next
```

You can stop and come back on another day: `status` and `next` read your challenge's `state.json` file (stored under `$CHALLENGE_GUIDE_DIR`, default `~/.local/share/bashy/challenge-guide/<challenge>/state.json`, mode `0600`) and pick up right where you left off. Add `--json` to any command for structured output.

## The nine stages

Every challenge uses its own `rules.json` file (`schema: "challenge-rules-1"`), so entering a new challenge needs no code change.

1. **`rules` — Rules and who may enter** (`challenge-finder`, `desk/viewer`, `desk/form`)
   Checks that `rules.json` was read within the last 30 days and that the deadline has not passed. If the rules forbid teams (as in the DEV New Year Challenge), the guide says so and picks **alone** automatically. You review age, residence, employer policy, and licence terms, then confirm:
   ```sh
   bashy challenge-guide rules confirm --by "Alex Rivera"
   ```
2. **`idea` — Pick one idea** (`brainstorm` and `whiteboard` for teams; up to three pitches for solo entrants)
   - **Alone:** record up to three ideas scored against the judging points, then choose one (`idea propose`, then `idea choose --id ID`). No plan or build starts until you choose.
   - **Team:** start the shared apps on one computer so teammates join by link (`team-setup --start-brainstorm`), collect private ideas (`idea propose --by PERSON`), reveal all ideas together (`idea reveal`), cast up to three votes each (`idea vote --by PERSON --picks 1,2`), and close the poll (`idea close-vote`). A tie for first place automatically opens a Round 2 runoff with only the tied ideas until the team confirms the winner (`idea confirm`).
3. **`plan` — Plan with dates and reminders** (`remind.bsh`, `calendar`, `board`)
   Pick your own ready date ahead of the official deadline (at least 3 days early is recommended), note what can be cut if time runs short, assign team roles (`--role "Maya Chen=demo"`), and save an `.ics` calendar file (`--ics reminders.ics`) or schedule `remind.bsh` for due-date alerts.
4. **`build` — Build and test** (any coding assistant with `bashy weave`)
   Work in a fresh repository created **after** the official start time (`starts` in `rules.json`). `build check` verifies `LICENSE`, `README.md`, commit dates inside the entry window, prior-work credits, a clean fresh-clone run (`--fresh-clone-ok`), and scans for accidental secrets, tokens, emails, or home paths before anything is made public.
5. **`demo` — Record or deploy the demo** (`film`, `video`, `demo-queue`, `founder-bootcamp`)
   Approve the script and rough draft first (`--rough-approved`), rehearse on two devices when entering as a team (`--rehearsed`), and back up your brainstorm session (`team-backup`).
6. **`write` — Draft the submission post** (`desk/notepad`, `desk/viewer`)
   `write init --entry-dir ./entry` creates `entry/post.md` from the prompt's template in `rules.json` (required tags, attribution line, `##` headings, repository and demo links, prior-work credits, and AI disclosure) with no leftover HTML comment hints. Edit the post in your own words, then run `write done`.
7. **`validate` — Check every rule** (`validate.bsh`)
   Runs `validate.bsh` against `rules.json` and `entry/`, binding the result to the exact SHA-256 of `post.md` and git `HEAD` commit of your code. Editing either file afterward marks validation out of date until `validate` passes again. Review every `you must check` item (age, solo/team rule, own work, accepting official terms) and run `confirm-person`.
8. **`submit` — You publish in your own browser**
   Once `validate` passes with zero missing items and `confirm-person` is recorded, `submit` prints your final browser checklist and **stops**. You sign in, accept the official terms and any sponsor side form, and publish yourself. Afterward, record the live link (`record-submitted --url https://...`), which stops pre-deadline reminders while keeping the winners-day reminder.
9. **`look back` — Save what you learned** (`bashy kb`, `desk/notepad`)
   Record at least one lesson and any improvement to the guide (`look-back --lesson "..." --repair "..." --kb-note look-back.md`).

## Existing bashy examples started in place (never copied)

Check which sibling examples are available for your current stage and mode, or start one directly:

```sh
bashy challenge-guide tools
bashy challenge-guide tools --mode team
bashy challenge-guide launch challenge-finder
bashy challenge-guide launch challenge-finder -- --site dev.to
bashy challenge-guide launch brainstorm status
```

Known limits noted by `tools` and `team-setup`: `whiteboard` currently has no read-only mode and runs `whiteboard install` before first use; `klatch` group chat requires its own server; `brainstorm` browser voting is built for a cooperating group rather than a formal election.

See [CONTRACT.md](CONTRACT.md) for the exact assertions (`G-01` to `G-16`).

## Tests

```sh
GOWORK=off bashy go test ./...
```

All tests run offline with stand-in scripts, fixed clocks, and fictitious participants.
