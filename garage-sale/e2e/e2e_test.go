// Garage sale journeys against the real server and scripts, with local stand-ins.
package e2e

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/qiangli/bashy/examples/payment-options/standin"
)

const root = "../.."

type store struct {
	*testing.T
	base, data, src string
	stripe          *standin.Stripe
	srv             *exec.Cmd
	bin             string
	console         bool
}
type opt struct {
	stripe, options, catalog, hold, source string
	console                                bool
}

const manual = `[{"kind":"cash","label":"Cash","text":"At pickup"},{"kind":"zelle","label":"Zelle","text":"<b>memo</b>"},{"kind":"venmo","label":"Venmo","text":"@shop<script>"},{"kind":"paypal","label":"PayPal","link":"https://example.invalid/pay"},{"kind":"square","label":"Square","link":"https://example.invalid/square"}]`

func open(t *testing.T, o opt) *store {
	t.Helper()
	script, _ := filepath.Abs(root + "/payment-options/payment-options.bsh")
	x := &store{T: t, stripe: standin.Install(t, script), data: t.TempDir(), console: o.console}
	t.Setenv("DECISION", "allow")
	t.Setenv("STOREFRONT_STRIPE", o.stripe)
	t.Setenv("STOREFRONT_PAYMENT_OPTIONS", o.options)
	t.Setenv("STOREFRONT_HOLD", o.hold)
	t.Setenv("STOREFRONT_STAFF_PASSCODE", "fixture")
	t.Setenv("BASHY_APP_ADDR", "")
	t.Setenv("BASHY_ADAPTER_INPROC", "1")
	t.Setenv("BASHY_COORD_DIR", t.TempDir())
	if o.console {
		t.Setenv("BASHY_APP_ADDR", "test")
	}
	x.src = root + "/storefront/spec/shop"
	if o.source != "" {
		x.src = o.source
	}
	if o.catalog != "" {
		x.src = t.TempDir()
		d := x.src + "/cmd/server"
		os.MkdirAll(d, 0700)
		b, _ := os.ReadFile(root + "/storefront/spec/shop/cmd/server/facets.json")
		if o.console {
			b = bytes.Replace(b, []byte(`"dormant"`), []byte(`"active"`), 1)
		}
		os.WriteFile(d+"/facets.json", b, 0600)
		os.WriteFile(d+"/catalog.json", []byte(o.catalog), 0600)
	}
	x.bin = filepath.Join(t.TempDir(), "server")
	c := exec.Command("go", "build", "-o", x.bin, "./cmd/server")
	c.Dir = root + "/storefront"
	c.Env = append(os.Environ(), "GOWORK=off")
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	x.start()
	t.Cleanup(func() { x.stop() })
	return x
}
func (x *store) stop() { x.srv.Process.Kill(); x.srv.Wait() }
func (x *store) start() {
	x.Helper()
	a := localAddress(x.T)
	x.srv = exec.Command(x.bin, "-data", x.data, "-addr", a, "-dir", x.src)
	x.srv.Stderr = os.Stderr
	if e := x.srv.Start(); e != nil {
		x.Fatal(e)
	}
	x.base = "http://" + a
	for range 300 {
		if r, e := http.Get(x.base); e == nil {
			r.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	x.Fatal("shop did not start")
}

// do sends one request as who: "" a visitor, "owner", "helper" (console only).
func (x *store) do(who, method, path string, f url.Values) (int, string) {
	r, _ := http.NewRequest(method, x.base+path, strings.NewReader(f.Encode()))
	if f != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	switch {
	case x.console && who == "owner":
		r.Header.Set("X-Bashy-Facet", "owner")
	case x.console && who == "helper":
		r.Header.Set("X-Bashy-Facet", "member")
		r.Header.Set("X-Bashy-Groups", "clerk")
	case who == "owner":
		r.SetBasicAuth("staff", "fixture")
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	p, e := c.Do(r)
	if e != nil {
		return 0, e.Error()
	}
	defer p.Body.Close()
	b, _ := io.ReadAll(p.Body)
	return p.StatusCode, string(b)
}

var reHex = func(n string) *regexp.Regexp { return regexp.MustCompile(`name="` + n + `" value="([a-f0-9]{64})"`) }

func field(html, n string) string {
	if m := reHex(n).FindStringSubmatch(html); m != nil {
		return m[1]
	}
	return ""
}
func (x *store) form(name, item, qty string) url.Values {
	_, h := x.do("", "GET", "/", nil)
	f := url.Values{"name": {name}, "contact": {name + "@example.test"}, "qty_" + item: {qty}}
	if v := field(h, "reservation"); v != "" {
		f.Set("reservation", v)
	}
	return f
}
func (x *store) inStock(item string) bool {
	_, h := x.do("", "GET", "/", nil)
	return strings.Contains(h, `name="qty_`+item+`"`)
}
func (x *store) orders() (out []struct {
	ID, Status, Payment string
	Warning             string `json:"payment_warning"`
}) {
	_, b := x.do("owner", "GET", "/api/orders", nil)
	json.Unmarshal([]byte(b), &out)
	return
}
func (x *store) pay(who, id, action string) (int, string) {
	_, h := x.do("owner", "GET", "/staff", nil)
	return x.do(who, "POST", "/staff/orders/payment", url.Values{"id": {id}, "action": {action}, "token": {field(h, "token")}})
}
func (x *store) want(ok bool, what string, extra ...any) {
	x.Helper()
	if ok {
		x.Log("ok   ", what)
	} else {
		x.Errorf("FAIL  %s %v", what, extra)
	}
}
func has(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
func script(env []string, stdin, file string, args ...string) (string, error) {
	c := exec.Command("bashy", append([]string{"--bashsharp", file}, args...)...)
	c.Env = append(os.Environ(), env...)
	c.Stdin = strings.NewReader(stdin)
	b, e := c.CombinedOutput()
	return string(b), e
}

const one = `{"items":[{"id":"lamp","name":"Desk lamp","price_cents":2400,"stock":1,"condition":"Used"},{"id":"chair","name":"Chair","price_cents":1500,"stock":1}],"hours":{"Monday":"10:00-17:00"},"pickup_place":"Side door","bookings_per_day":3}`

func saleSource(t *testing.T) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "sale")
	cmd := exec.Command("sh", "../source.sh", d)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make sale source: %v %s", err, b)
	}
	return d
}

func TestE01Open(t *testing.T) {
	d := saleSource(t)
	x := open(t, opt{source: d})
	_, h := x.do("", "GET", "/", nil)
	_, today := x.do("owner", "GET", "/today.json", nil)
	x.want(has(h, "<h1>Garage sale</h1>") && has(today, "Choose a name"), "default name and owner reminder")
	x.stop()

	file := filepath.Join(d, "cmd/server/catalog.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`"name": ""`), []byte(`"name": "Oak Street Sale"`), 1)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}

	photo := filepath.Join(d, "cmd/server/photos/lamp.png")
	data, err = os.ReadFile(photo)
	if err != nil {
		t.Fatal(err)
	}
	// Insert a valid PNG location text chunk before IEND.
	location := []byte("tEXtLocation\x00private coordinates")
	var chunk bytes.Buffer
	binary.Write(&chunk, binary.BigEndian, uint32(len(location)-4))
	chunk.Write(location)
	binary.Write(&chunk, binary.BigEndian, crc32.ChecksumIEEE(location))
	data = append(append(append([]byte{}, data[:len(data)-12]...), chunk.Bytes()...), data[len(data)-12:]...)
	if err := os.WriteFile(photo, data, 0600); err != nil {
		t.Fatal(err)
	}

	x.start()
	_, h = x.do("", "GET", "/", nil)
	_, j := x.do("", "GET", "/catalog.json", nil)
	_, agent := x.do("", "GET", "/llms.txt", nil)
	x.want(has(h, "Desk lamp", "Blue vase", "Set of books") && has(j, "Desk lamp", "Blue vase", "Set of books"), "three sample items on page and agent document")
	x.want(has(h, "Oak Street Sale") && has(j, "Oak Street Sale") && has(agent, "Oak Street Sale"), "name on page and agent documents")
	for _, path := range []string{"/book", "/staff"} {
		_, page := x.do("owner", "GET", path, nil)
		x.want(has(page, "<title>Oak Street Sale</title>"), "shop title on "+path)
	}
	var catalog struct{ Items []struct{ Photo string } }
	if err := json.Unmarshal([]byte(j), &catalog); err != nil || len(catalog.Items) != 3 {
		t.Fatal("catalog photos", err)
	}
	for _, item := range catalog.Items {
		x.want(item.Photo != "" && has(h, item.Photo), "item photo on page and in catalog")
		code, photo := x.do("", "GET", "/"+item.Photo, nil)
		_, err := jpeg.Decode(strings.NewReader(photo))
		x.want(code == 200 && err == nil && !has(photo, "private coordinates") && !has(photo, "eXIf"), "photo is readable and stripped of location", code, err)
	}
	_, receipt := x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	x.want(has(receipt, "Oak Street Sale", "Pay at pickup", "PayPal", "09:00", "pickup spot"), "default payment and pickup details on receipt")
	_, today = x.do("owner", "GET", "/today.json", nil)
	x.want(has(today, "1 item reserved and waiting", `"app":"garage-sale"`, "orders --app garage-sale") && !has(today, "Choose a name"), "Today shows the waiting reservation")
}

func TestE02Cash(t *testing.T) {
	x := open(t, opt{catalog: one})
	code, h := x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	x.want(code == 200 && has(h, `class="number"`, "$24.00", "Side door", "10:00-17:00", "Pay in cash"), "A sees number, total, place, hours, cash", code)
	x.want(!x.inStock("lamp"), "item is gone for B")
	id := x.orders()[0].ID
	out, e := script([]string{"STOREFRONT_URL=" + x.base}, "", root+"/storefront/storefront.bsh", "close", id)
	x.want(e == nil && x.orders()[0].Status == "closed", "staff close by verb", out, e)
}

func TestE02CashByHelperWithPaymentOptions(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, console: true})
	code, h := x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	x.want(code == 200 && has(h, `class="number"`, "$24.00", "Side door", "Cash"), "A sees number, total, place, cash", code)
	id := x.orders()[0].ID
	code, _ = x.do("helper", "GET", "/api/orders", nil)
	x.want(code == 200, "helper reads orders", code)
	code, b := x.pay("helper", id, "confirm")
	x.want(code == 303, "helper records the cash sale", code, b)
	code, _ = x.pay("owner", id, "confirm")
	x.want(code == 303 && x.orders()[0].Status == "paid", "owner records the cash sale", code)
	x.want(!x.inStock("lamp"), "item is gone for B")
}

