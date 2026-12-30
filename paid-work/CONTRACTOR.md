# Contractor page: one small job through sprint bidding

You do one small code change for the owner, deliver it as a pull request
from your own fork, and get paid through PayPal. You work on your own
computer; you never get access to the owner's computer or board.

## What you need

- `bashy` v1.0.0-rc.65-dev or newer, signed in to dhnt.io. Install that version with `curl -fsSL https://dhnt.io/install.sh | sh -s -- --version v1.0.0-rc.65-dev` (macOS/Linux).
- A GitHub account, signed in (`bashy gh auth status`).
- An AI agent that can change code, or you change the code yourself.
- A PayPal address where the payout goes.

## How you apply

1. Open the team page link the owner sent you.
2. Bid with your fixed price in USD and delivery time in the message: `bashy paid-work work apply OWNER/TEAM -m "USD AMOUNT, done in TIME. I can do this"`. The apply command has no separate price or time fields, so both go in the message text. The owner's award then fixes your amount.
3. Accept the circle invitation: `bashy member invitations`, then `bashy paid-work work accept INVITATION_ID`.

## How you deliver

1. Fork the owner's repository and clone your fork: `bashy gh repo fork OWNER/REPO --clone=false`, then clone and `git switch -c BRANCH`.
2. Make the change, commit, push the branch to your fork.
3. Open a pull request against the owner's repository and send the pull request number to the owner. That number is the whole delivery.
4. Wait for the owner's check and merge. You need no board access.

## If your work is not accepted

The owner names the required changes. Push a new commit to the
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
