package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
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

func TestLateConfirmation(t *testing.T) {
	for _, sold := range []bool{false, true} {
		s := manualShop(t)
		h := s.handler()
		request(h, "POST", "/order", browserOrder(), false)
		o := s.records.Orders[0]
		o.Payment.Expires = time.Now().Add(-time.Minute)
		if sold {
			s.sweep()
			request(h, "POST", "/order", browserOrder(), false)
		}
		w := request(h, "POST", "/staff/orders/payment", url.Values{"token": {s.pickupCloseToken()}, "action": {"confirm"}, "id": {o.Receipt.ID}}, true)
		if sold && (w.Code != 409 || !strings.Contains(w.Body.String(), "refund")) || !sold && (w.Code != 303 || s.records.Orders[0].Receipt.Status != "paid") {
			t.Errorf("sold=%t: %d %s", sold, w.Code, w.Body)
		}
	}
}
func TestSmallStripeOnlyOrder(t *testing.T) {
	s := manualShop(t)
	s.pay.stripe = "fixture"
	s.pay.options = nil
	s.catalog.Items[1].Price = 12
	w := request(s.handler(), "POST", "/order", browserOrder(), false)
	if w.Code != 400 || len(s.records.Orders) != 0 {
		t.Fatalf("status %d, reserved %d orders", w.Code, len(s.records.Orders))
	}
}

func TestManualPaymentInStripeTestMode(t *testing.T) {
	s := manualShop(t)
	s.pay.stripe = "test"
	s.catalog.Items[1].Price = 12
	h := s.handler()
	id := newReservationID()
	f := url.Values{"id": {id}, "max_cents": {"24"}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}}
	request(h, "POST", "/api/orders", f, false)
	w := request(h, "POST", "/staff/orders/payment", url.Values{"id": {id}, "token": {s.pickupCloseToken()}, "action": {"confirm"}}, true)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body)
	}
	receipt := request(h, "POST", "/api/orders", f, false).Body.String()
	staff := request(h, "GET", "/staff", nil, true).Body.String()
	// Simulate a manual payment saved by the previous version.
	s.records.Orders[0].Receipt.TestNotice = testNotice
	if err := s.save(s.records); err != nil {
		t.Fatal(err)
	}
	reopened, err := openShop(testShop, filepath.Dir(s.file), "test-passcode")
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{receipt, staff, request(reopened.handler(), "GET", "/staff", nil, true).Body.String()} {
		if strings.Contains(body, testNotice) {
			t.Error("manual payment has the Stripe test label")
		}
	}
}

func TestTestReceiptSurvivesRestart(t *testing.T) {
	s := manualShop(t)
	s.pay.stripe = "test"
	bin := t.TempDir()
	delegate := `#!/bin/sh
unset BASHY_FLEET_TOKEN
[ "$1" = secret ] && [ "$2" = exec ] || exit 1
printf '%s\n' '{"status":"paid","payment":"pi_fixture"}'
`
	if err := os.WriteFile(filepath.Join(bin, "bashy"), []byte(delegate), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	f := url.Values{"id": {newReservationID()}, "max_cents": {"4800"}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}}
	receipt := request(s.handler(), "POST", "/api/orders", f, false)
	if receipt.Code != 201 || !strings.Contains(receipt.Body.String(), testNotice) || !strings.Contains(receipt.Body.String(), `"status":"paid"`) {
		t.Fatal(receipt.Body)
	}
	stored, err := os.ReadFile(s.file)
	if err != nil || !strings.Contains(string(stored), testNotice) {
		t.Fatal("missing notice on disk", err)
	}
	reopened, err := openShop(testShop, filepath.Dir(s.file), "test-passcode")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request(reopened.handler(), "GET", "/staff", nil, true).Body.String(), testNotice) {
		t.Fatal("missing test notice after settings change")
	}
}

func TestSmallOrderManualFallback(t *testing.T) {
	s := manualShop(t)
	s.pay.stripe = "fixture"
	s.catalog.Items[1].Price = 25
	f := browserOrder()
	f.Set("qty_lamp", "1")
	w := request(s.handler(), "POST", "/order", f, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "$0.50") || !strings.Contains(w.Body.String(), "Cash") {
		t.Fatal(w.Code, w.Body)
	}
	o := s.records.Orders[0]
	w = request(s.handler(), "POST", "/staff/orders/payment", url.Values{"id": {o.Receipt.ID}, "action": {"cancel"}, "token": {s.pickupCloseToken()}}, true)
	if w.Code != 303 || s.inventory()[1].Stock != 2 {
		t.Fatal(w.Code, w.Body)
	}
}
func TestLongStripeSummary(t *testing.T) {
	summary := stripeSummary([]pickupLine{{Name: strings.Repeat("灯", 600), Quantity: 1}})
	if !strings.HasPrefix(summary, "1 × 灯") || !strings.HasSuffix(summary, "…") || !utf8.ValidString(summary) || len(summary) > 500 {
		t.Fatal(summary)
	}
}

func TestWrappedRefusal(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
unset BASHY_FLEET_TOKEN
printf '%s\n' '{"error":"Stripe HTTP 403. Stripe refused: the key may not create payment links."}' 'wrapper diagnostic: sentinel' >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "bashy"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	err := runPayment("shop", "test", &paymentReply{}, "create")
	if err == nil || err.Error() != "Stripe HTTP 403. Stripe refused: the key may not create payment links." {
		t.Fatal(err)
	}
}

func TestCloseCashWithSwappedKeyDuringCheck(t *testing.T) {
	s := manualShop(t)
	request(s.handler(), "POST", "/order", browserOrder(), false)
	o := s.records.Orders[0]
	o.Receipt.Status = "paid"
	o.Payment.Reference = "owner"
	o.Payment.Warning = linkAccountMismatch
	s.pay.busy[o.Receipt.ID] = true
	if code := s.closeOrder(o.Receipt.ID); code != http.StatusOK || s.records.Orders[0].Receipt.Status != "closed" {
		t.Fatalf("close paid cash order during Stripe check: status %d", code)
	}
}

func TestCashWhileStripeCheckIsRunning(t *testing.T) {
	s := manualShop(t)
	h := s.handler()
	request(h, "POST", "/order", browserOrder(), false)
	o := s.records.Orders[0]
	// An in-flight Stripe call has dropped the shop lock.
	s.pay.stripe = "fixture"
	o.Payment.Stripe = "fixture"
	s.pay.busy[o.Receipt.ID] = true
	form := url.Values{"token": {s.pickupCloseToken()}, "action": {"confirm"}, "id": {o.Receipt.ID}}
	response := request(h, "POST", "/staff/orders/payment", form, true)
	o = s.records.Orders[0]
	if response.Code != 303 || o.Receipt.Status != "paid" || !o.Payment.Started {
		t.Fatalf("cash must record now and leave Stripe for review: %d %s", response.Code, response.Body)
	}
}