func TestE03OnlinePickup(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture"})
	f := x.form("A", "lamp", "1")
	_, h := x.do("", "POST", "/order", f)
	x.want(has(h, "Pay now", "https://checkout.invalid/plink_1"), "Pay now after reserving")
	x.do("", "POST", "/order?paid=true", f)
	x.want(x.orders()[0].Status == "open", "not paid before Stripe reports it")
	x.want(x.stripe.Checkout("plink_1", false) == "pi_1", "buyer pays at the stand-in")
	_, h = x.do("", "POST", "/order", f)
	o := x.orders()[0]
	x.want(o.Status == "paid" && o.Payment == "pi_1" && has(h, "Paid") && !has(h, "Pay now"), "paid with payment id", o)
	x.want(x.stripe.Checkout("plink_1", false) == "Sold", "link is closed")
	code, _ := x.do("owner", "GET", "/staff", nil)
	x.want(code == 200, "staff page")
}

func TestE04Shipping(t *testing.T) {
	x := open(t, opt{catalog: strings.Replace(one, "{", `{"shipping_cents":700,`, 1), options: manual, stripe: "fixture"})
	_, h := x.do("", "GET", "/", nil)
	f := x.form("B", "lamp", "1")
	f.Set("delivery", "shipping")
	code, r := x.do("", "POST", "/order", f)
	x.want(code == 200 && has(h, "US shipping", "$7.00") && has(r, "$31.00", "plink_1"), "store offers shipping and includes the flat charge", code)
	x.want(!has(h, `name="address"`) && !has(r, "Side door", "PayPal") && x.orders()[0].Status == "open", "shipping asks for no address in shop and requires online payment")
	x.want(x.stripe.Checkout("plink_1", false) == "address mismatch" && x.stripe.Checkout("plink_1", true) == "pi_1", "the hosted payment page collects the address")
	_, r = x.do("", "POST", "/order", f)
	x.want(x.orders()[0].Status == "paid" && has(r, "Paid", "$31.00"), "order is paid at the quoted total")
	b, err := os.ReadFile(x.data + "/storefront.json")
	x.want(err == nil && !has(strings.ToLower(string(b)), "address"), "store holds no address")
}

