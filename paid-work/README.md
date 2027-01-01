# Paid work: one story, one contractor, one pull request

The owner posts a small job, the contractor delivers a pull request from their own fork, and the owner checks, merges and pays. The owner and the contractor work on their own computers. The commands below use example names; replace the words in capitals.

## What you need

- Two dhnt.io accounts, one for the owner and one for the contractor, each with its own email address.
- Two GitHub accounts, one for each.
- Two computers, or two system users on one computer. Run the owner's commands and keep the sprint ledger under the **owner's own system user**. A program that runs as that user can write the ledger. Contractor agents never run as that user and have no access to its files or credentials.
- `bashy` on both sides, signed in to dhnt.io (`bashy profile show`) and to GitHub (`bashy gh auth status`).
- Both bashy installations need at least **a release newer than v1.0.0-rc.63**. `job create` and the contractor's first command check the ledger capability before anything is posted or sent.
- For a PayPal payment: a PayPal REST app of the owner with Payouts turned on.

On each side, register the commands from a checkout of this repository:

    bashy paid-work/register.sh
    bashy paypal/register.sh
    bashy paid-work --help

## Owner: prepare the project

1. Create a **public** repository that your account or organization owns, with one default branch. Add the task file and a workflow that runs the test, for example a job named `test`.

       mkdir -p docs
       printf '# Task\nDescribe the change and its acceptance test here.\n' > docs/contract.md
2. Make the sprint and its story in that repository. `--spec` names the task file.

       bashy sprint add "TITLE" --spec docs/contract.md --primary-goal "GOAL"
       bashy todo add "WHAT TO DELIVER" --sprint SPRINT

3. Commit and push everything, the story file under `docs/todo` too, before you protect the branch.
4. Read the name and the App ID of each check that must pass. They are written as `name@app-id`; GitHub Actions is `15368`.

       bashy gh api repos/OWNER/REPO/commits/main/check-runs --jq '.check_runs[] | "\(.name)@\(.app.id)"'

5. Set up the repository on GitHub:
   - **Settings → General → Pull Requests**: allow merge commits. Turn off squash and rebase merging, auto merge and merge queues. The approval verifies a merge commit.
   - **Settings → Collaborators**: the contractor has at most read access. `job onboard`, `job check` and `job approve` verify this; an unreadable permission stops them.
   - **Settings → Rules → Rulesets**: an active ruleset for the default branch that restricts deletions, blocks force pushes, requires a pull request before merging and requires the checks from step 4. Keep the bypass list empty. This works for personal and organization repositories. An organization can also restrict who may push.
   - **Settings → Actions → General**: require approval for workflows from fork pull requests and give the workflow token read permission only. Keep secrets out of pull request jobs, and do not run pull request code with `pull_request_target` credentials.

## Owner: post the job

1. Add a name for the contractor's side, if `bashy agent list` does not have it. The award needs it and it cannot change afterwards.

       bashy agent add BIDDER --tool TOOL --model MODEL

2. Start the sprint under your own seat. In a terminal, `WEAVE_CONDUCTOR` says that you act as that seat.

       export WEAVE_CONDUCTOR=OWNER_SEAT
       bashy sprint start SPRINT --owner OWNER_SEAT --for 48h

3. Make the team page, profile visibility and app entry. Your public name and the app's name appear in the public dhnt.io directory when you post, and `public` visibility lets circle members read your circle card when starting work.

       bashy profile card set --public "name=YOUR NAME"
       bashy profile card set --group TEAM "name=TEAM NAME"
       bashy profile visibility public
       bashy app new APP

4. Create the job, post it and send the team page address to the contractor. The owner's assistant proposes `--min` and `--max` from the sprint's stories and says in one line why those numbers fit the work. The owner confirms the numbers before `job create`. Put the [contractor page](CONTRACTOR.md) link in the summary so applicants find it on the team page.

       bashy paid-work job create SPRINT --min 5 --max 10 --app APP --team TEAM --circle CIRCLE --summary "TEXT"
       bashy paid-work job post SPRINT --venue directory
       bashy profile show --group TEAM --url

