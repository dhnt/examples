# Payment options contract

1. Create and full refund each require a matching money decision showing the reservation, item, mode and USD total, plus the payment for refunds.
2. Replaying an approved request, even after a lost answer and key eviction, yields one link per reservation and one refund per payment.
3. A second checkout on a completed link sees Sold. Shipping requires a US shipping address and pickup omits address collection.
4. Only a paid Checkout Session for this link and exact currency and total supplies a payment ID. Duplicate answers count once and a distinct second payment raises an alert.
5. Only a scoped restricted test credential reaches Stripe. Output, approval and journal contain no credential.
6. Options have kind, label and either an HTTPS link or plain text. Consumers escape text in HTML.
7. No configuration yields cash at pickup without Stripe.

Reload test for the store — replaying a browser or API reservation preserves its ID and link. A new reservation for the same item gets a fresh link.

## Stripe boundaries checked 2026-12-27

* [Version](https://docs.stripe.com/api/versioning), [Basic auth](https://docs.stripe.com/api/authentication) and [restricted keys](https://docs.stripe.com/keys). The loopback fixture accepts only a fixed dummy credential.
* [Create](https://docs.stripe.com/api/payment-link/create.md?query=line_items) requires quantity and a price or inline price data with currency, product or product data and amount. This subset uses USD cents, one named product and quantity one. The example imposes the [USD settlement minimum](https://docs.stripe.com/currencies#minimum-and-maximum-charge-amounts) before checkout.
* [Limits, closed message and shipping](https://docs.stripe.com/payment-links/customize) and [allowed countries](https://docs.stripe.com/api/payment-link/create.md?query=shipping_address_collection). Limit completed sessions to one. A completion alone does not prove payment.
* [Link metadata and active flag](https://docs.stripe.com/api/payment-link/object), [list and paginate](https://docs.stripe.com/api/payment-link/list), [deactivate](https://docs.stripe.com/api/payment-link/update). The [v1 idempotency cache](https://docs.stripe.com/api/idempotent_requests) can forget a key after 24 hours and rejects changed parameters on reuse. Keep a durable intent before sending. A definite refusal clears it. After
  an uncertain result, check every page of links for this shop and order.
  A successful lookup that finds no link clears an intent without a link ID.
  Save the link ID as soon as the create response or reconciliation identifies
  it. If a later lookup omits that ID, keep the journal and report the account
  mismatch. A failed lookup keeps the intent for the next check.
* [List sessions by link](https://docs.stripe.com/api/checkout/sessions/list), [session fields](https://docs.stripe.com/api/checkout/sessions/object), [expire open sessions](https://docs.stripe.com/api/checkout/sessions/expire). A completed unpaid session requires owner attention.
* [Refund by PaymentIntent](https://docs.stripe.com/api/refunds/create) rejects an invalid or already fully refunded payment. [List by intent](https://docs.stripe.com/api/refunds/list) and check [refund status](https://docs.stripe.com/api/refunds/object) for success.

The fake accepts a deliberately narrow subset. Extra payments and duplicate rows are fault injections outside normal checkout.

Before displaying a URL, [retrieve the link](https://docs.stripe.com/api/payment-link/retrieve)
and [expand its line items](https://docs.stripe.com/api/payment-link/object.md?query=line_items)
to verify quantity, currency, total, shipping mode and [completion limit](https://docs.stripe.com/api/payment-link/object.md?query=restrictions).
Keep generated links private and leave their settings unchanged.