func shopID(x *store) string {
	var s struct{ ShopID string }
	b, _ := os.ReadFile(x.data + "/storefront.json")
	json.Unmarshal(b, &s)
	return s.ShopID
}
func (x *store) refund(id string) (string, error) {
	return script([]string{"PAYMENT_SHOP=" + shopID(x)}, "", root+"/payment-options/payment-options.bsh", "refund", id, "2400", "1 × Desk lamp", "pickup", "pi_1")
}
func paid(t *testing.T, hold string) (*store, url.Values, string) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture", hold: hold})
	f := x.form("A", "lamp", "1")
	x.do("", "POST", "/order", f)
	if x.stripe.Checkout("plink_1", false) != "pi_1" {
		t.Fatal("checkout")
	}
	x.do("", "POST", "/order", f)
	return x, f, x.orders()[0].ID
}

func TestE05Refund(t *testing.T) {
	x, f, id := paid(t, "")
	os.Setenv("DECISION", "pending")
	out, _ := x.refund(id)
	_, n := x.stripe.Counts()
	x.want(has(out, `"pending"`) && n == 0, "no refund before approval", out)
	os.Setenv("DECISION", "allow")
	out, e := x.refund(id)
	x.refund(id)
	_, n = x.stripe.Counts()
	x.want(e == nil && has(out, "refunded") && n == 1, "one refund after approval, also when repeated", out, n)
	_, h := x.do("", "POST", "/order", f)
	x.want(has(h, "Refunded") && x.orders()[0].Status == "refunded", "order says refunded")
	x.want(!x.inStock("lamp"), "item stays off sale")
	c, b := x.do("owner", "DELETE", "/api/orders/"+id, nil)
	x.want(c == 200 && x.inStock("lamp"), "the owner can relist the refunded item", c, b)
}

