# Selling guide contract

One assertion per step of [TALK.md](TALK.md). The skill-script holds no
selling logic of its own: it reuses `examples/garage-sale` (the shop, and
its `publish-outpost`/`unpublish-outpost` verbs for the public link),
`examples/posting` (the sheets, through garage-sale's `sheet.sh`) and
`examples/storefront` (daily and closing order reads). State lives in one
`state.json` beside the shop, so a new session continues where the last
one left off.

1. Before the first question, nothing exists: no shop folder, no state file.
2. Naming items never asks for a path, a command, or a technical word; a
   list of plain names is enough to seed the catalog.
3. Declining a photo does not block any later step; an item with no photo
   is still sellable.
4. A suggested price is offered but never applied without the person's
   agreement; an explicit different price always wins.
5. Pickup day, time and place are stored as the person's own words; no
   street address is required to reach this step.
6. With no payment choice, cash at pickup is the default and is never
   silently replaced once chosen.
7. A sale name is optional; an unset name falls back to "Garage sale" (the
   shop's own default), never to an empty or placeholder string.
8. `preview DIR` starts a loopback-only preview of every answer so far before
   any public action is possible. After `item set`, refreshing that same
   preview shows the correction without restarting it.
9. A correction after the preview (item, price, pickup, payment, or name)
   changes only the named field and asks no further numbered question.
10. The store is registered as a shaped app, and published with a public
    link and QR code that need no dhnt.io account to open, only after an
    explicit yes; refusal or silence leaves the shop unregistered or
    unpublished and no link is shown.
11. Each posting sheet (Nextdoor or Facebook) is shown to the person, in
    full, before being offered for posting; the skill-script never posts,
    signs in, or uploads on the person's behalf — only the person publishes.
12. A daily check reports reserved items without changing anything; running
    it twice reports the same reservations, not duplicates.
13. Closing the sale unpublishes the shop (strangers can no longer open
    it), records that the session is done, and surfaces any order not yet
    marked paid or picked up; it does not alter stock, orders, or
    payments by itself.
14. Restarting the skill-script after any step resumes from the saved state
    without repeating finished steps or re-running confirmed actions.
15. The whole path from the first sentence to a reserved item needs at most
    seven numbered questions; free-form corrections and later steps (open,
    post, daily check, close) are not counted against that limit.
16. A suggested price, pickup slot, or payment choice is always the
    assistant's own first guess (price from the item's words and
    condition, not a lookup table; pickup defaulting to the nearest
    weekend window; payment defaulting to cash) — never applied without
    the person's agreement (assertion 4), and a correction to any earlier
    answer, including the sale's name, is a free-form fix, never a new
    numbered question (assertion 9).
17. Step 0 (install, account, pairing) reuses bashy's own installer and
    `outpost register` pairing exactly as they stand; this round builds no
    new code for it, only the words the assistant says at each
    confirmation. Step 6's optional-helper question only drafts a job's
    title, its done-criteria, and a price left to the person; it names
    `examples/paid-work` for the dhnt path and otherwise Freelancer.com or
    Upwork, and never creates a job, posts, pays, or signs in by itself.
18. Closing (step 7) reports, before unpublishing: which catalog items
    were part of a closed order ("sold"), which were not ("left over"),
    and the total of closed orders' amounts ("earned"); the three choices
    offered for a left-over item (keep it, lower the price, give it away)
    are the person's own, unrecorded as a command, and change nothing by
    themselves.
19. If the shop's orders cannot be read, closing stops there: it fails
    visibly, prints no sold/left-over/earned report (never "nothing
    sold" or "$0.00" standing in for unknown data), does not unpublish
    the shop, and does not mark the session closed.
20. If unpublishing fails while closing, closing fails too: it reports the
    reason, never prints "Closed.", and does not mark the session closed
    (the sold/left-over/earned report may already have printed, since the
    shop is still reachable until unpublish succeeds).
21. Making the link public marks `link_confirmed` only when a public
    address was actually shown; an unpaired computer's "no public address
    yet" outcome (assertion in `examples/garage-sale`) leaves
    `link_confirmed` false, so a later `link` is not skipped as already
    done.
22. If the shop's catalog cannot be read, closing stops there too, the
    same as assertion 19 for orders: it fails visibly, prints no
    sold/left-over/earned report, does not unpublish the shop, and does
    not mark the session closed.

23. Updating an item keeps its omitted condition and photo, its stock and its
    position. New items start with stock 1. Photos use the item ID and a
    lower-case extension, so identical source filenames do not collide.
24. On Windows, preview explains before building that it is unavailable and
    directs the person to open the shop instead.

## Known gaps

Not built this round (the owner's 2026-12-30 "use what exists, write one
line, go on"), added to card 7cf970537838: step 0 (install bashy, make a
dhnt.io account, pair this computer — each a separate, larger piece of
work than this skill-script; assertion 17) and the own-Facebook-Page API
lookup. Step 6's contractor draft (assertion 17) and step 7's sold/left
over/earned report (assertion 18) are now built, simple and text-only, so
they are no longer listed here.

