// A stand-in with scripted answers goes from "I want to sell some things"
// (TALK.md) to a reserved item, using only the selling-guide skill-script
// and the examples it reuses (garage-sale, posting, storefront). No Stripe:
// the stand-in chooses cash, same as the skill-script's own simple default.
package sellingguide

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const root = ".."

// safeEnv isolates every subprocess call from the real host: its own
// BASHY_HOME (never the owner's real app registry or console) and an
// OUTPOST_BIN stub that always refuses, so a `link`/`close` call that
// reaches examples/garage-sale's publish-outpost/unpublish-outpost never
// touches the real outpost CLI or a real paired account.
//
// bashy's fleet registry (what `bashy app add`/`app show` read and write,
// e.g. for the "garage-sale" app `open` registers) resolves its store root
// via $BASHY_FLEET_DIR, falling back to $HOME/.config/bashy — independently
// of $BASHY_HOME. Setting only BASHY_HOME therefore still left a
// `TestLinkDoesNotConfirmWithoutPublicURL` app record under the real HOME's
// configuration directory, visible to later runs. safeEnv now also pins
// BASHY_FLEET_DIR to an isolated directory (not plain HOME, which would
// also redirect `bashy go build`'s module cache into a *testing.T.TempDir()
// that cannot be cleaned up afterward: Go marks module-cache files
// read-only). The same isolated directories are reused for every script()
// call within one test (cached by *testing.T) rather than a fresh one per
// call, so a record one call in a test registers stays visible to the next
// call in that same test.
var (
	safeEnvMu    sync.Mutex
	safeEnvCache = map[*testing.T][]string{}
)

func safeEnv(t *testing.T) []string {
	t.Helper()
	safeEnvMu.Lock()
	defer safeEnvMu.Unlock()
	if env, ok := safeEnvCache[t]; ok {
		return env
	}
	home := t.TempDir()
	stub := filepath.Join(t.TempDir(), "outpost")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"BASHY_HOME=" + home,
		"BASHY_FLEET_DIR=" + filepath.Join(home, "fleet-config"),
		"BASHY_APPS_DIR=" + filepath.Join(home, "fleet-config", "apps"),
		"BASHY_APPS_PATH=",
		"OUTPOST_BIN=" + stub,
	}
	safeEnvCache[t] = env
	t.Cleanup(func() {
		safeEnvMu.Lock()
		delete(safeEnvCache, t)
		safeEnvMu.Unlock()
	})
	return env
}

func script(t *testing.T, env []string, stdin string, args ...string) (string, error) {
	t.Helper()
	path, err := filepath.Abs("selling-guide.bsh")
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command("bashy", append([]string{"--bashsharp", path}, args...)...)
	c.Env = append(append(os.Environ(), safeEnv(t)...), env...)
	c.Stdin = strings.NewReader(stdin)
	b, err := c.CombinedOutput()
	return string(b), err
}

func localAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func has(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

func TestStandInGoesFromTalkToReservedItem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")

	// "I want to sell some things." The assistant asks its seven short
	// questions; here each is a scripted verb call standing in for the
	// person's answer.
	if out, err := script(t, nil, "", "init", dir, "Oak Street Sale"); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "item", "set", dir, "lamp", "Desk lamp", "2400", "Used, working"); err != nil {
		t.Fatalf("item set lamp: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "item", "set", dir, "vase", "Blue vase", "1000", "Good"); err != nil {
		t.Fatalf("item set vase: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "pickup", dir, "My porch", `{"Saturday":"09:00-13:00"}`); err != nil {
		t.Fatalf("pickup: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "payment", dir, `[{"kind":"cash","label":"Cash","text":"Pay at pickup"}]`); err != nil {
		t.Fatalf("payment: %v %s", err, out)
	}

	// Before the store is shown, status reflects every answered question —
	// and a second read (a "new session") sees the same thing, unasked again.
	for i := 0; i < 2; i++ {
		out, err := script(t, nil, "", "status", dir, "--json")
		if err != nil || !has(out, `"items":2`, `"pickup_place":"My porch"`, `"payment_options":1`, `"app":""`, `"closed":false`) {
			t.Fatalf("status (read %d): %v %s", i, err, out)
		}
	}

	// The person "sees the store": start the shop directly (bypassing the
	// bashy app registry and its console, same as examples/garage-sale/e2e)
	// on a disposable loopback port, never the host's real console port.
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("bashy", "go", "build", "-o", bin, "./cmd/server")
	build.Dir = filepath.Join(root, "storefront")
	build.Env = append(os.Environ(), "GOWORK=off")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build storefront: %v %s", err, b)
	}
	addr := localAddress(t)
	srv := exec.Command(bin, "-data", t.TempDir(), "-addr", addr, "-dir", dir)
	srv.Env = append(os.Environ(), "STOREFRONT_STAFF_PASSCODE=fixture")
	srv.Stderr = os.Stderr
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Process.Kill(); srv.Wait() })
	base := "http://" + addr
	up := false
	for range 300 {
		if r, err := http.Get(base); err == nil {
			r.Body.Close()
			up = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !up {
		t.Fatal("shop did not start")
	}

	get := func(path string) string {
		r, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	page := get("/")
	if !has(page, "Oak Street Sale", "Desk lamp", "$24.00", "Blue vase", "$10.00") {
		t.Fatalf("the stand-in sees both items at their chosen prices: %s", page)
	}
	reservation := ""
	if m := regexp.MustCompile(`name="reservation" value="([a-f0-9]{64})"`).FindStringSubmatch(page); m != nil {
		reservation = m[1]
	}

	// "I'll take it": reserve the lamp as an anonymous buyer with no
	// account, exactly the headers a public visitor really sends.
	form := url.Values{"name": {"A"}, "contact": {"a@example.test"}, "qty_lamp": {"1"}}
	if reservation != "" {
		form.Set("reservation", reservation)
	}
	r, err := http.Post(base+"/order", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	receiptBytes, _ := io.ReadAll(r.Body)
	receipt := string(receiptBytes)
	r.Body.Close()
	if !has(receipt, `class="number"`, "$24.00", "My porch", "09:00-13:00", "Pay at pickup") {
		t.Fatalf("buyer sees a pickup number, the price, the place, the hours and cash: %s", receipt)
	}

	// Each morning, a reserved-item check changes nothing.
	if out, err := script(t, []string{"STOREFRONT_URL=" + base, "STOREFRONT_STAFF_PASSCODE=fixture"}, "", "today"); err != nil || !has(out, "1 item reserved and waiting") {
		t.Fatalf("today: %v %s", err, out)
	}

	// Prepare (never post) a Nextdoor sheet for the whole sale.
	sheetDir := filepath.Join(t.TempDir(), "sheet")
	if out, err := script(t, []string{"STOREFRONT_URL=" + base, "STOREFRONT_STAFF_PASSCODE=fixture"}, "YES\n",
		"post", dir, "nextdoor", "sale", "-", "https://example.org/sale", sheetDir); err != nil {
		t.Fatalf("post: %v %s", err, out)
	}
	// The lamp is already reserved, so the whole-sale sheet lists only the
	// still-available vase (examples/garage-sale's own stock filter).
	sheetHTML, err2 := os.ReadFile(filepath.Join(sheetDir, "sheet.html"))
	if err2 != nil || !has(string(sheetHTML), "Blue vase") || has(string(sheetHTML), "Desk lamp") {
		t.Fatalf("sheet describes only the still-available items: %v %s", err2, sheetHTML)
	}

	// Close out: nothing is marked picked up on Staff yet, so both items
	// still show as left over and nothing as earned; one order is open.
	// This shop was never opened/linked as a bashy app, so unpublish-outpost
	// only needs `outpost apps rm` to succeed; give it a stub that does,
	// since this test is not about publish/unpublish failure.
	if out, err := script(t, []string{"STOREFRONT_URL=" + base, "STOREFRONT_STAFF_PASSCODE=fixture", "OUTPOST_BIN=" + okOutpostStub(t)}, "YES\n", "close", dir); err != nil ||
		!has(out, "Sold: nothing yet.", "Left over: Desk lamp, Blue vase.", "Earned: $0.00", "Not yet picked up on Staff: 1 order(s).") {
		t.Fatalf("close: %v %s", err, out)
	}
}

// okOutpostStub is an OUTPOST_BIN stand-in that always succeeds with no
// output, for tests whose point is not a publish/unpublish outcome.
func okOutpostStub(t *testing.T) string {
	t.Helper()
	stub := filepath.Join(t.TempDir(), "outpost")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return stub
}

func TestContractorDraftsTextOnlyAndNeedsNoYes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir, "Saturday Garage Sale"); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	// No "YES" on stdin: a draft changes nothing, so it needs no gate.
	out, err := script(t, nil, "", "contractor", dir)
	if err != nil || !has(out, `Saturday Garage Sale`, "Done means:", "Price:", "draft") {
		t.Fatalf("contractor: %v %s", err, out)
	}
	if out2, err2 := script(t, nil, "", "status", dir, "--json"); err2 != nil || !has(out2, `"closed":false`) {
		t.Fatalf("contractor must change nothing: %v %s", err2, out2)
	}
}

func TestCloseFailsVisiblyWhenOrdersCannotBeRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir, "Oak Street Sale"); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "item", "set", dir, "lamp", "Desk lamp", "2400"); err != nil {
		t.Fatalf("item set: %v %s", err, out)
	}

	// Nothing listens at this address: storefront.bsh's "orders" call fails.
	dead := localAddress(t)
	out, err := script(t, []string{"STOREFRONT_URL=http://" + dead}, "YES\n", "close", dir)
	if err == nil {
		t.Fatalf("close must fail visibly when orders cannot be read: %s", out)
	}
	if !has(out, "Could not read orders") {
		t.Fatalf("close must say why it failed: %s", out)
	}
	for _, phrase := range []string{"Sold:", "Left over:", "Earned:", "Closed."} {
		if strings.Contains(out, phrase) {
			t.Fatalf("close must not report sales or claim to have closed when orders could not be read (found %q): %s", phrase, out)
		}
	}

	// Nothing was marked closed.
	if out2, err2 := script(t, nil, "", "status", dir, "--json"); err2 != nil || !has(out2, `"closed":false`) {
		t.Fatalf("a failed close must not mark the sale closed: %v %s", err2, out2)
	}
}

