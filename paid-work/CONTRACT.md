# Paid work repository access (Sprint 988, part A)

1. Onboarding records the approved GitHub account and repository only after owner identity, worker identity, consent, and active selected circle membership are checked.
2. Onboarding, including a retry or an account that is already a collaborator, never invites a collaborator, changes repository permissions, or grants write access.
3. Circle membership alone grants no repository access.
4. A public repository is contributed to through the contractor's fork and a pull request to the owner repository. Submission pushes only to the approved account's fork. Onboarding refuses a repository owned by the contractor's GitHub login, regardless of case, and verifies public visibility before changing anything.
5. The selected contractor cannot merge or accept their own submission; the owner approval path remains owner guarded.
6. The pull request head must match the submitted revision, target the approved repository's default branch, and be open or merged. A changed head, wrong base, or closed pull request is not delivered.
7. Part A onboarding and submission cover public repositories only. A private repository cannot be forked by a contractor without the read access planned for part B; this part makes no private repository grants.

## Part B1: one public repository, one pull request

8. The owner runs `paid-work job check SPRINT STORY --pr N`. It reads GitHub itself, requires an open ready PR from the approved account and fork to the current default branch, and records the head before reading changed files and checks. It prints the PR link and every changed file; ordinary source and test files in normal folders are plain, while CI, hooks, build and install scripts, package files, executable or binary files, links, submodules, changed licence or security files, and the named acceptance test are marked, including the old name of a risky rename. The person reads the whole change. It reads the PR again after both reads and records passed only for the same head and base. Passed checks also record that pull request and commit on the owner's board as the winning bidder's submission, so the contractor needs no access to that board. Failed checks record no submission, and a new head needs a new check.
9. Required checks are comma separated `name@app-id` entries. Each must be present exactly once on the head from that App ID and complete successfully. A green check never substitutes for reading every changed file. `job approve` requires `--reviewed SHA` for the exact head, repeats files and checks immediately before owner intent, and the ledger records that SHA and reviewer. Missing review prints the link and list again and stops; when the pull request has moved on, it names the new commit instead. If any changed path is marked, `job approve` needs `--confirm-file NAME` for every marked path, both names of a rename included, and for no other path. The acceptance names them.
10. One repository ID and PR number, and one merge commit, serve one story across this host's sprints. The owner can `job rebind SPRINT STORY --pr N --reason TEXT` before intent. An initial observation after the deadline needs recorded `--late-ok REASON`. All conditions needed by `sprint accept` are preflighted before intent and again under its lock.
11. Approval records intent, calls GitHub's merge endpoint with the exact head SHA, then confirms the merged PR still targets the default branch and its merge commit has that head as a parent. An open PR with recorded intent can be retried. A deleted fork does not block recovery because its numeric ID was recorded. The endpoint has no base branch precondition: a concurrent retarget may merge elsewhere; the owner is told the actual branch and acceptance and payment stop.
12. Before payment the owner reads GitHub again and checks merged state, default branch, commit and parent. A program running as the owner's own system user can write the local ledger; contractor agents never run there. Repository jobs cannot use direct acceptance or payment overrides without the verified record. Non-repository jobs keep `job approve --candidate ID`.
    A directory payment names `--sandbox` or `--real-money`. The choice is in the approval title, the output and the receipt. A sandbox payment uses its own reservation and never records the story as paid. When the payment service was not asked to pay, the reservation is released.
13. See [README.md](README.md) for the GitHub settings the owner must apply. This part supports one PR on one public repository; offers, a job sheet, `work start`, several repositories and local check execution are outside the contract.

## Part B2: public workspace start

1. After onboarding, the owner runs `job link SPRINT` for one story. The private link binds the owner's profile, selected profile and GitHub login and ID, repository and ID, default branch and commit, sprint, story, task, checks and deadline. The owner adds its digest tag to their circle card. The link includes a fresh random 128-bit nonce and no price. Successful directory apply saves the signed-in applicant, owner and team locally. Only this binding authorizes a link. Removing the tag withdraws the award link. A change requires renewed agreement.
2. `work start LINK` and bare `work submit` require the owner profile's matching tag, the two selected sign-ins and the same public repository and default branch before writing. Start creates or verifies the contractor's fork, checks out the pinned commit on a job branch and prints the folder and brief. Retry from the parent or inside the checkout resumes the same checkout, preserves local changes and prints the brief again without nesting a checkout. Refuse unrelated folders, branches and forks.
3. From that clean checkout submit pushes committed work to the verified fork without force. It opens or reuses one ready pull request in the owner's repository and verifies the exact head. Print its number, link and next step. The owner still runs job check and reviews the change. No contractor board write, automatic local checks or shape setup is required.

4. Read the owner card live on each start and submit. Start requires a readable, matching card and saves the link, card and UTC time at checkout. Reject cached or invalid responses. If the tag disappears or the card becomes unavailable, bare submit preserves the work, shows the start time and names `work submit --after-withdrawal`. A connection failure does not establish withdrawal. Advise retrying. Only the explicit option with a matching dated start receipt permits publication in these cases. Only the owner's `job check` records delivery.
5. Use GitHub numeric IDs to verify the repository, person and fork parent even across login changes. Keep the independent owner checks in B1 for the exact PR head and head repository owner. Use only validated GitHub paths, a full hex commit and generated folder and branch names. Run no hooks or submodules. Quote control characters, label task text as another person's words and report when no accepted amount is recorded locally.

## Part C: second round with the same contractor

14. `job award` records the award but sends no new circle invitation when the applicant is already an active member of the job circle.
15. `job onboard` takes a missing `--repository`, `--github`, `--account` or `--checks` from the job with the same contractor whose recorded onboarding is newest, and prints the reused values. Each onboarding records its own order number, so saving a job file again later (for example with `job update`) never changes which onboarding counts as newest. `--deadline` and `--consent` are always given fresh for the new sprint. The numeric GitHub repository and contractor IDs are read from GitHub on every onboarding and never copied from the earlier job. When two jobs share the newest record, onboarding reuses neither and asks for explicit terms.

## First test

1. Use a public repository with one branch.
2. Contract for one story.
3. Choose a small amount.
4. Read the entire PR on GitHub, including the checks.
5. Approve with `job approve SPRINT STORY --reviewed SHA` using the exact commit you read, and name the marked files.

## Recovery and review

- Resolve a unique full ledger story ID before any payment. The PayPal batch key binds the contract, story and terms. After an uncertain send or missing ledger receipt, refuse a second send and reconcile with the service.
- Compare the observed base and head commits. Escape both rename paths and flag common build, test and workflow names as review aids.
- A browser merge by the owner before intent needs the checked and reviewed head, the approved default branch, fresh checks, acceptance preflight and merge parent proof. Record the external merger and timestamp.
- A repeated observation can record a late reason for that same head.
- Only the owner can abandon an intent with a reason after GitHub confirms closure without merge or a merge elsewhere. This permits rebind and never authorizes payment.