func TestE06Race(t *testing.T) {
	for name, o := range map[string]opt{"no options": {catalog: one}, "with Stripe": {catalog: one, options: manual, stripe: "fixture"}} {
		t.Run(name, func(t *testing.T) {
			x := open(t, o)
			fs := []url.Values{x.form("A", "lamp", "1"), x.form("B", "lamp", "1")}
			codes, bodies := make([]int, 2), make([]string, 2)
			var wg sync.WaitGroup
			for i := range fs {
				wg.Add(1)
				go func() { defer wg.Done(); codes[i], bodies[i] = x.do("", "POST", "/order", fs[i]) }()
			}
			wg.Wait()
			lost := 0
			if codes[0] == 200 {
				lost = 1
			}
			x.want((codes[0] == 200) != (codes[1] == 200) && len(x.orders()) == 1, "exactly one succeeds", codes)
			m := strings.ToLower(bodies[lost])
			x.want(codes[lost] == 409 && has(m, "was just taken"), "the other is told it was just taken", strings.TrimSpace(bodies[lost]))
		})
	}
}

func TestE07LeftUnpaid(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture"})
	x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	x.stripe.Open("plink_1")
	x.want(!x.inStock("lamp"), "held")
	c, b := x.pay("owner", x.orders()[0].ID, "cancel")
	x.want(c == 303 && x.orders()[0].Status == "cancelled" && x.inStock("lamp"), "cancelled and back on sale", c, b)
	x.want(x.stripe.Checkout("plink_1", false) == "Sold", "link closed")
}

func TestE08Timeouts(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture"})
	x.stripe.Lock()
	x.stripe.Timeout = "/v1/payment_links"
	x.stripe.Unlock()
	f := x.form("A", "lamp", "1")
	_, h := x.do("", "POST", "/order", f)
	x.want(!has(h, "Pay now"), "no link shown after a timeout")
	_, h = x.do("", "POST", "/order", f)
	n, _ := x.stripe.Counts()
	x.want(n == 1 && has(h, "plink_1"), "one link after the retry", n)
	x.stripe.Checkout("plink_1", false)
	x.stripe.Lock()
	x.stripe.Duplicate = true
	x.stripe.Timeout = "/v1/refunds"
	x.stripe.Unlock()
	x.do("", "POST", "/order", f)
	x.want(x.orders()[0].Status == "paid", "a doubled answer counts once", x.orders())
	id := x.orders()[0].ID
	_, e := x.refund(id)
	out, e2 := x.refund(id)
	_, n = x.stripe.Counts()
	x.want(e != nil && e2 == nil && has(out, "refunded") && n == 1, "one refund after a timeout and a retry", out, n)
}