// startBareStorefront builds and starts the real storefront server for dir
// on a loopback port, so a `close` in the same test can genuinely read
// orders (there are none) while something else about closing fails.
func startBareStorefront(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("bashy", "go", "build", "-o", bin, "./cmd/server")
	build.Dir = filepath.Join(root, "storefront")
	build.Env = append(os.Environ(), "GOWORK=off")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build storefront: %v %s", err, b)
	}
	addr := localAddress(t)
	srv := exec.Command(bin, "-data", t.TempDir(), "-addr", addr, "-dir", dir)
	srv.Env = append(os.Environ(), "STOREFRONT_STAFF_PASSCODE=fixture")
	srv.Stderr = os.Stderr
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Process.Kill(); srv.Wait() })
	base := "http://" + addr
	for range 300 {
		if r, err := http.Get(base); err == nil {
			r.Body.Close()
			return base
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("shop did not start")
	return ""
}

func TestCloseFailsVisiblyWhenUnpublishFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir, "Oak Street Sale"); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "item", "set", dir, "lamp", "Desk lamp", "2400"); err != nil {
		t.Fatalf("item set: %v %s", err, out)
	}
	base := startBareStorefront(t, dir)

	// Orders can be read (the shop answers, with none yet), but the
	// default safeEnv OUTPOST_BIN stub always refuses, so
	// unpublish-outpost's own `outpost apps rm` fails.
	out, err := script(t, []string{"STOREFRONT_URL=" + base, "STOREFRONT_STAFF_PASSCODE=fixture"}, "YES\n", "close", dir)
	if err == nil {
		t.Fatalf("close must fail visibly when unpublish fails: %s", out)
	}
	if !has(out, "Could not unpublish the shop") {
		t.Fatalf("close must say why it failed: %s", out)
	}
	if has(out, "Closed.") {
		t.Fatalf("close must not claim to have closed when unpublish failed: %s", out)
	}

	// Nothing was marked closed.
	if out2, err2 := script(t, nil, "", "status", dir, "--json"); err2 != nil || !has(out2, `"closed":false`) {
		t.Fatalf("a failed close must not mark the sale closed: %v %s", err2, out2)
	}
}

