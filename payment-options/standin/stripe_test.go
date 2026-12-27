package standin

import (
	"net/url"
	"testing"
)

func TestRefusals(t *testing.T) {
	s := new(Stripe)
	good := url.Values{"line_items[0][quantity]": {"1"}, "line_items[0][price_data][unit_amount]": {"500"}, "line_items[0][price_data][currency]": {"usd"}, "line_items[0][price_data][product_data][name]": {"Lamp"}, "metadata[shop]": {"shop"}, "metadata[request]": {"request"}, "metadata[reservation]": {"order"}, "inactive_message": {"Sold"}, "restrictions[completed_sessions][limit]": {"1"}}
	for k := range good {
		f, _ := url.ParseQuery(good.Encode())
		f.Del(k)
		if s.write("/v1/payment_links", f) != nil {
			t.Fatal("accepted without", k)
		}
	}
	if s.write("/v1/payment_links", good) == nil {
		t.Fatal("valid request")
	}
	f := url.Values{"payment_intent": {"pi_1"}, "amount": {"500"}, "metadata[shop]": {"shop"}, "metadata[request]": {"refund"}}
	if s.write("/v1/refunds", f) != nil {
		t.Fatal("refunded missing payment")
	}
	s.Checkout("plink_1", false)
	if s.write("/v1/refunds", f) == nil || s.write("/v1/refunds", f) != nil {
		t.Fatal("full refund limit")
	}
}
