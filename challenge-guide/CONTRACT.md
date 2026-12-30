## validate (`validate.bsh`)

`challenge-guide validate [--online] RULES.json ENTRY [PROMPT_ID]` checks one
challenge entry (a folder with `post.md`, links in it and a `code` folder)
against the challenge's rules file (schema `challenge-rules-1`: `name`, `url`,
`rules_urls`, `starts`, `ends`, `prompts[]` with `id`, `title`, `entries_max`,
`tags`, `required_sections`, `optional_sections`, `needs`; `language`,
`ai_allowed`, `team`, `min_age`, `credit_prior_work`). It is the "validate"
stage of the guide: it says what is missing before the person submits, and it
never submits, publishes, signs in or changes the entry.

Output: a first line naming the challenge and its pages, then exactly one line
per rule that starts with `ok`, `missing` or `you must check`, then a count
line. A line that is not `ok` ends with what to do. Text from the rules file
is printed on one line (a line break or control character becomes a space),
so it cannot forge a line or change the count. Exit 0 only when no line
says `missing`; 1 when one does; 2 when nothing could be checked (bad input).

### The run

1. `validate.bsh --skill` prints the skill text (front matter with
   `name: challenge-guide`, then the guide) and exits 0; `--help` prints the
   usage. The first argument may be the word `validate`; it is accepted and
   dropped.
2. Bad input exits 2 with one line saying what is wrong and nothing else:
   a rules file that is missing, not JSON or has no `prompts` list; `starts`
   or `ends` that is not an RFC 3339 date with a time zone; an entry folder
   without `post.md`; a PROMPT_ID that is not a prompt of the rules file.
3. The clock is `CHALLENGE_GUIDE_NOW` (RFC 3339) when set, else the system
   clock; the first line says which. Tests set it; nothing else is changed
   for a test.
4. Without `--online` the script opens no network connection. With it, every
   distinct link of the post is fetched once (GET, generic client name
   `challenge-guide`, 15 s timeout) and nothing else is sent.
5. The script only reads: nothing in ENTRY or beside it is written, no
   sign-in, nothing published. A finding is reported as file, line and kind,
   never as the secret itself.

### One line per rule

6. `date` (`ends`, `starts`): `ok` while the clock is before `ends`; the line
   shows `ends` as written, with its time zone, and the days or hours left.
   `missing` when the date has passed ("submissions ended on ENDS") and when
   `starts` is given and still ahead. A missing or "not found" `ends` is
   `you must check`: the end date is read from the page by a person.
7. Time zones are compared as instants: `ends 2027-01-17T23:59:00-08:00` with
   the clock at `2027-01-18T07:59:00Z` is `ok`, at `2027-01-18T08:00:00Z` is
   `missing`.