func TestCloseFailsVisiblyWhenCatalogCannotBeRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir, "Oak Street Sale"); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "item", "set", dir, "lamp", "Desk lamp", "2400"); err != nil {
		t.Fatalf("item set: %v %s", err, out)
	}
	base := startBareStorefront(t, dir)

	// Orders can be read (the shop answers, with none yet), but the
	// catalog file itself is unreadable by the time close tries to
	// summarize it into sold/left-over/earned.
	catalog := filepath.Join(dir, "cmd", "server", "catalog.json")
	if err := os.Chmod(catalog, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(catalog, 0644) })

	out, err := script(t, []string{"STOREFRONT_URL=" + base, "STOREFRONT_STAFF_PASSCODE=fixture", "OUTPOST_BIN=" + okOutpostStub(t)}, "YES\n", "close", dir)
	if err == nil {
		t.Fatalf("close must fail visibly when the catalog cannot be read: %s", out)
	}
	if !has(out, "Could not read the catalog") {
		t.Fatalf("close must say why it failed: %s", out)
	}
	for _, phrase := range []string{"Sold:", "Left over:", "Earned:", "Closed."} {
		if strings.Contains(out, phrase) {
			t.Fatalf("close must not report sales or claim to have closed when the catalog could not be read (found %q): %s", phrase, out)
		}
	}

	// Restore read access before checking status: that read must still
	// succeed and show the sale was never marked closed.
	if err := os.Chmod(catalog, 0644); err != nil {
		t.Fatal(err)
	}
	if out2, err2 := script(t, nil, "", "status", dir, "--json"); err2 != nil || !has(out2, `"closed":false`) {
		t.Fatalf("a failed close must not mark the sale closed: %v %s", err2, out2)
	}
}

// unpairedOutpostStub stands in for an outpost CLI whose computer is
// registered (publishing succeeds) but not paired to any account (its
// status has no cloudbox/agent), as examples/garage-sale's publish-outpost
// reports with a plain "no public address yet" message and exit 0.
func unpairedOutpostStub(t *testing.T) string {
	t.Helper()
	stub := filepath.Join(t.TempDir(), "outpost")
	body := "#!/bin/sh\ncase \"$1\" in\nstatus) printf '{}';; *) ;; esac\nexit 0\n"
	if err := os.WriteFile(stub, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	return stub
}

func TestLinkDoesNotConfirmWithoutPublicURL(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "YES\n", "open", dir); err != nil {
		t.Fatalf("open: %v %s", err, out)
	}

	out, err := script(t, []string{"OUTPOST_BIN=" + unpairedOutpostStub(t)}, "YES\n", "link", dir)
	if err != nil {
		t.Fatalf("link should still succeed with a friendly message when unpaired: %v %s", err, out)
	}
	if !has(out, "no public address yet") {
		t.Fatalf("link should explain that the shop has no public address yet: %s", out)
	}

	// Not confirmed: there was no public URL to show.
	if out2, err2 := script(t, nil, "", "status", dir, "--json"); err2 != nil || !has(out2, `"link_confirmed":false`) {
		t.Fatalf("link must not mark link_confirmed without a public URL: %v %s", err2, out2)
	}
}

