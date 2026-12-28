# Garage sale

Open a small shop for used things. A neighbor can reserve an item and get a pickup
number. On **Staff**, record the money you received and mark the item picked up.

## Open your sale

From the `garage-sale` folder in this checkout, run:

```sh
sh source.sh ../../my-sale
cd ../../my-sale
bashy app add garage-sale --type shaped --source "$PWD"
bashy app
```

Choose **Garage sale** in the console. Open **Staff** as the owner. To run the
shop on its own, build with `bashy dag -f spec/dag.md build`, set
`STOREFRONT_STAFF_PASSCODE` privately, and run `./bin/storefront`.
Open <http://127.0.0.1:8090> and sign in to **Staff** as `staff`.

Edit `cmd/server/catalog.json` in your sale folder before registering it. Set
`name`, add or remove items, and set prices in cents. Put JPEG or PNG photos in
`cmd/server/photos` and fill in each item's `photo` with its filename. The shop
removes photo metadata before serving the image. Set `pickup_place` and
`hours`. Buyers see the pickup place after reserving. The owner's **Today**
shows how many items are reserved and waiting.

To change a registered shop, you can ask
`bashy shape wish garage-sale "Name the shop Weekend Garage Sale"`.
Preview and approve the change in the console.

## Take payment

Cash at pickup is ready to use. Replace the sample PayPal details with your
own, or remove that entry. You can also paste Venmo or Zelle instructions or
an HTTPS Square payment link. Keep payment details in `payment_options` so the
buyer sees them after reserving. Open **Staff** and choose **Record cash or other
manual payment** only after checking that the money arrived. Activate the
clerk facet if a helper will record cash.

For online checkout, follow the [Storefront Stripe setup](../storefront/README.md#try-pay-now-in-your-own-stripe-sandbox).
Set `shipping_cents` in your catalog to offer US shipping for one flat charge
per order. With Stripe on, buyers can choose delivery before reserving. Stripe
collects the shipping address at checkout.

To put a refunded item back on sale, wait until Staff says **refunded** and
choose **Relist items**. If a refund result is uncertain, check Stripe for the
original refund before trying again.

## Make a posting sheet

From this checkout's `garage-sale` folder, run one of these commands. Use your
shop's public HTTPS address and choose a fresh folder outside the checkout
or under a git-ignored directory. Set `STOREFRONT_URL` to the running shop's
address so the sheet uses current stock. Leave it unset for an unopened shop.

```sh
POSTING_OWNER=true sh sheet.sh ../../my-sale facebook sale - https://example.org/sale ../../sale-sheet
POSTING_OWNER=true sh sheet.sh ../../my-sale nextdoor item lamp https://example.org/sale ../../lamp-sheet
```

You can make both kinds of sheet for either site. Open `sheet.html` in the
new folder to review the text and photos. Nothing is sent from the sheet.

## Run the local checks

From this checkout's `garage-sale` folder, run `bashy dag -f spec/dag.md e2e`.
The checks use a local Stripe stand-in and disposable shops. They run offline
with Bashy, its Go toolchain, and the posting dependencies already installed.
