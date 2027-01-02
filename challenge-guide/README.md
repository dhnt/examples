# challenge-guide

Passing its checks is not full privacy clearance or permission to publish.

Walk from an online coding or AI challenge's rules to a mechanically checked draft entry in **nine fixed stages** — either **alone** or as a **team** — with one small resumable file per challenge.

`challenge-guide` never signs in, never fills in your browser session, never accepts terms, never votes or comments, and **stops before Submit**. It does not offer **Submit** until the entry validator (`validate.bsh`) and the guide's own privacy, heading, and clean-worktree checks pass and you type `yes` yourself in `confirm-person` on a terminal.

## For the agent

Do not build before the rules are confirmed and the idea is chosen. Ask before choosing a licence.

The person starts with “Help me enter a challenge.” Follow the short [agent runbook](WALKTHROUGH.md), derived from the completed Yearbook work. Ask one complete plain question at a time, do the technical work, and use `--json` on each operational guide command. Check exit status and stderr: errors may be plain text despite `--json`. Read `status` and `next` after each step; on failure follow the reported command or consult `--help`/`status`, explaining the blocker rather than forwarding a shell checklist.

Use existing Bashy/Bash#, Git and the toolchain in `go.mod` (Go 1.27, toolchain 1.27.5). The launcher uses PATH Go or Bashy's managed Go; missing toolchains may require downloads. Keep sibling `validate.bsh` available. Explain and obtain authorization for setup changes. Direct use avoids registration: `bashy --bashsharp ./challenge-guide.bsh --help`. Optional team/media/reminder tools retain their own dependencies but are not part of the short solo route.

The agent may record exact person answers for rules, idea and rough-demo choices; it must never invent them. **The final `confirm-person` still requires the person in their own terminal.** A chat-only replacement is not implemented. An agent must never run it, synthesize its answer or treat a prior general yes as confirmation.

A person who uses only the pages can instead answer, in Needs you, the one request that `confirm-request` raises; an agent may raise it and can never answer it (CONTRACT.md, G-18 to G-26).

## Draft wording approval

`write init` leaves explicit `[DRAFT GAP: ...]` markers for unknown facts, links, build evidence and disclosures; an idea proposal is not proof of implemented features. Replace gaps using the approved built page and verified records. Ask for the person's own motivation and learning words, show the complete final draft, then ask approval of that exact wording. Record only the actual response with `write done --full-draft-shown --own-words-asked --wording-approved --approval-note TEXT --state STATE --json`.

This is agent-recorded testimony, not secure person identification. Approval is bound to the primary draft's bytes (post or PDF); gaps, missing testimony or changed bytes block validation. Reinitializing or reapproving clears old validation and terminal confirmation. The final person-only terminal gate is unchanged. Ask for a ready date before `plan set`; never silently substitute today.

## Privacy limits — read before using any result

The guide and `validate.bsh` use separate pattern-based text scans. Neither inspects picture pixels or embedded image metadata; image checks such as alt text and file existence do not review their contents. NUL-containing files are skipped as binary. The Go guide also silently skips ordinary files larger than 2 MiB and files whose size metadata cannot be read. Its walk skips `.git`, `node_modules`, `vendor`, `build` and `.cache`; the validator has its own exclusions. Git history is not privacy-scanned. Unrecognized secrets, personal details and facts can escape the patterns even in scanned text.

Review the complete intended publication set separately, including images, metadata, skipped files/directories, releases and any Git history you will publish. A passing scan, a retained finding or `confirm-person` does not supply that missing coverage. These limits remain unresolved in this draft; do not describe its result as full privacy clearance.

## Agent command reference

From the `challenge-guide` directory, use the direct launcher or an existing registration. `./register.sh` changes command/skill configuration; it is not required for direct use. Check current official rules before initializing; bundled rules are examples.

```sh
bashy --bashsharp ./challenge-guide.bsh init --rules RULES.json --state STATE.json --json
bashy --bashsharp ./challenge-guide.bsh status --state STATE.json --json
bashy --bashsharp ./challenge-guide.bsh next --state STATE.json --json
```

Use an explicit private state path. Initialization refuses existing progress unless `--restart` is supplied; do not reset live state to get past a gate. The nine stages remain rules, idea, plan, build, demo, write, validate, submit and look back. See the [runbook](WALKTHROUGH.md) for the short route and [contract](CONTRACT.md) for detailed behavior. `submit` prints a checklist only; publication and browser operations are separate actions requiring the person's authorization and final control.

## Existing bashy examples started in place (never copied)

Check which sibling examples are available for your current stage and mode, or start one directly:

```sh
bashy challenge-guide tools
bashy challenge-guide tools --mode team
bashy challenge-guide launch challenge-finder
bashy challenge-guide launch challenge-finder -- --site dev.to
bashy challenge-guide launch brainstorm status
```

Known limits: `team-setup` currently starts only `brainstorm` (starting `whiteboard` and group chat together in one step is not built yet — start them separately); `whiteboard` has no read-only mode and runs `whiteboard install` before first use; `klatch` group chat needs its own server; `brainstorm` browser voting suits a cooperating group rather than a formal election.

See [CONTRACT.md](CONTRACT.md) for the exact assertions (`G-01` to `G-16` and `R-01` to `R-11`).

## Tests

```sh
GOWORK=off bashy go test ./...
```

All tests run offline with stand-in scripts, fixed clocks, and fictitious participants.

### PDF-only challenges

For a prompt requiring only a PDF, use `needs: ["pdf"]` with empty tags and
required sections. `build check --repo-dir DIR` checks the working folder;
`demo set` records that no demo is required. `write init --entry-dir DIR`
selects the folder without creating a post. Put the completed document at
`DIR/entry.pdf`, then run `write done` and `validate` as usual.

Validation checks PDF header/end markers and reports content review as a
person-only check; it cannot inspect rendering, embedded material or PDF
metadata. Unknown required output types block validation. The person must
review all reported checks before confirming and submitting. Afterwards,
a private local receipt can be recorded with `record-submitted --file
RECEIPT` when the submission has no public URL. No command sends the PDF.