func TestConfirmationGatesRefuseWithoutYes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	for _, args := range [][]string{
		{"open", dir},
		{"link", dir},
		{"post", dir, "facebook", "sale", "-", "https://example.org/sale", filepath.Join(t.TempDir(), "s")},
		{"close", dir},
	} {
		if out, err := script(t, nil, "", args...); err == nil || !has(out, "needs a line reading exactly YES") {
			t.Fatalf("%v should refuse without YES: %v %s", args, err, out)
		}
	}
}

func TestAppRegistryIgnoresInheritedOverride(t *testing.T) {
	foreign := t.TempDir()
	t.Setenv("BASHY_APPS_DIR", foreign)
	t.Setenv("BASHY_APPS_PATH", foreign)
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "YES\n", "open", dir); err != nil {
		t.Fatalf("open: %v %s", err, out)
	}
	entries, err := os.ReadDir(foreign)
	if err != nil || len(entries) != 0 {
		t.Fatalf("inherited app directory was modified: %v %v", entries, err)
	}
}

func TestPreviewShowsItemCorrection(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	if out, err := script(t, nil, "", "init", dir); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	if out, err := script(t, nil, "", "item", "set", dir, "vase", "Blue vase", "800"); err != nil {
		t.Fatalf("item: %v %s", err, out)
	}
	out, err := script(t, []string{"TMPDIR=" + t.TempDir()}, "", "preview", dir)
	if err != nil {
		t.Fatalf("preview: %v %s", err, out)
	}
	link := regexp.MustCompile(`http://127\.0\.0\.1:[0-9]+/`).FindString(out)
	match := regexp.MustCompile(`Preview process ([0-9]+)`).FindStringSubmatch(out)
	if link == "" || len(match) != 2 {
		t.Fatalf("missing link or process: %s", out)
	}
	pid, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if p, e := os.FindProcess(pid); e == nil {
			_ = p.Kill()
		}
	})
	read := func() string {
		r, e := http.Get(link)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, e := io.ReadAll(r.Body)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	if page := read(); !has(page, "Blue vase", "$8.00") {
		t.Fatal("initial preview missing item")
	}
	if out, err := script(t, nil, "", "item", "set", dir, "vase", "Blue vase", "1000"); err != nil {
		t.Fatalf("correction: %v %s", err, out)
	}
	if page := read(); !has(page, "Blue vase", "$10.00") {
		t.Fatal("preview did not show correction")
	}
}

func TestItemUpdatesPreserveDetailsAndPhotoNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sale")
	run := func(args ...string) {
		t.Helper()
		if out, err := script(t, nil, "", args...); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	run("init", dir)
	a, b := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(a, "image.jpg"), []byte("first"), 0600)
	os.WriteFile(filepath.Join(b, "image.jpg"), []byte("second"), 0600)
	run("item", "set", dir, "one", "First", "100", "Good", filepath.Join(a, "image.jpg"))
	run("item", "set", dir, "two", "Second", "200", "Fine", filepath.Join(b, "image.jpg"))
	path := filepath.Join(dir, "cmd/server/catalog.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]interface{}
	if err = json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	items := catalog["items"].([]interface{})
	items[0].(map[string]interface{})["stock"] = float64(2)
	data, _ = json.Marshal(catalog)
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	run("item", "set", dir, "one", "First", "150")
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	items = catalog["items"].([]interface{})
	first := items[0].(map[string]interface{})
	second := items[1].(map[string]interface{})
	if first["id"] != "one" || first["price_cents"] != float64(150) || first["condition"] != "Good" || first["stock"] != float64(2) || first["photo"] != "one.jpg" || second["photo"] != "two.jpg" {
		t.Fatalf("items changed unexpectedly: %s", data)
	}
	for name, want := range map[string]string{"one.jpg": "first", "two.jpg": "second"} {
		got, err := os.ReadFile(filepath.Join(dir, "cmd/server/photos", name))
		if err != nil || string(got) != want {
			t.Fatalf("photo %s: %q %v", name, got, err)
		}
	}
}
