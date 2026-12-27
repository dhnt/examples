# Open a posting sheet

The owner reviews a draft in a private terminal. The sheet works offline.
Nothing here signs in, opens a browser, uploads photos or publishes a post.

## First try

From this folder with Bashy and Python 3 installed, run

```sh
mkdir -p private
bashy posting.bsh recipes/marketplace.json item sample.json private/first.json
```

Use the sample for practice only. Press Enter to stop. For your own post,
copy sample.json to private/draft.json and replace the sample details.
Use a public page anyone may see. Check the pictures for house numbers,
mail and reflections. Export copies without location information and give
each new picture a new filename. The sheet only lists the names.

Choose one of these commands. Use a fresh approval filename each time.

```sh
bashy posting.bsh recipes/marketplace.json item private/draft.json private/one.json
bashy posting.bsh recipes/nextdoor.json item private/draft.json private/two.json
bashy posting.bsh recipes/nextdoor.json event private/draft.json private/three.json
```

1. Read the destination, price, text, link and photo list. Check that the
   page behind the link also keeps your contact and payment details private.
   If something is wrong, press Enter, edit the draft and open a new sheet.
2. Type **APPROVE** and press Enter to keep a private record. Wait for
   “Approval saved.” If saving fails, pick a fresh filename and run again.
3. Follow the steps on the sheet. Opening a filled link shares the text with
   that site. You still choose whether to publish. If you change anything,
   stop and approve the revised sheet first. Check for an existing post on
   the site before repeating a failed submission.

## Use from another app

Keep recipes and records under the host's control. The standalone command
assumes the terminal belongs to the owner. Never expose it as a public
endpoint. In Python, pass the host's trusted boolean decision as `owner`
on every call. The draft cannot grant access.

- Call `prepare(recipe, place, draft, owner=...)` with decoded JSON objects.
  Supply only public title, text and HTTPS link plus optional price string
  and ordered photos. Private fields are rejected. Pattern checks catch
  common mistakes and cannot guarantee removal of personal information.
- Keep the resulting sheet on the host. Show it with `display(recipe, sheet)`.
  Only on explicit confirmation call `approve(sheet, path, owner=...)` with
  that same unchanged sheet. Store the file privately outside version control.
- To check a record, pass a freshly prepared sheet to
  `matches(sheet, path, owner=...)`. The record covers the final copy including
  line breaks, destination and ordered photo names. The host must keep the
  corresponding exports immutable. A record proves no delivery.

## Add a manual form

Copy recipes/marketplace.json. Set the site label and a place key of your
choice. Give each place a name, HTTPS page, fields and plain-language steps.
Include text in fields. Include title and price if entered separately, otherwise
they go above the body. Photos are always a checklist. Use an optional
positive `limit` in characters or `encoded_limit` in percent-encoded characters.
Omit both for an unchecked limit. The sheet reserves space for the public link.

The place source covers the page, fields, limits and steps. Use steps_source
for separate instructions. Supply an HTTPS reference or “not checked”.
Official status is “available”, “unavailable”, “needs approval” or “not checked”
with its own source. It never enables posting. The only supported share
format is the documented Nextdoor ShareKit page in recipes/nextdoor.json.
Review trusted recipes before installation. No script or API fields are accepted.

Run `python3 -B -m unittest -v` here for offline checks.
