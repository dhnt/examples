package integration

import (
	"encoding/json"
	"github.com/qiangli/bashy/examples/payment-options/standin"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func start(t *testing.T, stripe string) (*standin.Stripe, string) {
	t.Helper()
	script, e := filepath.Abs("../../payment-options/payment-options.bsh")
	if e != nil {
		t.Fatal(e)
	}
	s := standin.Install(t, script)
	t.Setenv("DECISION", "allow")
	t.Setenv("STOREFRONT_STRIPE", stripe)
	t.Setenv("STOREFRONT_PAYMENT_OPTIONS", `[{"kind":"zelle","label":"Zelle","text":"<b>memo</b>"},{"kind":"cash","label":"Cash","text":"At pickup"}]`)
	t.Setenv("STOREFRONT_STAFF_PASSCODE", "fixture")
	t.Setenv("BASHY_APP_ADDR", "")
	dir := t.TempDir()
	t.Setenv("TEST_SHOP_DATA", dir)
	bin := filepath.Join(dir, "server")
	c := exec.Command("go", "build", "-o", bin, "./cmd/server")
	c.Dir = "../../storefront"
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	l.Close()
	c = exec.Command(bin, "-data", dir, "-addr", addr, "-dir", "../../storefront/spec/shop")
	c.Stderr = os.Stderr
	if e = c.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	base := "http://" + addr
	for range 300 {
		if r, e := http.Get(base); e == nil {
			r.Body.Close()
			return s, base
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("startup")
	return nil, ""
}
func page(t *testing.T, base, path string, f url.Values, staff bool) string {
	t.Helper()
	method := "GET"
	if f != nil {
		method = "POST"
	}
	r, _ := http.NewRequest(method, base+path, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if staff {
		r.SetBasicAuth("staff", "fixture")
	}
	resp, e := http.DefaultClient.Do(r)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("%s: %d %s", path, resp.StatusCode, b)
	}
	return string(b)
}
func field(t *testing.T, html, name string) string {
	t.Helper()
	m := regexp.MustCompile(`name="` + name + `" value="([a-f0-9]{64})"`).FindStringSubmatch(html)
	if m == nil {
		t.Fatal("missing " + name)
	}
	return m[1]
}
func TestFirstCheckout(t *testing.T) {
	s, base := start(t, "fixture")
	catalog := page(t, base, "/", nil, false)
	if strings.Contains(catalog, "Pay now") {
		t.Fatal("public link")
	}
	form := url.Values{"reservation": {field(t, catalog, "reservation")}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}}
	for range 2 {
		html := page(t, base, "/order?paid=true", form, false)
		if !strings.Contains(html, "https://checkout.invalid/plink_1") || !strings.Contains(html, "Pay now") || !strings.Contains(html, "&lt;b&gt;memo&lt;/b&gt;") {
			t.Fatal(html)
		}
	}
	if n, _ := s.Counts(); n != 1 {
		t.Fatal(n)
	}
	if strings.Contains(page(t, base, "/staff", nil, true), "pi_1") {
		t.Fatal("forged payment")
	}
	if s.Checkout("plink_1", false) != "pi_1" {
		t.Fatal("checkout")
	}
	html := page(t, base, "/order", form, false)
	if !strings.Contains(html, "Paid") || strings.Contains(html, "Pay now") {
		t.Fatal(html)
	}
	if !strings.Contains(page(t, base, "/staff", nil, true), "pi_1") {
		t.Fatal("missing payment")
	}
	s.Lock()
	s.Second = true
	s.Unlock()
	page(t, base, "/order", form, false)
	if !strings.Contains(page(t, base, "/staff", nil, true), "second payment") {
		t.Fatal("second payment not raised")
	}
	s.Lock()
	s.Second = false
	s.Unlock()
	id := field(t, page(t, base, "/staff", nil, true), "id")
	c := exec.Command("bashy", "payment-options", "refund", id, "4800", "2 × Desk lamp", "pickup", "pi_1")
	b, err := os.ReadFile(filepath.Join(os.Getenv("TEST_SHOP_DATA"), "storefront.json"))
	var shop struct{ ShopID string }
	if err != nil || json.Unmarshal(b, &shop) != nil || shop.ShopID == "" {
		t.Fatal("missing shop identifier")
	}
	c.Env = append(os.Environ(), "PAYMENT_SHOP="+shop.ShopID)
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	if !strings.Contains(page(t, base, "/order", form, false), "Refunded") || strings.Contains(page(t, base, "/", nil, false), `name="qty_lamp"`) {
		t.Fatal("refund did not keep stock off sale")
	}
}

func TestCancelAndRetry(t *testing.T) {
	s, base := start(t, "fixture")
	f := url.Values{"reservation": {field(t, page(t, base, "/", nil, false), "reservation")}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}}
	if html := page(t, base, "/order", f, false); !strings.Contains(html, "plink_1") {
		t.Fatal(html)
	}
	s.Open("plink_1")
	staff := page(t, base, "/staff", nil, true)
	id := field(t, staff, "id")
	remove := func(code int) {
		t.Helper()
		r, _ := http.NewRequest("DELETE", base+"/api/orders/"+id, nil)
		r.SetBasicAuth("staff", "fixture")
		resp, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		if resp.StatusCode != code {
			t.Fatal(resp.StatusCode)
		}
	}
	s.Lock()
	s.Refuse = "/v1/payment_links/plink_1"
	s.Unlock()
	remove(409)
	if html := page(t, base, "/order", f, false); strings.Contains(html, "Pay now") {
		t.Fatal("active link after failed cancellation")
	}
	if html := page(t, base, "/staff", nil, true); !strings.Contains(html, "Payment uncertain") {
		t.Fatal("no warning")
	}
	s.Lock()
	s.Refuse = ""
	s.Unlock()
	remove(200)
	if s.Checkout("plink_1", false) != "Sold" {
		t.Fatal("link still usable")
	}
	if html := page(t, base, "/order", f, false); !strings.Contains(html, "cancelled") {
		t.Fatal(html)
	}
	f.Set("reservation", field(t, page(t, base, "/", nil, false), "reservation"))
	if html := page(t, base, "/order", f, false); !strings.Contains(html, "plink_2") {
		t.Fatal(html)
	}
}
func TestExpiry(t *testing.T) {
	t.Setenv("STOREFRONT_HOLD", "4s")
	s, base := start(t, "fixture")
	f := url.Values{"id": {strings.Repeat("a", 64)}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}, "max_cents": {"4800"}}
	if html := page(t, base, "/api/orders", f, false); !strings.Contains(html, "plink_1") {
		t.Fatal(html)
	}
	for range 150 {
		if strings.Contains(page(t, base, "/staff", nil, true), "expired") {
			if s.Checkout("plink_1", false) != "Sold" {
				t.Fatal("link still usable")
			}
			if !strings.Contains(page(t, base, "/", nil, false), `name="qty_lamp"`) {
				t.Fatal("stock held")
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("reservation did not expire")
}
func TestPastedDetailsWithoutStripe(t *testing.T) {
	s, base := start(t, "")
	f := url.Values{"reservation": {field(t, page(t, base, "/", nil, false), "reservation")}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}}
	html := page(t, base, "/order", f, false)
	if !strings.Contains(html, "&lt;b&gt;memo&lt;/b&gt;") || !strings.Contains(html, "Cash") || strings.Contains(html, "Pay now") || s.Reads+s.Writes != 0 {
		t.Fatal(html)
	}
}

func TestFirstLinkRefusal(t *testing.T) {
	s, base := start(t, "fixture")
	s.Lock()
	s.Refuse = "/v1/payment_links"
	s.RefusalCode = 403
	s.Unlock()
	id := strings.Repeat("c", 64)
	f := url.Values{"id": {id}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}, "max_cents": {"4800"}}
	receipt := page(t, base, "/api/orders", f, false)
	if !strings.Contains(receipt, "Cash") {
		t.Error("manual payment choices disappeared after a definite refusal")
	}
	b, err := os.ReadFile(filepath.Join(os.Getenv("TEST_SHOP_DATA"), "storefront.json"))
	var saved struct {
		Orders []struct{ Payment struct{ Started bool } }
	}
	if err != nil || json.Unmarshal(b, &saved) != nil || len(saved.Orders) != 1 || saved.Orders[0].Payment.Started {
		t.Error("refused create left a started marker in the store")
	}
	staff := page(t, base, "/staff", nil, true)
	if !strings.Contains(staff, "Stripe HTTP 403. Stripe refused: the key may not create payment links.") || strings.Contains(staff, "assignment mismatch") {
		t.Fatal(staff)
	}
	page(t, base, "/staff/orders/payment", url.Values{"id": {id}, "action": {"cancel"}, "token": {field(t, staff, "token")}}, true)
	if !strings.Contains(page(t, base, "/staff", nil, true), "cancelled") {
		t.Fatal("reservation held")
	}
}

func TestMissingKnownLinkHoldsStock(t *testing.T) {
	t.Setenv("STOREFRONT_HOLD", "8s")
	s, base := start(t, "fixture")
	id := strings.Repeat("d", 64)
	f := url.Values{"id": {id}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}, "max_cents": {"4800"}}
	if receipt := page(t, base, "/api/orders", f, false); !strings.Contains(receipt, "plink_1") {
		t.Fatal(receipt)
	}
	s.Lock()
	s.HideLinks = true
	s.Unlock()
	staff := page(t, base, "/staff", nil, true)
	form := url.Values{"id": {id}, "action": {"cancel"}, "token": {field(t, staff, "token")}}
	post := func(owner bool) (int, string) {
		t.Helper()
		r, _ := http.NewRequest("POST", base+"/staff/orders/payment", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if owner {
			r.SetBasicAuth("staff", "fixture")
		}
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, body := post(true); code != 409 || !strings.Contains(body, "The key belongs to another Stripe account than this link.") {
		t.Fatalf("cancel: %d %s", code, body)
	}
	time.Sleep(9 * time.Second)
	page(t, base, "/api/orders", f, false) // Replay after expiry to reconcile the hold.
	staff = page(t, base, "/staff", nil, true)
	if !strings.Contains(staff, "Release reservation by hand") || strings.Contains(page(t, base, "/", nil, false), `name="qty_lamp"`) {
		t.Fatal("expiry released stock or omitted the recovery action")
	}
	form.Set("action", "release")
	if code, _ := post(true); code < 400 {
		t.Fatal("release without attestation")
	}
	s.CloseLink("plink_1")
	form.Set("closed_unpaid", "yes")
	if code, _ := post(false); code < 400 {
		t.Fatal("release without owner sign-in")
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		code, body := post(true)
		if code == 303 {
			break
		}
		if code != 409 || !strings.Contains(body, "payment check in progress") || time.Now().After(deadline) {
			t.Fatalf("manual release: %d %s", code, body)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(page(t, base, "/", nil, false), `name="qty_lamp"`) {
		t.Fatal("owner release did not return stock")
	}
}

func TestWrongStripeTotal(t *testing.T) {
	s, base := start(t, "fixture")
	id := strings.Repeat("e", 64)
	f := url.Values{"id": {id}, "name": {"Buyer"}, "contact": {"placeholder"}, "qty_lamp": {"2"}, "max_cents": {"4800"}}
	page(t, base, "/api/orders", f, false)
	s.Checkout("plink_1", false)
	s.Lock()
	s.WrongTotal = true
	s.Unlock()
	page(t, base, "/api/orders", f, false)
	staff := page(t, base, "/staff", nil, true)
	if !strings.Contains(staff, "The Stripe payment total does not match the order total.") || strings.Contains(staff, "payment-options failed") {
		t.Fatal("Staff did not show the total mismatch")
	}
}