## Contractor: apply

Start with the [contractor page](CONTRACTOR.md): what you need, how you apply, deliver and get paid.

    bashy paid-work work apply OWNER_ID/TEAM -m "MESSAGE"

## Owner: award

    bashy paid-work job screen SPRINT
    bashy paid-work job award SPRINT --bidder BIDDER --email EMAIL --amount 6

`EMAIL` is the contractor's dhnt.io address. The award sends the invitation. The same award can be repeated, for example when the mail failed. No new invitation is sent when they are already an active member of the circle.

## Contractor: accept

    bashy member invitations
    bashy paid-work work accept INVITATION_ID

## Owner: fix the terms

    bashy profile show EMAIL --json
    bashy paid-work job onboard SPRINT --account PROFILE_ID --deadline DEADLINE_UTC --repository OWNER/REPO --github LOGIN --checks test@15368 --consent

`--consent` states that the contractor agreed to these terms. They record the numeric GitHub IDs of the repository and of the contractor. No repository access is granted. A second round with the same contractor may leave out `--repository`, `--github`, `--account` and `--checks`: they are reused from the last job with them and printed, while `--deadline` and `--consent` are still required.

Use a future UTC timestamp in RFC 3339 format for `DEADLINE_UTC`.

## Owner prepares the private award link

    bashy paid-work job link SPRINT
    bashy profile card show --circle CIRCLE --json

Add the printed `award-…` tag to your named circle card. The command below replaces the tag list, so include every existing tag you want to keep. For an empty list, use just the new tag. Include `name="YOUR NAME"` so creating a fresh circle card and updating an existing one both succeed.

    bashy profile card set --circle CIRCLE "name=YOUR NAME" 'tags=EXISTING_TAGS,NEW_TAG'

Send the link privately to the winner. It contains the story title and account IDs in readable form. Keep prices and private details out of the title. Each new link has a fresh random value and omits the budget and bid. Keep the same link for retries. Running `job link` again after the default branch moves pins a different commit. To withdraw a link remove its tag. Agree on any changes before issuing a new link.

## Contractor delivers from a public fork

Use the same account and Bashy home where you ran `work apply`. Start matches the owner and team against your saved application. Earlier versions did not save an application receipt. From the folder where you keep projects, run

    bashy paid-work work start LINK

This checks both sign-ins and the tag on the owner's resolved profile card. If another card is shown, ask the owner to check circle visibility. Start creates or reuses your same-name GitHub fork. Run it again from the same parent to resume. In the printed folder, read the task, make the change, run the agreed checks and commit. Then run

    bashy paid-work work submit

Start saves the link, owner card tags and time under `.git`. Both commands require a live card read. If the owner withdraws the job, submit reports when it observed the withdrawal and keeps your work. Decide whether to publish the work. Only if you choose to proceed, run `bashy paid-work work submit --after-withdrawal`. This does not guarantee acceptance or payment.

The pull request appears in the owner's repository with its number, sprint and story. Wait for checks and review. For a repair, commit again on the same branch and repeat submit. The owner's check records delivery. The longer `work submit SPRINT STORY ...` form still requires board access.

## Owner: check, approve

1. Allow the workflow run on the pull request page and wait for the checks.
2. Check the pull request.

       bashy paid-work job check SPRINT STORY --pr N

   It reads GitHub, prints the link and every changed file, and verifies the author, the fork, the target branch and the required checks. When all pass, the ledger records this commit as the bidder's delivery. A new commit needs a new check. If you first look after the deadline, `--late-ok REASON` records why you accept that.
3. Open the link and read every changed file and the checks.
4. `job check` labels files that need explicit confirmation. Ordinary source and test files in normal folders can be plain. CI, hooks, task and package files, install and build scripts, dot files, executables, links, submodules, binary files, changed licence or security files, and the acceptance test named by the task are marked. **A person still reads the whole change.** The comparison and Git trees identify the exact paths and modes. Add one `--confirm-file NAME` per marked path to the printed command, with each name as one shell argument; use none when there are no marked paths.