func TestE08SecondPayment(t *testing.T) {
	x, f, _ := paid(t, "4s")
	x.stripe.Lock()
	x.stripe.Second = true
	x.stripe.Unlock()
	time.Sleep(6 * time.Second)
	_, s := x.do("owner", "GET", "/staff", nil)
	_, today := x.do("owner", "GET", "/today.json", nil)
	x.want(has(today, "second payment needs review"), "Today alerts the owner before any order lookup", today)
	x.want(has(s, "second payment"), "the shop finds a second payment by itself")
	x.do("", "POST", "/order", f)
	_, s = x.do("owner", "GET", "/staff", nil)
	x.want(has(s, "second payment"), "it is shown on Staff after a check")
	_, today = x.do("owner", "GET", "/today.json", nil)
	x.want(has(today, "second payment needs review"), "Today tells the owner", today)
}

func TestE09Refusals(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture"})
	f := x.form("A", "lamp", "1")
	x.do("", "POST", "/order", f)
	id := x.orders()[0].ID
	before, _ := os.ReadFile(x.data + "/storefront.json")
	for _, p := range []string{"/api/orders", "/staff", "/staff/api/records"} {
		c, b := x.do("", "GET", p, nil)
		x.want(c >= 400 && !has(b, "A@example.test"), "stranger cannot read "+p, c)
	}
	_, h := x.do("", "POST", "/order", url.Values{"reservation": {strings.Repeat("b", 64)}, "refresh": {"1"}})
	x.want(!has(h, "plink_1"), "guessed reservation shows no link")
	_, h = x.do("", "POST", "/order", url.Values{"reservation": {id}, "refresh": {"1"}})
	x.want(!has(h, "plink_1"), "order id does not open the payment page")
	c, h := x.do("", "POST", "/api/orders", url.Values{"id": {id}, "name": {"S"}, "contact": {"s"}, "qty_lamp": {"1"}, "max_cents": {"2400"}})
	x.want(c >= 400 && !has(h, "plink_1"), "order id does not replay through the API", c)
	c, _ = x.do("", "POST", "/staff/orders/payment", url.Values{"id": {id}, "action": {"confirm"}})
	x.want(c >= 400, "stranger cannot confirm a payment", c)
	c, _ = x.do("", "DELETE", "/api/orders/"+id, nil)
	x.want(c >= 400, "stranger cannot cancel", c)
	x.do("", "POST", "/order?paid=true&payment_status=paid&redirect_status=succeeded", f)
	x.want(x.orders()[0].Status == "open", "forged paid return changes nothing")
	_, pub := x.do("", "GET", "/catalog.json", nil)
	x.want(!has(pub, "checkout.invalid"), "no link in the public document")
	after, _ := os.ReadFile(x.data + "/storefront.json")
	x.want(bytes.Equal(before, after), "stored orders did not change")
}

func TestE10NoStripe(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual})
	_, h := x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	x.want(has(h, "Cash", "&lt;b&gt;memo&lt;/b&gt;", "@shop&lt;script&gt;", `href="https://example.invalid/pay"`, `href="https://example.invalid/square"`) && !has(h, "Pay now"), "pasted details show as text")
	x.want(x.stripe.Reads+x.stripe.Writes == 0, "Stripe is never called")
	c, _ := x.pay("owner", x.orders()[0].ID, "confirm")
	x.want(c == 303 && x.orders()[0].Status == "paid", "the store sells", c)
}

