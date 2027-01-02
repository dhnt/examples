# Manual posting contract

A trusted host sets POSTING_OWNER=true only for an authenticated owner and
keeps the files private. Missing or other values deny all four verbs.
Never take this decision, the recipe, the opener or the output path from a visitor.
Use Bashy and its managed Go toolchain. Bundled recipes resolve beside the script.

    bashy posting.bsh sheet RECIPE PLACE DRAFT NEW_FOLDER [--json]
    bashy posting.bsh open RECIPE PLACE DRAFT FOLDER [--json]
    bashy posting.bsh approve RECIPE PLACE DRAFT FOLDER [--json]
    bashy posting.bsh check RECIPE PLACE DRAFT FOLDER [--json]

Use recipes/marketplace.json item, recipes/nextdoor.json item or event, or
recipes/comment.json comment (for a plain comment on a post, such as LinkedIn
or DEV). Supply JSON like sample.json, or {"page": "...", "text": "..."} for a
comment. Optional photos are ordered filenames beside the draft. Only JPEG and
PNG are accepted. Show sheet.html and only the upright, metadata-free copies
beside it. JSON returns the page path and approval state (and placement details
for open). Bashy can replace a leading home directory with the literal $HOME.
Resolve that prefix only, without evaluating the path. Keep the originals and
the page unchanged for review.

Side-by-side manual opening (`open`) is the default whenever a site's terms or
record forbid automation. `open` creates a new folder or verifies an existing
folder matches the fresh preview, then opens both in the person's default
browser: the target site on the left (about 60%) and the local private
sheet.html on the right, each in its own window with no new tabs in other
windows (macOS with Chrome as default browser first). Where windows cannot be
placed (another system or browser), both open normally and the output says so.
Only http and https site addresses are accepted; other schemes or private
details are refused before any opener runs. Bashy never reads, fills or clicks
on the site. The person pastes and submits; any post or comment address they
give back is recorded as now. Offline tests set POSTING_OPENER to a stand-in
opener so no browser window opens.

Only after showing the page and getting explicit owner confirmation, run
approve with APPROVE on its own line on stdin. Other input cancels.
Regenerate and compare the page and ordered copies before creating a private
approval.json once. Check also compares this record to the fresh preview.
Changes require a fresh folder and approval. Only successful approval can
return a filled share URL. No uploads, sign-in, delivery or page automation.

A trusted site file names a site, official status (available, unavailable,
needs approval or not checked) with source, and places keyed by ID. Each
place supplies name, ordered steps, fields including text, and source covering
the form, steps and limits, plus an HTTPS page unless fields includes page (in
which case the draft supplies one http or https post address and text only).
Use steps_source to override.
Sources are HTTPS references or "not checked". Omit unknown limits. Supply
one positive limit (characters) or encoded_limit (percent-encoded length).
Only the documented ShareKit form supports share. Status never enables sending.
Title and price go above the body unless separate fields. Preserve any supplied
public link in full. Block likely private details before rendering. Pattern checks
cannot catch everything. Run bashy go test ./... for offline checks.

The first build needs Go 1.25 or later and the pinned Go Unicode tables
for privacy checks. Once cached, no network is needed. Keep each image
at or below 64 MiB and 50 megapixels. The page works locally with its
adjacent photos. Only opening a site or filled link needs internet access.

Read UTF-8 and UTF-16 with or without a byte order mark.
Use LF for line breaks on the page and in the approval. Check each
public field separately, including decoded link content. Allow dates and
eight-digit link IDs. Never include source filenames in public text checks.
Name the field and problem in a single sentence on refusal. Show the site
host beside the button and clear fully transparent pixels in PNG copies.
Mark copied fields with a green check mark, highlight the last copied field,
count copied and required fields left with jump links, let Copy again and
Start over work across reloads (storing only copy state, never field values),
announce copy results for screen readers, and report refused clipboard access
without marking the field.
