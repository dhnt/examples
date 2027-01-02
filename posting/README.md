# Prepare a post

To get started, ask your assistant to set up the **Posting** example from
the [Bashy examples collection](https://github.com/dhnt/examples) on your computer.

Ask your assistant, “Make a posting sheet for Facebook Marketplace,”
“Help me post on Nextdoor,” or “Open a comment sheet for this post” (for
example on LinkedIn or DEV). For Nextdoor, say whether you want to list
an item or announce an event.

Give your assistant a title, description, public link, price if needed,
and any JPEG or PNG photos in the order you want. For a plain comment,
give only the post’s web address and your comment text. Leave out home
addresses, phone numbers, email and payment details.

For sites whose terms or records forbid automation, opening the site and
your posting sheet side by side is the default:

1. Ask your assistant to open your posting sheet (`bashy posting open ...`).
   On macOS with Chrome as your default browser, the site opens in its own
   window on the left (about 60% of the screen) and your private
   **sheet.html** opens in its own window on the right, without adding tabs
   to your other windows. On another system or browser where windows cannot
   be placed side by side, both open normally and Bashy tells you.
2. Check the words, price, link and pictures on the sheet. The photo copies
   have saved location details removed. Look for visible house numbers, mail
   or reflections too. If you need a change, ask for a new sheet.
3. Click **Copy** beside each field on the right and paste it on the site on
   the left. Copied fields keep a green check mark, change to **Copy again** so
   you can copy as often as needed, and track progress and required fields left
   at the top (**Start over** clears the marks). Choose the numbered photos from
   the page’s folder if you have them. For a Nextdoor event, your assistant can
   give you a link that fills in the text after you approve.

Bashy never reads, fills or clicks on the site. Only you publish or submit.
Check the audience and preview first. After you submit, give the published
post or comment address back to your assistant to record it. If the site
stalls, look for your post before trying again.

For a plain comment on a post, use `recipes/comment.json comment`.
For a whole-sale sheet for a Facebook group, use `recipes/marketplace.json sale`.
Garage sale owners can fill both item and whole-sale sheets from their catalog.
See the [garage sale instructions](../garage-sale/README.md).