8. `prompt`: the prompt is the one whose `title` and `url` the post's
   submission line names (`*This is a submission for the [NAME: TITLE](URL)*`,
   as the site's template writes it), else the front matter key `prompt: ID`.
   `ok` names the prompt. `missing` when the post names no prompt of this
   challenge ("say which prompt this entry is for") and when a given
   PROMPT_ID differs from the post's. Only the chosen prompt's tags,
   sections and needs are checked.
9. `tags` (`prompts[].tags`): `ok` when `title` is not empty and every tag of
   the prompt is in the front matter `tags` (compared without `#`, in lower
   case, as a list or a comma-separated line). `missing` names each missing
   tag and an empty title.
10. `sections` (`required_sections`, `optional_sections`): `ok` when every
    required section has a heading (`#` to `######`, same words, case and
    punctuation ignored) with text or an image under it, and every optional
    section that is present has text under it. A section ends at the next
    heading of the same or a higher level; the text under its sub-headings is
    its text. `missing` names each absent
    section ("add ## NAME") and each empty one ("write under ## NAME or
    remove it"). With no required section the line is `ok: none required`.
11. `template`: `missing` when the body still has an HTML comment (`<!-- …`,
    also across lines) — the site's template hints — with the first one
    quoted: "delete it or replace it with your text". Otherwise `ok`.
12. `one entry per prompt` (`entries_max`): with `entries_max` 1, `missing`
    when another `post.md` in a sibling folder of ENTRY names the same
    prompt (the folder is named; only the first entry is judged). Otherwise
    `ok`. Any other value, or none, is `ok` with the limit that was found.
13. `links`: every link of the post (in `[text](target)` or bare) must have
    the right form: `http://` or `https://`, a host with a dot, no
    `user:password@`, and not an address of this computer or a local network
    (`localhost`, `127.*`, `10.*`, `172.16–31.*`, `192.168.*`, `169.254.*`,
    `*.local`, `*.internal`, `*.lan`, `*.home`): readers cannot open those.
    An image whose target is a file beside `post.md` is not a link; an
    anchor of the post (`#name`) or a mail address (`mailto:`) has the right
    form and is never opened. A target
    that is not a web address is `missing` too. `missing` names each bad
    link and what to change.
14. Without `--online` a post whose links have the right form is
    `you must check: N links not opened — run with --online or open each`:
    opening is the only thing the script did not do. With `--online`,
    `ok` when every link answers 2xx or 3xx; `missing` otherwise, naming
    each link with its status or "no answer". A post without links is `ok`.
15. `code` (`needs` has `public_code`): `ok` when the `Code` section (else
    the whole post) has a web link (`http://` or `https://`) of the form
    `host/owner/repository` (more path parts allowed, as `/tree/…`);
    `missing` when it has none ("add a link to your public repository
    under ## Code"). With `--online` the repository link must answer 2xx:
    4xx is `missing` ("the repository is not public or the link is
    wrong"), a redirect that ends elsewhere is `you must check` ("open it
    in a private browser window"). A `code` folder that is a git
    repository with an `origin` must push to the same address the post
    names: another address is `missing`. An address is printed without its
    user name and password (rule 13's lines too); the compare ignores them.
16. `demo` (`needs` has `demo`): `ok` when the `Demo` section (else the
    whole post) has a link or an image; `missing` otherwise ("a link to the
    deployed project, a demo video, or screenshots under ## Demo").
17. `prior work` (`credit_prior_work` true): `ok` when a heading with the
    words `prior work`, `credits` or `acknowledg…` (either spelling) has
    text under it,
    or a line starts with `Prior work:` and says something. `missing`
    otherwise ("name the prior work you built on, with a link, or write
    `Prior work: none`"). `false`: the line is not printed; not found:
    `you must check`.
18. `language` (`language`, when given): English function words (`the and I
    to a of in my for is it that this with on was are be have what how not
    but as at from or an by so we you`) are at least 5 % of the body's words:
    `ok`. More than 30 % of the letters in a non-Latin script: `missing`
    (the post is not in the challenge's language). Otherwise
    `you must check` ("the script cannot tell").
19. `private` (post.md and every text file under `code`, skipping `.git`,
    `node_modules`, `vendor`, `build` and binary files): `ok` when none has
    a private key or token (the known key shapes, and a `secret`, `token`,
    `password` or `api key` set to 16 characters or more that is not a
    placeholder such as `your…`, `example…`, `xxxx…`), an e-mail address
    (other than at `example.com`, `.org`, `.net`), a home path
    (`/Users/…`, `/home/…` other than a service account, `C:\Users\…`), a
    local network address (`localhost` and loopback addresses are not
    one: setup prose may name them, rule 13 still judges their form), a
    local machine name, or a secret file
    (`.env`, `*.pem`, `*.key`, `*.p12`, `id_rsa*`, `.netrc`). `missing`
    names file, line and kind of up to three findings and the count, never
    the finding itself ("remove it before the post or the repository is
    public").
20. `images`: every image of the post (`![text](source)` and
    `<img alt="text" …>`) has a text, and a source that is a file exists
    beside `post.md`. `missing` names each image without a text ("describe
    the picture") and each missing file. No image: `ok`.
21. `ai` (`ai_allowed`): `yes` is `ok` and says whether the post names an AI
    tool. `no` is `missing` when the post names one ("AI help is not
    allowed in this challenge") and `you must check` when it does not (only
    the person can say none was used). A line that denies it ("No AI help
    was used") names no tool. `not found` is `you must check`.

### Only a person can say

22. `age` (`min_age` given) is always `you must check: only you can say you
    are N or older`; `min_age` not found is `you must check` too.
23. `team`: `no` is always `you must check: teams are not allowed; this entry
    is one person's own`; `yes` is `ok: teams are allowed`; `not found` is
    `you must check`.
24. `own work` is always `you must check: the entry is your own work, begun
    in the entry period, and the prior work is credited`.
25. `terms` is always `you must check: only you accept the rules pages` and
    lists them. None of these four lines is ever `ok` and none counts as
    `missing`.
26. The count line says how many lines are `ok`, `missing` and
    `you must check`, and the exit code follows the `missing` count only.

### Known gaps

Not built, by the owner's 2026-12-30 "use what exists, write one line, go
on": the rules file has no field for the template's hint sentences, so
every HTML comment counts as template text (assertion 11), and none for
"state your AI use", so assertion 21 cannot tell whether a statement is
asked for. A machine name without a local suffix (a bare host name) and a
secret in an unknown shape are not found. Whether a repository is public is
read from its answer to a signed-out request, which is right for most code
hosts and no proof.