func sheet(t *testing.T, recipe, place string, draft map[string]any) (string, string, error) {
	d := t.TempDir()
	b, _ := json.Marshal(draft)
	os.WriteFile(d+"/draft.json", b, 0600)
	p := new(bytes.Buffer)
	png.Encode(p, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	os.WriteFile(d+"/a.png", p.Bytes(), 0600)
	s, _ := filepath.Abs(root + "/posting/posting.bsh")
	out, e := script([]string{"POSTING_OWNER=true"}, "", s, "sheet", recipe, place, d+"/draft.json", d+"/page")
	h, _ := os.ReadFile(d + "/page/sheet.html")
	return string(h), out, e
}
func draft(text string) map[string]any {
	return map[string]any{"title": "Desk lamp", "price": "$24", "text": text, "link": "https://example.org/items/lamp", "photos": []string{"a.png"}}
}

func TestE13Sheets(t *testing.T) {
	x := &store{T: t}
	long := strings.Repeat("Good lamp. ", 600)
	for _, c := range [][2]string{{"recipes/marketplace.json", "item"}, {"recipes/nextdoor.json", "item"}, {"recipes/nextdoor.json", "event"}} {
		h, out, e := sheet(t, c[0], c[1], draft(long))
		x.want(e == nil && has(h, "https://example.org/items/lamp", "Desk lamp"), "sheet "+c[0]+" "+c[1]+" links to the store", out)
		if c[1] == "event" {
			m := regexp.MustCompile(`Good lamp\.`).FindAllString(h, -1)
			x.want(len(m) > 0 && len(m) < 600, "text is cut to Nextdoor's limit", len(m))
		}
	}
	for _, bad := range []string{"12 Oak Street", "Call 555-123-4567", "a@example.org"} {
		_, _, e := sheet(t, "recipes/marketplace.json", "item", draft(bad))
		x.want(e != nil, "refuses "+bad)
	}
	_, out, e := sheet(t, "recipes/marketplace.json", "sale", draft("All"))
	x.want(e == nil, "a Facebook sheet for the whole sale", out)
	d := saleSource(t)
	for _, platform := range []string{"facebook", "nextdoor"} {
		for _, kind := range []string{"item", "sale"} {
			folder := filepath.Join(t.TempDir(), "sheet")
			cmd := exec.Command("sh", "../sheet.sh", d, platform, kind, "lamp", "https://example.org/sale", folder)
			cmd.Env = append(os.Environ(), "POSTING_OWNER=true")
			out, err := cmd.CombinedOutput()
			page, readErr := os.ReadFile(filepath.Join(folder, "sheet.html"))
			x.want(err == nil && readErr == nil && has(string(page), "Desk lamp", "$24.00", "https://example.org/sale") && !has(string(page), "pickup spot"), "sheet fills from catalog", out, err)
			if kind == "sale" {
				x.want(has(string(page), "Garage sale", "Blue vase", "Set of books"), "whole sale includes all items")
			}
			_, err = os.Stat(filepath.Join(folder, "photo-1.png"))
			x.want(err == nil, "sheet includes a clean photo")
		}
	}
}

func TestSheetUsesAvailableStock(t *testing.T) {
	runnerPath := os.Getenv("PATH")
	d := saleSource(t)
	path := filepath.Join(d, "cmd/server/catalog.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.Replace(b, []byte(`"stock":1, "photo":"lamp.png"`), []byte(`"stock":0, "photo":"lamp.png"`), 1)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	x := open(t, opt{source: d})
	x.do("", "POST", "/order", x.form("A", "vase", "1"))
	t.Setenv("STOREFRONT_URL", x.base)
	t.Setenv("POSTING_OWNER", "true")
	makeSheet := func(kind, id, output string) ([]byte, error) {
		cmd := exec.Command("sh", "../sheet.sh", d, "facebook", kind, id, "https://example.org/sale", output)
		cmd.Env = append(os.Environ(), "PATH="+runnerPath)
		return cmd.CombinedOutput()
	}
	folder := filepath.Join(t.TempDir(), "sheet")
	if out, err := makeSheet("sale", "-", folder); err != nil {
		t.Fatalf("sale sheet: %v %s", err, out)
	}
	page, err := os.ReadFile(filepath.Join(folder, "sheet.html"))
	if err != nil || !has(string(page), "Set of books") || has(string(page), "Desk lamp") || has(string(page), "Blue vase") {
		t.Fatalf("sale sheet should only include available books: %v", err)
	}
	for _, id := range []string{"lamp", "vase"} {
		if out, err := makeSheet("item", id, filepath.Join(t.TempDir(), "sheet")); err == nil || !has(string(out), "in stock") {
			t.Fatalf("unavailable item %s: %v %s", id, err, out)
		}
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("fixture checkout: %v %s", err, out)
	}
	if out, err := makeSheet("sale", "-", filepath.Join(repo, "sheet")); err == nil || !has(string(out), "git-ignored") {
		t.Fatalf("unignored output: %v %s", err, out)
	}
}

func TestW1RefusedRefundRetry(t *testing.T) {
	x, _, id := paid(t, "")
	x.stripe.Lock()
	x.stripe.Refuse = "/v1/refunds"
	x.stripe.Unlock()
	out, e := x.refund(id)
	x.want(e != nil && has(out, "Stripe HTTP 400"), "the refusal is reported", out)
	x.stripe.Lock()
	x.stripe.Refuse = ""
	x.stripe.Unlock()
	out, e = x.refund(id)
	_, n := x.stripe.Counts()
	x.want(e == nil && n == 1, "a refund can be repeated after a definite refusal", out, n)
}
func TestUnknownRefundIsHeld(t *testing.T) {
	x, _, id := paid(t, "")
	x.stripe.Lock()
	x.stripe.Refuse = "/v1/refunds"
	x.stripe.RefusalCode = http.StatusConflict
	x.stripe.Unlock()
	_, err := x.refund(id)
	x.want(err != nil, "initial refund result is uncertain")

	x.stripe.Lock()
	x.stripe.Refuse = ""
	x.stripe.Unlock()
	out, err := x.refund(id)
	_, count := x.stripe.Counts()
	x.want(err != nil && has(out, "unknown result") && count == 0, "an unresolved result blocks another refund", out, count)
	code, out := x.pay("owner", id, "check")
	x.want(code == 409 && has(out, "uncertain"), "a lookup with no matching refund still reports uncertainty", code, out)
}

func TestW2SwappedKeyCash(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture"})
	x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	x.stripe.Lock()
	x.stripe.HideLinks = true
	x.stripe.Unlock()
	c, b := x.pay("owner", x.orders()[0].ID, "confirm")
	x.want(c == 303 && x.orders()[0].Status == "paid", "cash can be recorded when the key belongs to another account", c, strings.TrimSpace(b))
	id := x.orders()[0].ID
	x.pay("owner", id, "check")
	_, page := x.do("owner", "GET", "/staff", nil)
	c, b = x.do("owner", "POST", "/staff/orders/close", url.Values{"id": {id}, "token": {field(page, "token")}})
	x.want(c == 303 && x.orders()[0].Status == "closed", "cash order can be closed with the swapped key", c, b)
}

func TestReturnedSecondPaymentAllowsPickup(t *testing.T) {
	x := open(t, opt{catalog: one, options: manual, stripe: "fixture"})
	x.do("", "POST", "/order", x.form("A", "lamp", "1"))
	id := x.orders()[0].ID
	x.stripe.Checkout("plink_1", false)
	x.pay("owner", id, "confirm")
	x.pay("owner", id, "check")
	_, today := x.do("owner", "GET", "/today.json", nil)
	x.want(has(today, "second payment"), "second payment is reported")
	out, err := x.refund(id)
	x.want(err == nil && has(out, "refunded"), "extra payment is returned", out)
	x.pay("owner", id, "check")
	_, today = x.do("owner", "GET", "/today.json", nil)
	x.want(!has(today, "second payment"), "resolved notice disappears", today)
	_, page := x.do("owner", "GET", "/staff", nil)
	c, b := x.do("owner", "POST", "/staff/orders/close", url.Values{"id": {id}, "token": {field(page, "token")}})
	x.want(c == 303, "cash order can be picked up after the refund", c, b)
}
func TestW3PhoneCheck(t *testing.T) {
	x := &store{T: t}
	for _, s := range []string{"555-123-4567", "555–123–4567", "555—123—4567", "555‑123‑4567", "555·123·4567", "555−123−4567", "555‒123‒4567", "555_123_4567"} {
		_, _, e := sheet(t, "recipes/marketplace.json", "item", draft("Call "+s))
		x.want(e != nil, "phone number is refused: "+s)
	}
	for _, s := range []string{"27.12.2026", "12/27/2026", "2026-12-27"} {
		_, out, e := sheet(t, "recipes/marketplace.json", "item", draft("Pickup on "+s))
		x.want(e == nil, "date is accepted: "+s, out)
	}
	for _, link := range []string{"https://wa.me/15551234567", "https://example.org/call/5551234567"} {
		d := draft("Good")
		d["link"] = link
		_, _, err := sheet(t, "recipes/marketplace.json", "item", d)
		x.want(err != nil, "phone link is refused: "+link)
	}
	for _, l := range []string{"https://www.facebook.com/marketplace/item/123456789012345", "https://example.org/items/12345678"} {
		d := draft("Good")
		d["link"] = l
		_, out, e := sheet(t, "recipes/marketplace.json", "item", d)
		x.want(e == nil, "link is accepted: "+l, out)
	}
}
