# Owner setup for repository jobs

1. Use a **public** repository owned by your account or organization. Choose its default branch before onboarding the job.
2. In repository **Settings → Collaborators and teams**, confirm the contractor's GitHub account has at most read access. Remove write, maintain, admin, or custom roles that can push or merge. `job onboard`, `job check`, and `job approve` verify this again; an unreadable permission stops them.
3. In **Settings → Branches** or **Rules → Rulesets**, protect the default branch. Require a pull request before merging, block force pushes and deletion, and restrict who can push or merge to the owner. Do not give the contractor a bypass role.
4. Require the agreed status checks on that branch. Record each check as `name@GitHub-App-ID` in `job onboard --checks`; use the actual App ID of the trusted check producer. Keep those checks required in GitHub as well.
5. Allow merge commits. This version calls GitHub's merge endpoint with the exact PR head SHA. Keep auto merge and merge queues off for these jobs. The endpoint does not accept a base branch condition, so the tool checks the base again after merging and blocks acceptance and payment if it changed.
6. In **Settings → Actions**, require approval for workflows from fork pull requests, give the workflow token read only permissions unless a trusted job needs more, and keep secrets out of untrusted PR jobs. Do not run PR code with `pull_request_target` credentials.
7. Have the contractor push only to their fork and open one PR to the protected default branch. Run `job check SPRINT STORY --pr N`, open the printed PR link, read every printed changed file and the required checks, then run `job approve SPRINT STORY --reviewed SHA` with the exact head you reviewed. If you first inspect it after the deadline, give `job check` a recorded `--late-ok REASON` only when you accept that timing.
8. Run the owner command and keep its sprint ledger under the **owner's own system user**. A program running as that user can write the ledger. Contractor agents must never run as that user or have access to its files or credentials.

GitHub documentation: [branch protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches), [fork workflow approval](https://docs.github.com/en/actions/managing-workflow-runs/approving-workflow-runs-from-public-forks), [pull request merge endpoint](https://docs.github.com/en/rest/pulls/pulls#merge-a-pull-request).

## First test

1. Use a public repository with one branch.
2. Contract for one story.
3. Choose a small amount.
4. Read the entire PR on GitHub, including the checks.
5. Approve with `job approve SPRINT STORY --reviewed SHA` using the exact commit you read.

## Owner recovery

If you merged the checked commit in the browser, sign in with the same GitHub account and run `job approve SPRINT STORY --reviewed SHA`. The ledger records the GitHub merger ID and time after fresh verification. For a different merged head, inspect the diff and revert any unreviewed change before requesting a replacement PR.

For a pending intent, use `job abandon SPRINT STORY --reason TEXT` only after the PR is closed without merge or merged into a different branch. Then use `job rebind SPRINT STORY --pr N --reason TEXT` and check the new PR. Abandonment cannot approve or pay the story.

Retry a pending payment approval after the owner allows it. For an unknown outcome, check the service before doing anything else. If the service confirms a payout, use the full story ID and its receipt with `sprint budget paid SPRINT STORY --venue paypal --ref RECEIPT`. If the service confirms that nothing was sent (for example the sign-in was missing or the payout was refused), the owner removes that one payment's folder under `$BASHY_HOME/paid-work/payments` and runs `job pay` again; never remove it on a guess. Before the first payout, have the service's sign-in in place. On the repository, turn off squash and rebase merging: the tool can only verify a merge commit. Keep the owner's payment reservations under `$BASHY_HOME/paid-work/payments` with the ledger.
