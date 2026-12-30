# Contractor page: one small job through sprint bidding

You do one small code change for the owner, deliver it as a pull request
from your own fork, and get paid through PayPal. You work on your own
computer; you never get access to the owner's computer or board.

## What you need

- `bashy` v1.0.0-rc.65-dev or newer, signed in to dhnt.io. Install that version with `curl -fsSL https://dhnt.io/install.sh | sh -s -- --version v1.0.0-rc.65-dev` (macOS/Linux).
- A GitHub account, signed in (`bashy gh auth status`).
- An AI agent that can change code, or you change the code yourself.
- A PayPal address where the payout goes.

## Set up on your computer

Create your own dhnt.io account at https://dhnt.io/ if needed. Run
`bashy login` and follow its pairing and sign-in prompts for your account;
check with `bashy profile show`. Run `bashy gh auth login` and follow the
GitHub prompts, then check `bashy gh auth status`. Use your own accounts.

Get the commands and register them:

    git clone https://github.com/dhnt/examples.git
    cd examples
    bashy paid-work/register.sh
    bashy paid-work --help

A **team** is the owner's public group where the job appears. A **circle**
is the group used for this job's invitation. The **invitation ID** is the
identifier shown by `bashy member invitations`; copy it into the accept
command. A **story** is the small, specified piece of work to deliver.
**Accepted** means the owner has checked and accepted the story after the
pull request is merged.

Before starting delivery, ask the owner for this checklist: team link and
job description, invitation, repository and base branch, approved GitHub
account, deadline, required checks, and the channel where you should send
your pull request number. The owner supplies these terms; the local command
does not retrieve an authoritative job record for you.

## How you apply

1. Open the team page link the owner sent you.
2. Bid with your fixed price in USD and delivery time in the message: `bashy paid-work work apply OWNER/TEAM -m "USD AMOUNT, done in TIME. I can do this"`. The apply command has no separate price or time fields, so both go in the message text. The owner's award then fixes your amount.
3. Accept the circle invitation: `bashy member invitations`, then `bashy paid-work work accept INVITATION_ID`.

## How you deliver

1. Fork the owner's repository and clone your fork: `bashy gh repo fork OWNER/REPO --clone=false`, then clone and `git switch -c BRANCH`.
2. Make the change, commit, push the branch to your fork.
3. Open a pull request against the owner's repository and send the pull request number to the owner through the agreed channel. That number is the whole delivery.
4. Wait for the owner to allow CI, check and review the pull request, and tell you whether it was accepted or needs changes. You need no board access.

## If your work is not accepted

A refusal is the owner telling you what needs changing; acceptance is the owner confirming the merged pull request and accepted story. The owner names the required changes. Push a new commit to the
same pull request and tell the owner; they check again. If they ask for a fresh pull request, open
one and send its number. You can repair until the deadline; a first
check after the deadline needs the owner's recorded reason. There
is no payment without acceptance: payment is refused until your
pull request is merged and the story accepted.

## How you get paid

PayPal is the integrated payout: give the owner your PayPal address
when they ask for it, and confirm the payout arrived. Awards and
payments use USD.

## What an AI agent may do for you

Your agent may read the task, change the code, run the test, push the
branch and open the pull request for you. It applies, accepts and gets
paid only on your word: the application message, the invitation accept
and the PayPal address stay yours to confirm.
