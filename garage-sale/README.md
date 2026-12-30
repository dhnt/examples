# Garage sale

Open a small shop for used things. A neighbor can reserve an item and get a pickup
number. On **Staff**, record the money you received and mark the item picked up.

## What you need

- A free account, so buyers can reach your shop from the internet.
- This computer linked to that account. Run `outpost register` once and
  follow the steps.
- This computer left on while the sale is open. If it sleeps or is off,
  buyers cannot open the shop.
- No address of your own is needed. The link you get is enough.

## Open your sale

From the `garage-sale` folder in this checkout, run:

```sh
sh source.sh ../../my-sale
bashy commands add garage-sale --set exec.0=bashy --set exec.1=--bashsharp --set "exec.2=$PWD/garage-sale.bsh" --set synopsis="Open a small shop for used things" --set effects.0=read --set effects.1=write --set effects.2=exec --set effects.3=net
cd ../../my-sale
bashy app add garage-sale --type shaped --source "$PWD"
bashy app
```

The middle line teaches `bashy` the two commands below; run it once.
Choose **Garage sale** in the console to see the shop as buyers see it.
For **Staff**, use your own Apps page for this shop — the address ending
`/app/apps/garage-sale/`, signed in with your account. The publish
command below prints it as "For you, Staff". There the shop knows you
are the owner, and buyers never see that page. The buyers' address
(`/app/garage-sale/`) treats everyone as a stranger, the owner too, so
Staff stays closed there. On this computer's console it does too.

Edit `cmd/server/catalog.json` in your sale folder before registering it. Set
`name`, add or remove items, and set prices in cents. Put JPEG or PNG photos in
`cmd/server/photos` and fill in each item's `photo` with its filename. The shop
removes photo metadata before serving the image. Set `pickup_place` and
`hours`. Buyers see the pickup place after reserving. The owner's **Today**
shows how many items are reserved and waiting.

To change a registered shop, you can ask
`bashy shape wish garage-sale "Name the shop Weekend Garage Sale"`.
Preview and approve the change in the console.

## Open the shop to buyers

```sh
bashy garage-sale publish-outpost
```

This prints the address for buyers ("For buyers") and your own Staff
address ("For you, Staff", ending `/app/apps/garage-sale/`), plus a QR
code for a phone. Share only the buyers' address. Buyers need no account
and no login. If this computer is not linked yet, the command says so in
plain words and gives the next step.

## Close the shop

```sh
bashy garage-sale unpublish-outpost
```

After this, strangers can no longer open the shop.

## Use one shop only, not both ways

The shop can run in the console (above) or on its own
(`bashy dag -f spec/dag.md build`, set `STOREFRONT_STAFF_PASSCODE`
privately, then `./bin/storefront` on <http://127.0.0.1:8090>, signing in
to **Staff** as `staff`). The two ways keep separate lists of orders, so
pick one way for a sale and stay with it. If you switch, orders taken the
other way will not show up.

## Take payment

Cash at pickup is ready to use. Replace the sample PayPal details with your
own, or remove that entry. You can also paste Venmo or Zelle instructions or
an HTTPS Square payment link. Keep payment details in `payment_options` so the
buyer sees them after reserving. Open **Staff** (your Apps page above) and
choose **Record cash or other manual payment** only after checking that
the money arrived. Activate the
clerk facet if a helper will record cash.

For online checkout, follow the [Storefront Stripe setup](../storefront/README.md#try-pay-now-in-your-own-stripe-sandbox).
Set `shipping_cents` in your catalog to offer US shipping for one flat charge
per order. With Stripe on, buyers can choose delivery before reserving. Stripe
collects the shipping address at checkout.

To put a refunded item back on sale, wait until Staff says **refunded** and
choose **Relist items**. If a refund result is uncertain, check Stripe for the
original refund before trying again.

## Make a posting sheet

Use the buyers' address that `bashy garage-sale publish-outpost` printed.
From this
checkout's `garage-sale` folder, run one of these commands. Choose a fresh
folder outside the checkout or under a git-ignored directory. Set
`STOREFRONT_URL` to the running shop's address so the sheet uses current
stock. Leave it unset for an unopened shop. A `-` in place of the address
uses the published address for you.

```sh
POSTING_OWNER=true sh sheet.sh ../../my-sale facebook sale - - ../../sale-sheet
POSTING_OWNER=true sh sheet.sh ../../my-sale nextdoor item lamp https://example.org/sale ../../lamp-sheet
```

You can make both kinds of sheet for either site. Open `sheet.html` in the
new folder to review the text and photos. Nothing is sent from the sheet.

## Run the local checks

From this checkout's `garage-sale` folder, run `bashy dag -f spec/dag.md e2e`.
The checks use a local Stripe stand-in and disposable shops. They run offline
with Bashy, its Go toolchain, and the posting dependencies already installed.
For the publish commands only, run `bash publish_test.sh`.
