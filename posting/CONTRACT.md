# Manual posting contract

A trusted host sets POSTING_OWNER=true only for an authenticated owner and
keeps the files private. Missing or other values deny all three verbs.
Never take this decision, the recipe or the output path from a visitor.
Use Bashy and its managed Go toolchain. Bundled recipes resolve beside the script.

    bashy posting.bsh sheet RECIPE PLACE DRAFT NEW_FOLDER [--json]
    bashy posting.bsh approve RECIPE PLACE DRAFT FOLDER [--json]
    bashy posting.bsh check RECIPE PLACE DRAFT FOLDER [--json]

Use recipes/marketplace.json item or recipes/nextdoor.json item or event.
Supply JSON like sample.json. Optional photos are ordered filenames beside
the draft. Only JPEG and PNG are accepted. Show sheet.html and only the
upright, metadata-free copies beside it. JSON returns the page path and
approval state. Bashy can replace a leading home directory with the literal
$HOME. Resolve that prefix only, without evaluating the path. Keep the originals and the page unchanged for review.

Only after showing the page and getting explicit owner confirmation, run
approve with APPROVE on its own line on stdin. Other input cancels.
Regenerate and compare the page and ordered copies before creating a private
approval.json once. Check also compares this record to the fresh preview.
Changes require a fresh folder and approval. Only successful approval can
return a filled share URL. No uploads, sign-in, delivery or browser control.

A trusted site file names a site, official status (available, unavailable,
needs approval or not checked) with source, and places keyed by ID. Each
place supplies name, HTTPS page, ordered steps, fields including text, and
source covering the form, steps and limits. Use steps_source to override.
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
