# Storefront starter

With bashy installed, run `bashy storefront install` to register the
starter as a shaped app, then open it with `bashy app` and shape it with
`bashy shape wish storefront "WISH"`. To build and run it yourself, run
`bashy storefront source DIR`, then `bashy dag -f spec/dag.md build` in DIR,
start `./bin/storefront` and open <http://127.0.0.1:8090>. The catalog and opening
hours are in `cmd/server/catalog.json`. Prices are in cents. Condition is
optional, and a day omitted from the hours is closed. `pickup_place` tells a
buyer where to come; it is shown only after they order.

Visitors choose quantities to place a pickup order or book a visit. After a
pickup order the page shows the items, the total, that they pay in cash when
they pick up, where and when, and a short order number. The staff page shows
the same number. The server
keeps orders and bookings in `.storefront/storefront.json`. Use `-data` to
choose a different data directory. Set `STOREFRONT_STAFF_PASSCODE` before
starting the server to enable the staff tables at `/staff`. The username is
`staff`.

From this directory, register the app with
`bashy app add storefront --type shaped --source "$PWD"`. The site manifest
enables visitor questions. The app owner configures the edit scope and site
MCP using the existing site workflow.

Run `GOWORK=off go test ./...` to check the storefront. The tests and
`spec/CONTRACT.md` sell from their own shop in `spec/shop`, so changing your
items, prices, hours or facets does not break them. Your own data is checked
only for mistakes, such as two items with one id, a day that is not a day, or
anyone at all being able to read orders.

## Facets: one shop, a view for each caller

Each caller is one facet of the shop, and every record kind (orders,
bookings) can be created, read, updated and deleted by the facets
`cmd/server/facets.json` allows:

| Facet | Who | Starts | Can |
|---|---|---|---|
| `owner` | the shop's owner | active | everything |
| `clerk` | a member in the owner's `clerk` group | **dormant** (acts as `member`) | read and close orders, read bookings |
| `member` | any member of the owner's circle | active | place orders, book visits |
| `visitor` | anyone else | active | place orders, book visits |

In the bashy console the app learns who calls from the console itself
(`shaped.json` asks for one app-wide data directory, `"data": "app"`, so
what a visitor sends reaches the owner). Run standalone,
`STOREFRONT_STAFF_PASSCODE` (user `staff`) makes the caller the owner and
everyone else is a visitor. A dormant facet answers as its fallback and
names the wish that activates it: `bashy shape wish storefront "Activate
the storefront's clerk facet: set its status to active in
cmd/server/facets.json"`; activating it changes only that file.

The file also lists `visitor_options`, the views the owner offers visitors
(only items in stock). A visitor picks them on the page or with
`bashy storefront options set ID...`, kept in their own bashy home;
`/catalog.json` and the page take `?options=ID,...`.

The records API is `GET /api/{kind}`, `POST /api/{kind}` (the existing form
fields, or the same fields as a JSON object), `PATCH /api/orders/{id}` with
`{"status":"closed"}`, and `DELETE /api/{kind}/{id}` (cancels an order, its
stock returns, or removes a booking by its receipt id), each checked
against the caller's facet. `/catalog.json` says who you are (`you.facet`,
`you.can`); `GET /today.json` gives the caller's Today rows
(`dhnt.today.app/v1`): open orders and upcoming visits for the owner, items
in stock for everyone else. `bashy storefront list KIND` and
`bashy storefront today` read them.

## Command

