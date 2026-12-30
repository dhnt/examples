# The talk

One example conversation, start to end: from having only an assistant and
nothing installed, to a first list of programs. Ten short questions, each
with a suggested answer where one makes sense, then the list. Plain words
first: a command name only appears once the founder is shown how to run
one themselves. About ten minutes.

## Before anything is installed

> **Founder:** I keep hearing about grants and accelerators for startups
> like mine. Can you help me find which ones actually fit?
>
> **Assistant:** Yes. First, the program I use for this: it's free, and
> I'll install it now. Okay?
>
> **Founder:** Yes.
>
> **Assistant:** Done. I'll ask ten short questions about your company —
> they're saved only on this computer, never sent anywhere, and I'll use
> them to sort a list of real programs into what's worth your time.

## Ten questions

> **Assistant:** **What's your company called?** You can use a working
> name if you haven't incorporated yet.
>
> **Founder:** Riverbend Labs.
>
> **Assistant:** **One sentence: what are you building, for whom?**
>
> **Founder:** A tool that helps small clinics schedule follow-up calls.
>
> **Assistant:** **Country or region you operate from?** I'd suggest
> *United States* unless you're elsewhere.
>
> **Founder:** United States.
>
> **Assistant:** **Which US state, if any?**
>
> **Founder:** Ohio.
>
> **Assistant:** **Product stage — idea, mvp, or revenue?** *mvp* means
> you have something people can try.
>
> **Founder:** mvp.
>
> **Assistant:** **Solo founder?**
>
> **Founder:** Yes.
>
> **Assistant:** **Incorporated yet?**
>
> **Founder:** No, not yet.
>
> **Assistant:** **Total funding raised so far, in USD — 0 if none?**
>
> **Founder:** 0.
>
> **Assistant:** **Willing to give equity to an accelerator or fund?**
> Saying no keeps your list to equity-free money only; you can change
> this later and run the list again.
>
> **Founder:** No, not right now.
>
> **Assistant:** **Hours you can spend per application this month — low,
> medium, or high?**
>
> **Founder:** Medium.
>
> **Assistant:** That's all ten. Saved to one file on this computer, and
> it's not readable by anyone else at the file level either.

## The first list

> **Assistant:** A short list, not fifty tabs: up to 4 fair and 4 long
> shot, plus up to 4 safe (capped at 2 when credits would otherwise crowd
> out everything else), checked-at-the-source ones first. Here's `programs`
> for you today, with its money text shortened to fit one line — the real
> output also prints each row's own page and its AI-answer-use rule in
> full, as shown below:

```
programs: 386 from https://github.com/geekguyadarsh/awesome-zero-equity-startup-grants (MIT licence), pinned c004e412e3bf2ae0ecadc27fbf5b79910817ecff, read 2026-12-30 — Program list from geekguyadarsh/awesome-zero-equity-startup-grants (MIT licence).
SAFE  AWS Activate Credits — ... · equity not found · effort low · deadline Open year-round on a rolling basis; ... · read 2026-12-30
    https://aws.amazon.com/startups/credits/
    AI-answer rule: Explicitly offers an official 'Apply using your AI agent' page ... requiring the human founder to approve, review and submit
    self-serve credit or discount, not a competitive review — ask whether a registered company is needed
LIKELY EASY, NOT CHECKED  Mercury Perks — Over $500,000 in bundled partner credits and software discounts · equity 0% (Non-dilutive) · effort low · deadline Rolling for Mercury startup account holders · not checked — check the page first
    https://mercury.com/perks
    AI-answer rule: not found
    self-serve credit or discount, not a competitive review — ask whether a registered company is needed
FAIR  NSF America's Seed Fund (SBIR/STTR) — Up to $2,000,000 USD in seed funding for early-stage R&D · equity 0% ... · effort medium · deadline ... · read 2026-12-30
    https://seedfund.nsf.gov/
    AI-answer rule: Proposers are encouraged to indicate the extent AI was used ... (NSF reviewers are prohibited from uploading proposal content to non-approved AI tools)
    grant, fund or fellowship; rolling or fixed deadline, no cohort selection published — ask whether a registered company is needed
FAIR  Emergent Ventures — ... · equity not found · effort medium · deadline ... · read 2026-12-30
    https://mercatus.tfaforms.net/5099527
    AI-answer rule: Prohibited except for proofreading — 'no longer accepts AI-written applications'
    grant, fund or fellowship; rolling or fixed deadline, no cohort selection published — ask whether a registered company is needed
FAIR  Google for Startups US — ... · equity 0% ... · effort medium · deadline ... · read 2026-12-30
    https://startup.google.com/programs/accelerator/united-states/
    AI-answer rule: Accelerator — not found. Linked Cloud Program — screens applicant websites for AI-generated content
    checked at the source; no cohort selection published; no region/stage field to match — ask whether a registered company is needed
FAIR  Microsoft Imagine Cup — Imagine Cup Champion: $250,000 USD cash + $1,000,000 USD in Startup Credits; ... · equity 0% ... · effort medium · deadline ... · read 2026-12-30
    https://imaginecup.microsoft.com/en-us/support/faq
    AI-answer rule: not found (automated submissions/bots banned; no stated rule on AI-drafted written answers)
    checked at the source; no cohort selection published; no region/stage field to match — ask whether a registered company is needed
LONG SHOT  O'Shaughnessy Fellowship — $10,000 to $100,000 USD ... · equity 0% ... · effort medium · deadline ... · read 2026-12-30
    https://www.osvfellowship.com/
    AI-answer rule: Permitted to sharpen answers the applicant wrote themselves; generic AI answers are penalized
    cohort/batch selection — ask whether a registered company is needed
LONG SHOT  GitHub Secure Open Source Fund — $10,000 USD per project ... · equity not found · effort medium · deadline ... · read 2026-12-30
    https://github.com/open-source/github-secure-open-source-fund
    AI-answer rule: not found
    cohort/batch selection — ask whether a registered company is needed
LONG SHOT  XPRIZE Global Competitions — $1,000,000–$100,000,000+ · equity 0% ... · effort medium · deadline ... · not checked — check the page first
    https://www.xprize.org/competitions
    AI-answer rule: not found
    cohort/batch selection — ask whether a registered company is needed
LONG SHOT  Wellcome Research Funding Schemes — £250,000–£5,000,000+ · equity 0% ... · effort medium · deadline ... · not checked — check the page first
    https://wellcome.org/research-funding/schemes
    AI-answer rule: not found
    cohort/batch selection — ask whether a registered company is needed

305 more that fit (215 safe, 33 fair, 57 long shot not shown; 85 does not fit) — see them with `programs --all` or `programs --bucket NAME`.
```

> Only 2 of these are credits or discounts (AWS Activate Credits, Mercury
> Perks) even though "safe" otherwise means exactly that — the list
> doesn't let credits crowd out real grants and fellowships. Every row
> shows equity even when it's 0%, and the "ask whether a registered
> company is needed" line showed up because you said you weren't
> incorporated yet — say yes next time and it goes away. Nothing here is a
> percent chance unless a program's own page publishes one — none of
> today's do.
>
> **Founder:** This one says "SAFE" and this one says "LIKELY EASY, NOT
> CHECKED" — what's the difference?
>
> **Assistant:** We only call a program "safe" once we've actually read
> its own page ourselves — that's the "read 2026-12-30" at the end.
> "Likely easy, not checked" means it looks like a self-serve credit by
> its listing, but nobody's read the real page yet, so check it first.
> "Stale" (you won't see it here) means we read it, just more than 30
> days ago — worth a re-check before you spend time on it.
>
> **Founder:** I saw a blog post naming LaunchKC Grants Competition for
> companies like mine — why isn't that here?
>
> **Assistant:** It's in the "does not fit" count: LaunchKC gives its
> winners a year of office space in Kansas City, and you told me Ohio, so
> it's marked "needs a move to Kansas City, Missouri" instead of being
> shown as if it fit. `programs --bucket "does not fit"` shows it and
> every other reason something was left out.
>
> **Founder:** What about the other 305 that fit?
>
> **Assistant:** `programs --all` prints every one of them, or
> `programs --bucket fair` (or `safe`, `'long shot'`, `'does not fit'`)
> prints just one bucket in full.
>
> **Founder:** Got it. What if I'm open to equity later?
>
> **Assistant:** Answer that question differently next time you run
> `profile`, then run the list again — accelerators and funds that take
> equity will show up as long shots instead of "does not fit."
>
> **Founder:** This is exactly what I needed — ten minutes and I have a
> real list instead of fifty tabs.
>
> **Assistant:** That's it. Nothing here was sent anywhere, and nothing
> gets filled in or submitted until you ask — this just tells you where
> to spend your time first.

## What this does not do

The list never fills a form, sends anything, or opens a browser by
itself; it also never invents a chance of winning. When you're ready to
file, `founder-bootcamp go TRACK STEP` and `takeover` open the real site
in your own browser — you log in, the agent fills, you upload, sign, pay
and submit.
