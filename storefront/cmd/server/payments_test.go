package main

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func manualShop(t *testing.T) *shop {
	t.Helper()
	t.Setenv("STOREFRONT_STRIPE", "")
	t.Setenv("STOREFRONT_PAYMENT_OPTIONS", "")
	t.Setenv("BASHY_APP_ADDR", "")
	s, e := openShop(testShop, t.TempDir(), "test-passcode")
	if e != nil {
		t.Fatal(e)
	}
	s.pay = &paymentSettings{hold: time.Hour, options: []paymentOption{{Kind: "cash", Label: "Cash", Text: "At pickup"}, {Kind: "venmo", Label: "Venmo", Link: "https://example.invalid/pay"}, {Kind: "zelle", Label: "<b>", Text: "<script>unsafe</script>"}}, busy: map[string]bool{}}
	return s
}
func browserOrder() url.Values {
	return url.Values{"name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}, "reservation": {newReservationID()}}
}
func TestOwnerPayment(t *testing.T) {
	s := manualShop(t)
	h := s.handler()
	f := browserOrder()
	w := request(h, "POST", "/order?paid=true", f, false)
	if w.Code != 200 || strings.Contains(w.Body.String(), "<script>") || !strings.Contains(w.Body.String(), "&lt;script&gt;") || !strings.Contains(w.Body.String(), "https://example.invalid/pay") {
		t.Fatal(w.Body)
	}
	id := s.records.Orders[0].Receipt.ID
	if s.closeOrder(id) != 409 {
		t.Fatal("unpaid pickup")
	}
	staff := url.Values{"token": {s.pickupCloseToken()}, "action": {"confirm"}, "id": {id}}
	for _, owner := range []bool{false, true} {
		if owner {
			staff.Set("token", "bad")
		}
		if w = request(h, "POST", "/staff/orders/payment", staff, owner); w.Code < 400 {
			t.Fatal(w.Code)
		}
	}
	staff.Set("token", s.pickupCloseToken())
	if w = request(h, "POST", "/staff/orders/payment", staff, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body)
	}
	if w = request(h, "DELETE", "/api/orders/"+id, nil, true); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if s.closeOrder(id) != 200 || s.inventory()[1].Stock != 0 {
		t.Fatal("sold stock")
	}
	if w = request(h, "POST", "/order", browserOrder(), false); w.Code < 400 {
		t.Fatal("sold twice")
	}
	if w = request(h, "POST", "/order", url.Values{"refresh": {"1"}, "reservation": {id}}, false); w.Code != 404 {
		t.Fatal("public ID replay")
	}
}
func TestHoldRaceAndExpiry(t *testing.T) {
	s := manualShop(t)
	h := s.handler()
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- request(h, "POST", "/order", browserOrder(), false).Code }()
	}
	wg.Wait()
	if len(s.records.Orders) != 1 || (<-codes == 200) == (<-codes == 200) {
		t.Fatal("stock race")
	}
	s.records.Orders[0].Payment.Expires = time.Now().Add(-time.Minute)
	s.sweep()
	if s.inventory()[1].Stock != 2 || s.records.Orders[0].Receipt.Status != "expired" {
		t.Fatal("expiry")
	}
}
func TestAPIPaymentReplayAndCancel(t *testing.T) {
	s := manualShop(t)
	h := s.handler()
	id := newReservationID()
	f := url.Values{"name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}, "id": {id}, "max_cents": {"4800"}}
	for _, code := range []int{201, 200} {
		w := request(h, "POST", "/api/orders", f, false)
		if w.Code != code || !strings.Contains(w.Body.String(), "payment_options") {
			t.Fatal(w.Code, w.Body)
		}
	}
	if w := request(h, http.MethodDelete, "/api/orders/"+id, nil, true); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request(h, "POST", "/api/orders", f, false); w.Code != 200 || !strings.Contains(w.Body.String(), "cancelled") || strings.Contains(w.Body.String(), "payment_options") {
		t.Fatal(w.Code, w.Body)
	}
	if s.inventory()[1].Stock != 2 {
		t.Fatal("stock held")
	}
}

func TestSettingsChanged(t *testing.T) {
	s := manualShop(t)
	f := browserOrder()
	if w := request(s.handler(), "POST", "/order", f, false); w.Code != 200 {
		t.Fatal(w.Code)
	}
	reopened, e := openShop(testShop, filepath.Dir(s.file), "test-passcode")
	if e != nil {
		t.Fatal(e)
	}
	if reopened.records.Orders[0].Payment.Warning == "" {
		t.Fatal("missing staff warning")
	}
	if w := request(reopened.handler(), "POST", "/order", f, false); w.Code != 409 {
		t.Fatal("stale order accepted")
	}
}