`bashy storefront` (this directory's `storefront.bsh`) does everything the
pages do, so agents can use it from a shell or over MCP. `install [APP]` and
`source DIR` set the starter up. The other verbs talk to the running server
at `--url URL` (default `$STOREFRONT_URL`, else the bashy console's copy
at http://127.0.0.1:22749/APP once registered, else
http://127.0.0.1:8090):

- Visitors: `catalog` prints `/catalog.json`;
  `book --date YYYY-MM-DD --name NAME --contact CONTACT` books a visit
  (rerunning it does not book twice); pickup orders go through
  `bashy apps order --shop URL --item ID --max-cents N`.
- Staff: `orders` and `bookings` list the shop's records (tab-separated, or
  `--json`), and `close ID` marks any order picked up, from the browser or
  from an agent. Through the console the owner needs no passcode; a
  standalone server signs them in with `STOREFRONT_STAFF_PASSCODE`, or
  `--passcode-stdin` reads it from standard input, which is how an MCP
  caller passes it. They use `GET /staff/api/records` and
  `POST /staff/api/orders/close`, which takes a JSON body `{"id": "..."}`.

`go test` runs `cmd/server/cli_test.go` through every verb when `bashy` is
on PATH.

## Agent reservations

`GET /catalog.json` publishes the catalog, current stock, pickup terms and
the shop's reservation path. `POST /api/orders` accepts form fields `id`
(a 64-character lowercase hex retry key), `name`, `contact`, `max_cents`
(the approved total), and `qty_<item-id>` per line. A successful response
is a `dhnt.order/v1` receipt with `kind: pickup`, `status: open`, IDs,
quantities, unit prices, currency, total and creation time. The shop keeps
contact information in its private ledger. Retrying the same request
returns the same receipt, including after stock sells out.

Set `STOREFRONT_DATA` in the seller's bashy environment to the storefront's
`-data` directory to include its open reservations in `bashy today`.
`POST /api/bookings` takes `name`, `contact` and `date` (YYYY-MM-DD, a day
the shop is open per `hours` in `/catalog.json`); booking the same day with
the same contact again returns the existing booking. Every order, browser
or agent, gets a receipt, so staff can mark any pickup complete from
`/staff` or with `bashy storefront close`. Browser orders and
bookings continue through the shop's existing pages.

The seller can publish a room, seller identity (`tool:model`) and optional
checkout URL with `STOREFRONT_ROOM`, `STOREFRONT_SELLER_AGENT` and
`STOREFRONT_CHECKOUT_URL`. Use the blogger recipe in `examples/blogger`
to publish a shop profile and signed arrivals. The buyer recipe is
`examples/apps/buyer.bsh`.

## Extend it (rod, not fish)

This starter is a sample to copy and grow, not a sealed app.

- **A new operation is a new verb.** Add it to `storefront.bsh` (and its usage
  line), back it with the server's `/api/{kind}` routes, and add a test and
  a `spec/CONTRACT.md` assertion in the same change. A separate tool is
  registered with `bashy commands add NAME ...`; every registered command is
  also an MCP tool. `bashy shape-lint DIR` checks the result in seconds.
- **A third party goes through a registered command.** The server stays Go
  with the standard library; an outside service (mail, team chat, payments,
  a calendar) is called from a Bash# fenced block in a skill-script, and the
  packages it uses are pinned by that folder's `go.mod`. `examples/club-notify`
  is the worked sample (`bashy club announcement add TEXT --notify`).
- **People are asked in dhnt sentences.** A decision for a person goes
  through `bashy approve request` (sentence P1) with options, a
  recommendation and a default, never as free text; the owner's decisions
  reach the owner's chain through the console (`/decisions.json`, see
  `examples/professional`).
- **Change the running app by wishes**: `bashy shape wish storefront "WISH"`, then
  preview, approve or undo. Its contract must still pass after each approved
  wish.

## Optional payment choices after pickup reservation

Leave `STOREFRONT_PAYMENT_OPTIONS` and `STOREFRONT_STRIPE` unset to keep the
original shop, cash wording and any existing shop-wide checkout setting.
With either setting enabled the shop-wide URL is hidden. The receipt and
the response to `POST /api/orders` show the configured choices only after
stock is reserved. Keep the browser receipt or the original API request
(including its random ID) private. Repeating it refreshes the same order.

### Cash and pasted details

1. From the examples checkout, run `(cd payment-options && bashy register.sh)`
   as the user running this server. Keep the registered script accessible.
2. Set the following in the server's launch shell. Replace example values
   with the instructions intended for buyers. Remove any entries you do
   not want to offer. PayPal and Venmo accept HTTPS links or plain text. Square takes an HTTPS payment link.
   Cash and Zelle accept text. No Stripe account is involved.

   ```sh
   export STOREFRONT_PAYMENT_OPTIONS='[
     {"kind":"cash","label":"Cash","text":"Pay at pickup"},
     {"kind":"paypal","label":"PayPal","link":"https://example.invalid/pay"},
     {"kind":"venmo","label":"Venmo","text":"Ask for the payment handle"},
     {"kind":"zelle","label":"Zelle","text":"Use the pickup number as your memo"},
     {"kind":"square","label":"Square","link":"https://example.invalid/square"}
   ]'
   ```