5. Approve the exact commit you read. Run the command printed by `job check`, with the marked names added as described in step 4:

       bashy paid-work job approve SPRINT STORY --reviewed SHA

   On the owner's approvals page, read the contractor, PR, commit, amount due and each marked file. The request recommends **no**; choose yes only after review. Then rerun the same command. If you chose no, change the answer on that page before retrying. Every new head needs its own check and approval. The command checks the branch again after merging and stops acceptance and payment if it changed.

   The approvals board distinguishes agent answers from human answers. Programs with the owner's operating-system access can edit local approvals and ledger data, set the conductor identity used by local commands, run lower-level commands, and use the owner's GitHub or PayPal credentials. Keep those programs and credentials within your trust boundary.

## Owner: pay

Awards and payments use USD. Choose the PayPal environment every time. `--sandbox` uses PayPal's test site with test accounts. No real money moves and the story stays unpaid. `--real-money` pays from your live account and records the story as paid.

    bashy ask --name "sandbox client ID" --stdout | bashy secret set paypal/sandbox-client-id
    bashy ask --name "sandbox secret" --stdout | bashy secret set paypal/sandbox-secret
    bashy secret exec paypal/sandbox-client-id=PAYPAL_CLIENT_ID paypal/sandbox-secret=PAYPAL_CLIENT_SECRET -- \
      bashy paid-work job pay SPRINT STORY --email EMAIL --sandbox

The first run raises an approval that shows `SANDBOX` or `REAL MONEY`, the amount and the address. Read it with `bashy approve list` and `bashy approve show ID`, answer on the owner's approvals page, then run the same command again. The live credentials are `paypal/client-id` and `paypal/secret`.

- `--dry-run` prints the payout and sends nothing.
- `--paypal-email ADDRESS` pays to another PayPal address of the contractor. The approval then names both addresses.
- To record a payment made in another way: `bashy sprint budget paid SPRINT STORY --venue other --ref RECEIPT`.

A story is paid once.

## Clean up

    bashy group open TEAM --close
    bashy paid-work job delete SPRINT
    bashy member rm EMAIL
    bashy group delete TEAM
    bashy shape scope rm shape --app APP
    bashy app retire APP && bashy app rm APP
    bashy sprint stop SPRINT --force

`job delete` removes the local job record. The sprint and its ledger stay as a record.

GitHub documentation: [rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets), [branch protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches), [fork workflow approval](https://docs.github.com/en/actions/managing-workflow-runs/approving-workflow-runs-from-public-forks), [pull request merge endpoint](https://docs.github.com/en/rest/pulls/pulls#merge-a-pull-request).

For a first run use one branch, one story and a small amount.

## Owner recovery

If you merged the checked commit in the browser, sign in with the same GitHub account and run `job approve SPRINT STORY --reviewed SHA` with the marked names from `job check` supplied as `--confirm-file NAME` and answer yes on the approvals board. The ledger records the GitHub merger ID and time after fresh verification. For a different merged head, inspect the diff and revert any unreviewed change before requesting a replacement PR.

For a pending intent, use `job abandon SPRINT STORY --reason TEXT` only after the PR is closed without merge or merged into a different branch. Then use `job rebind SPRINT STORY --pr N --reason TEXT` and check the new PR. Abandonment cannot approve or pay the story.

Retry a pending payment approval after the owner allows it. `Nothing was sent` means that no payout request was made: correct the sign-in or the approval and run the same command again. For an unknown outcome, check the service before doing anything else. If the service confirms a payout, use the full story ID and its receipt with `sprint budget paid SPRINT STORY --venue paypal --ref RECEIPT`. If the service confirms that nothing was sent, the owner removes that one payment's folder under `$BASHY_HOME/paid-work/payments` and runs `job pay` again; never remove it on a guess. PayPal refuses repeated batch IDs for a limited time. Keep the owner's payment reservations under `$BASHY_HOME/paid-work/payments` with the ledger.
