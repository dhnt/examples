# Payment options

Run `go test ./...` with Bash# (bashy) and Go available. Tests use a local
delegate, a temporary journal and a loopback service. No account is needed.
See [the contract](CONTRACT.md) for the API sources and subset.

From this directory run `bashy register.sh` to register the command and skill.
`bashy payment-options options` returns the default cash option. Pass one
JSON array argument to replace the defaults. For example,

```json
[
  {"kind":"cash","label":"Cash","text":"Pay at pickup"},
  {"kind":"paypal","label":"PayPal","link":"https://example.invalid/pay"},
  {"kind":"venmo","label":"Venmo","text":"Ask for the payment handle"},
  {"kind":"zelle","label":"Zelle","text":"Use your order number as the memo"},
  {"kind":"square","label":"Square","link":"https://example.invalid/square"}
]
```

Render text and labels as text. A Stripe option comes only from an active
reservation. Keep its URL between the owner and buyer. Use the same private
BASHY_HOME and Stripe sandbox throughout. The standalone command saves a
random shop ID in its private journal. For storefront orders, export
`PAYMENT_SHOP` using the `ShopID` from the store’s data file. Each link
belongs to that shop and reservation. Use a new order ID for each sale.

## Owner walkthrough in Stripe test mode

1. In your own [Stripe sandbox](https://docs.stripe.com/keys), create a restricted
   test key. Allow Payment Links write, Products and Prices write for inline
   prices, Checkout Sessions write for reading and expiring sessions, and
   refund access (Charges and refunds write). Leave unrelated resources off.
   Check the Dashboard's request log if permissions need adjustment.
2. Sign in to dhnt. The vault is a dhnt cloud service and keeps the restricted key there. Save it through the private vault prompt.
   `bashy ask --name PAYMENT_KEY --stdout | bashy secret set payment-options/stripe`
3. Define this shell function in your terminal.

   ```sh
   payment_test() {
     bashy secret exec payment-options/stripe=PAYMENT_KEY -- bashy payment-options "$@"
   }
   ```

4. Run `payment_test create sample-001 1500 Basket pickup`. Review the money
   decision with `bashy approve show key:KEY` using the returned approval_key.
   Allow it in the owner inbox and repeat the command. Check the item and USD
   total on the resulting hosted page. Use a fresh ID for another trial.
5. Use [Stripe's test card instructions](https://docs.stripe.com/testing)
   in the sandbox. Run `payment_test status sample-001 1500 Basket pickup`.
   Check for paid and a payment ID. Reopening the URL should show Sold.
6. Run `payment_test refund sample-001 1500 Basket pickup PAYMENT_ID` with
   that ID. Review and approve, repeat and verify refunded. For an unused link
   run `payment_test deactivate sample-001 1500 Basket pickup`. Check
   `payment_test list` and the sandbox Dashboard.

For shipping, include the flat fee in the amount and use shipping in every
command for that sale. The script requests a US address at checkout.
Do not edit generated links or enable extra charges. Keep the journal across
restarts. On unknown results rerun the exact request to read Stripe. If it
remains unresolved, stop and reconcile in the Dashboard before starting a
different reservation. The stand-in cannot establish sandbox permissions,
payment method availability or actual checkout behaviour. Live keys are refused.