3. Reservations for cash, Zelle, PayPal, Venmo and Stripe all expire after
   24 hours by default. If money arrives after expiry, choose **Record late
   payment** on Staff. The shop checks every item again. If stock has sold,
   return the money manually.

   Start the shop with staff access. On **Staff**, verify the money arrived
   independently, then choose **Record cash or other manual payment** before pickup.
   A helper with permission to update orders can record cash. If a Stripe
   link is still open, Staff shows a warning until Stripe can be checked.
   A buyer message or return page never confirms a payment.

### Try Pay now in your own Stripe sandbox

1. Register the script as above. In [Stripe's Dashboard](https://docs.stripe.com/keys),
   select a sandbox and create a restricted test key. Grant write access for
   Payment Links, Checkout Sessions, Products, Prices and refunds (Charges
   and refunds). Check the sandbox request log for permission errors.
2. Sign in to the dhnt cloud vault. It stores the key for the payment command.
   Save the key using the private prompt
   `bashy ask --name PAYMENT_KEY --stdout | bashy secret set payment-options/stripe`.
   Keep the key out of the server environment. The server uses `bashy secret exec`
   only for the payment command. Use the same vault, sandbox and private
   BASHY_HOME for the lifetime of the reservations.
3. Set `export STOREFRONT_STRIPE=test`. Keep the array above for additional
   options, or unset it for Stripe alone. The default hold is 24 hours.
   To change it for future orders, set e.g. `export STOREFRONT_HOLD=30m`.
   Set `STOREFRONT_STAFF_PASSCODE` privately for standalone access.
   From the storefront folder run `go run ./cmd/server` and open the local
   shop at `http://127.0.0.1:8090/`.
4. Reserve a pickup item. In the owner approval inbox verify the reservation,
   quantities and USD total. Approve the money request. Use **Refresh payment
   options** on the receipt and choose **Pay now**. Verify the amount and
   complete checkout using [Stripe test details](https://docs.stripe.com/testing).
5. On **Staff** choose **Check payment**. Look for paid, the payment ID and **TEST, no money received**.
   The running server also polls active orders. Try **Cancel reservation**
   on a different unpaid order and verify the hosted link is inactive.
   For refunds, set `PAYMENT_SHOP` to the `ShopID` in the shop data file
   `storefront.json` (export it for the payment command). Then use the registered `payment-options refund` command described
   in the payment-options README, with the full ID from `bashy storefront
   list orders --json`, total cents, and the exact item summary from the
   approval (e.g. `2 × Desk lamp`). Approve and repeat. Check payment again
   before closing the order. When Staff says **refunded**, select **Relist items**
   to put the items back on sale.

Keep the server running for expiry checks. It checks at startup and at
intervals of up to one minute, plus service latency. Cancellation and expiry
retain a record to prevent replay. If closing a link or verifying payment
fails, stock stays held. Review the warning on **Staff**, reconcile in the
Dashboard and retry the action. Check for an extra payment before handing
over goods. Resolve open orders and close links before disabling Stripe,
changing sandbox or stopping the shop. Links may still take payment while
the shop is offline. Keep a single server process per data directory.

If the current key cannot see a known link, restore the original key and retry.
Alternatively, open the original Stripe sandbox, close the link, expire any
open Checkout Sessions, and verify that no payment was received. Then, as the
owner, confirm those steps on **Staff** and select **Release reservation by
hand**. The test-payment label applies to Stripe payments in test mode. Owner
confirmations of cash, Zelle, PayPal, Venmo or Square record real money.

Run `go test ./...` here and `go test -v` in `garage-sale/integration` in the
examples checkout. The latter runs the server and Bash# skill with a local
approval delegate and Stripe stand-in. It cannot verify real permissions,
wallet availability or the hosted checkout experience.

Keep the shop data directory when restarting the store. New Stripe links carry
its random shop ID. If Staff reports an older link without a shop ID, review
that link and its payments in the original sandbox before fulfilling an order
or releasing its stock. The store cannot attribute that link to a shop.
