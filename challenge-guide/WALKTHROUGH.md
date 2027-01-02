# Agent runbook: “Help me enter a challenge”

This short route follows the completed Yearbook work:
agree an idea, build, show the page, revise, check the exact publication set,
then hand publication controls to the person. It does not claim the Yearbook
sessions completed this guide's gates. Earlier scripted rehearsals are not fresh
agent acceptance. The current final `confirm-person` gate still requires the
person's terminal; no chat-confirmation replacement is implemented.

## How to lead

Speak plainly and ask one complete question at a time. Do the technical work;
do not give the person a command list. Discover existing Bashy tools before
installing anything. Use this guide's `--help` and `--skill`, then use `--json`
with every operational guide command and an explicit private `--state` path.
Check exit status and stderr too: errors may be plain text even with `--json`.
After each step, read `status --json` and `next --json`. On failure explain the
blocker; follow its reported command or consult `--help`/`status`. Do not advance
or pretend every error response supplies a command.

Record rules, idea and rough-demo choices only from the person's exact answer
to the complete question. Never invent an answer, shorten away conditions, or
run `confirm-person` for them. Work on copies when preparing changes; do not
replace a live review page's state. Keep private records outside public files.

Do not build before the rules are confirmed and the idea is chosen. Ask before choosing a licence.

## The nine stages, with the assistant doing the work

1. **Rules:** use the finder and official pages; verify dates/time zone,
   eligibility, deliverables and rights. Prepare rules, run `init --rules FILE
   --state STATE --json`. Ask the full eligibility question in plain language.
   Record only the person's answer through `rules confirm --state STATE --json`;
   stop on an unknown condition. Do not adjust dates to make a closed entry pass.
2. **Idea:** suggest one feasible idea tied to the rules. Ask whether the person
   wants it; use `idea propose` and record the agreed `idea choose`, with `--json`.
   Yearbook became a personal year-in-review, not a fictional account of real work.
3. **Plan:** agree a ready date before the deadline and a small fallback;
   `plan set --ready-on DATE --state STATE --json`. No reminder is required.
4. **Build:** implement the agreed project, document dependencies/licence and
   credits, test it, and run its README from a clean clone. Only then use
   `build check --repo-dir DIR --fresh-clone-ok --state STATE --json`.
5. **Demo:** show the actual page using an existing viewer/browser tool. Exercise
   its actions, not just a GET request. Ask what should change, make changes on a
   copy, show again. Record `demo set` with `--rough-approved --json` only after
   explicit approval. Keep fictional samples visibly labelled; inspect raw images
   too, since captions do not travel with every image use.
6. **Write:** use `write init --entry-dir DIR --state STATE --json`; draft factual
   text and ask for the person's own why and learning words. Replace every
   `[DRAFT GAP: ...]` with verified facts, show the COMPLETE final draft, and ask
   approval of that exact wording. Remove invented scaffold
   URLs and claims. Never call a repository or download public before it exists.
7. **Validate:** inventory the exact source, page, images, metadata, posts and
   release files. Check privacy and claims separately from text patterns; use a
   second assistant's look if available. Run `write done --full-draft-shown --own-words-asked --wording-approved
   --approval-note TEXT` with the exact supplied answer, then `validate`, both
   with `--json`. These flags are recorded testimony, not verified identity.
   Missing/gapped/changed drafts require a new review and answer. Report missing
   coverage and fix blockers. See README scan limits.
   Code publication, if needed for entry links, requires a separate explicit yes
   to the exact files; verify public readback and actual downloads afterward.
   Do not publish merely to obtain a green validator. Revalidate changed content.
8. **Submit:** stop at the current person-only terminal gate. Tell the person
   exactly why the guide cannot finish through chat alone. Never run or fake
   `confirm-person`; this is the present fresh-agent acceptance boundary.
   For a person who uses only the pages, run `confirm-request`: they answer it in Needs you, then run it again.
   After the person completes it and separately authorizes browser preparation,
   an existing Bashy browser tool may fill the approved post in the live form;
   read back the visible fields and stop before Publish. The guide itself does
   not fill forms. The person handles sign-in, terms and the final Publish click.
   Record the resulting verified URL only afterward, never a predicted address.
9. **Look back:** draft any requested follow-up comments for review, without
   posting them automatically; record lessons with `look-back --json`. Keep
   unresolved guide limitations separate from a successful published entry.
