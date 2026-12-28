package paypal

// Sprint 926 S3: paid-work contract A-09. A loopback fake of the PayPal
// Payouts API and a fake `bashy approve` stand in for the site and
// the owner; no real account, no real money.

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	buildBin  string
	buildErr  error
)

func here(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

// bashyBin builds the product binary once (the script's own interpreter).
func bashyBin(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake approve script")
	}
	if bin := os.Getenv("BASHY_TEST_BIN"); bin != "" {
		return bin
	}
	buildOnce.Do(func() {
		d, err := os.MkdirTemp("", "s926-paypal-*")
		if err != nil {
			buildErr = err
			return
		}
		buildBin = filepath.Join(d, "bashy")
		root := filepath.Dir(filepath.Dir(here(t)))
		c := exec.Command("go", "build", "-o", buildBin, "./cmd/bashy")
		c.Dir = root
		if w := filepath.Join(filepath.Dir(root), "go.work"); fileExists(w) {
			c.Env = append(os.Environ(), "GOWORK="+w)
		}
		if out, err := c.CombinedOutput(); err != nil {
			buildErr = &buildError{err, string(out)}
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return buildBin
}

type buildError struct {
	err error
	out string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }

// goEnv keeps the build caches of the caller, so the script's Go fence does
// not rebuild from nothing under the test's fresh HOME.
func goEnv(t *testing.T) []string {
	t.Helper()
	var env []string
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOTOOLCHAIN", "GOFLAGS"} {
		if v, err := exec.Command("go", "env", k).Output(); err == nil {
			env = append(env, k+"="+strings.TrimSpace(string(v)))
		}
	}
	return env
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// fakeApprove answers `approve show key:K --json` from $FAKE_APPROVE/K.json
// and `approve request` by writing a pending view there. Every call is logged.
const fakeApprove = `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_APPROVE/log"
[ "$1" = approve ] || exit 40
case "$2" in
  show) k=${3#key:}; [ -f "$FAKE_APPROVE/$k.json" ] || exit 1; cat "$FAKE_APPROVE/$k.json" ;;
  request)
    shift 2; title= key= ref=
    while [ $# -gt 0 ]; do case $1 in --title) title=$2; shift 2;; --key) key=$2; shift 2;; --ref) ref=$2; shift 2;; *) shift;; esac; done
    printf '{"source":"needs","state":"pending","need":{"key":"%s","kind":"decision","title":"%s","refs":["%s"],"risk":["money"]}}\n' "$key" "$title" "$ref" > "$FAKE_APPROVE/$key.json"
    echo '{}' ;;
  *) exit 41 ;;
esac
`

type fakePayPal struct {
	mu         sync.Mutex
	payouts    []string
	batches    map[string]bool
	disconnect bool
}

func (f *fakePayPal) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/v1/oauth2/token":
		if id, secret, ok := r.BasicAuth(); !ok || id != "owner-app" || secret != "owner-secret" {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{"access_token":"A21-short","token_type":"Bearer","expires_in":32400}`)
	case r.Header.Get("Authorization") != "Bearer A21-short":
		http.Error(w, `{"name":"AUTHENTICATION_FAILURE"}`, http.StatusUnauthorized)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/payments/payouts":
		body, _ := io.ReadAll(r.Body)
		var p struct {
			Header struct {
				ID string `json:"sender_batch_id"`
			} `json:"sender_batch_header"`
		}
		json.Unmarshal(body, &p)
		if p.Header.ID == "" || f.batches[p.Header.ID] {
			// Model PayPal’s duplicate check during its retention window.
			http.Error(w, `{"name":"USER_BUSINESS_ERROR","details":[{"issue":"DUPLICATE_SENDER_BATCH_ID"}]}`, http.StatusBadRequest)
			return
		}
		f.batches[p.Header.ID] = true
		f.payouts = append(f.payouts, string(body))
		if f.disconnect {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"batch_header":{"payout_batch_id":"BATCH-1","batch_status":"PENDING","sender_batch_header":{"sender_batch_id":"`+p.Header.ID+`"}}}`)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/payments/payouts/BATCH-1":
		io.WriteString(w, `{"batch_header":{"payout_batch_id":"BATCH-1","batch_status":"SUCCESS"}}`)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakePayPal) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.payouts)
}

type rig struct {
	t      *testing.T
	site   *fakePayPal
	srv    *httptest.Server
	home   string
	appr   string
	api    string // PAYPAL_API; the fake when empty
	door   string
	noTok  bool
	badTok bool
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, site: &fakePayPal{batches: map[string]bool{}}, home: t.TempDir(), appr: t.TempDir()}
	r.srv = httptest.NewServer(http.HandlerFunc(r.site.handler))
	t.Cleanup(r.srv.Close)
	r.door = filepath.Join(t.TempDir(), "fake-bashy")
	if err := os.WriteFile(r.door, []byte(fakeApprove), 0o755); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) run(args ...string) (map[string]any, string, int) {
	r.t.Helper()
	c := exec.Command(bashyBin(r.t), append([]string{"--bashsharp", filepath.Join(here(r.t), "paypal.bsh")}, args...)...)
	c.Dir = here(r.t)
	api := r.api
	if api == "" {
		api = r.srv.URL
	}
	c.Env = append(goEnv(r.t), "PATH="+os.Getenv("PATH"), "HOME="+r.home, "BASHY_HOME="+filepath.Join(r.home, ".bashy"),
		"BASHY_HINTS=off", "BASHY_ADAPTER_CACHE="+filepath.Join(r.home, "adapters"), "PAYPAL_API="+api, "PAYPAL_BASHY="+r.door, "FAKE_APPROVE="+r.appr)
	if r.badTok {
		c.Env = append(c.Env, "PAYPAL_CLIENT_ID=owner-app", "PAYPAL_CLIENT_SECRET=other")
	} else if !r.noTok {
		c.Env = append(c.Env, "PAYPAL_CLIENT_ID=owner-app", "PAYPAL_CLIENT_SECRET=owner-secret")
	}
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		r.t.Fatalf("%v: %v", args, err)
	}
	var doc map[string]any
	if line := strings.TrimSpace(string(out)); line != "" {
		if err := json.Unmarshal([]byte(line), &doc); err != nil {
			r.t.Fatalf("%v: output is not one JSON document: %q (stderr %s)", args, out, stderr.String())
		}
	}
	return doc, stderr.String(), code
}

// decide sets the owner's answer on a raised approval.
func (r *rig) decide(key, state, option string) {
	r.t.Helper()
	path := filepath.Join(r.appr, key+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatalf("no approval raised for %s: %v", key, err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		r.t.Fatal(err)
	}
	v["state"] = state
	v["decision"] = map[string]any{"option_id": option}
	data, _ = json.Marshal(v)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) approveCalls() string {
	data, _ := os.ReadFile(filepath.Join(r.appr, "log"))
	return string(data)
}

func TestPayPalPayoutNeedsApprovalAndIsIdempotent(t *testing.T) {
	r := newRig(t)
	pay := []string{"payout", "--real-money", "--to", "pat@example.test", "--amount", "300", "--ref", "story 4a2ed86c"}

	doc, _, code := r.run(append(pay, "--dry-run")...)
	if code != 0 || doc["status"] != "dry-run" || r.approveCalls() != "" || r.site.count() != 0 {
		t.Fatalf("dry run: %d %v approvals=%q payouts=%d", code, doc, r.approveCalls(), r.site.count())
	}

	doc, stderr, code := r.run(pay...)
	key, _ := doc["approval_key"].(string)
	if code != 6 || doc["status"] != "pending" || key == "" || !strings.Contains(stderr, "bashy approve show key:"+key) || r.site.count() != 0 {
		t.Fatalf("pending: %d %v %s payouts=%d", code, doc, stderr, r.site.count())
	}
	view, _ := os.ReadFile(filepath.Join(r.appr, key+".json"))
	if !strings.Contains(string(view), "Pay 300.00 USD to pat@example.test") || !strings.Contains(string(view), `"risk":["money"]`) {
		t.Fatalf("approval must show amount and payee and carry the money tag: %s", view)
	}

	// Declined: nothing paid.
	other := []string{"payout", "--real-money", "--to", "sam@example.test", "--amount", "50"}
	doc, _, _ = r.run(other...)
	okey, _ := doc["approval_key"].(string)
	r.decide(okey, "deny", "")
	if doc, stderr, code := r.run(other...); code != 1 || doc["status"] != "not-sent" || !strings.Contains(stderr, "declined") || r.site.count() != 0 {
		t.Fatalf("declined payout: %d %v %s payouts=%d", code, doc, stderr, r.site.count())
	}

	// Allowed: paid once; a rerun prints the receipt.
	r.decide(key, "allow", "yes")
	doc, stderr, code = r.run(pay...)
	if code != 0 || doc["status"] != "sent" || r.site.count() != 1 {
		t.Fatalf("allowed payout: %d %v %s payouts=%d", code, doc, stderr, r.site.count())
	}
	if !strings.Contains(r.site.payouts[0], `"receiver":"pat@example.test"`) || !strings.Contains(r.site.payouts[0], `"value":"300.00"`) {
		t.Fatalf("payout body: %s", r.site.payouts[0])
	}
	doc, _, code = r.run(pay...)
	if code != 0 || doc["status"] != "already-sent" || r.site.count() != 1 {
		t.Fatalf("rerun: %d %v payouts=%d", code, doc, r.site.count())
	}

	// The stand-in still remembers the batch ID after the local receipt is gone.
	os.RemoveAll(filepath.Join(r.home, ".bashy", "paypal", "sent"))
	if _, stderr, code := r.run(pay...); code != 1 || !strings.Contains(stderr, "sender batch ID") || r.site.count() != 1 {
		t.Fatalf("replay without receipt: %d %s payouts=%d", code, stderr, r.site.count())
	}

	// Status is a read: no approval.
	before := r.approveCalls()
	doc, _, code = r.run("status", "BATCH-1", "--real-money")
	if code != 0 || doc["status"] != "ok" || r.approveCalls() != before {
		t.Fatalf("status: %d %v", code, doc)
	}
}

func TestContractBatchKey(t *testing.T) {
	r := newRig(t)
	key := strings.Repeat("a", 64)
	prev := ""
	for _, amount := range []string{"1", "2"} {
		doc, se, c := r.run("payout", "--real-money", "--to", "worker@example.test", "--amount", amount, "--payment-key", key, "--dry-run")
		b, _ := json.Marshal(doc)
		if c != 0 || !strings.Contains(string(b), `"sender_batch_id":"`+key[:30]+`"`) || doc["approval_key"] == prev {
			t.Fatalf("%s %s", b, se)
		}
		prev = doc["approval_key"].(string)
	}
}

// The caller always says sandbox or real money. The choice is part of the
// approval and of the receipt, so one never stands for the other.
func TestSandboxAndRealMoneyAreSeparate(t *testing.T) {
	r := newRig(t)
	pay := []string{"payout", "--to", "pat@example.test", "--amount", "10", "--ref", "story 1", "--payment-key", strings.Repeat("a", 64)}
	for _, args := range [][]string{pay, append(pay[:len(pay):len(pay)], "--sandbox", "--real-money"), {"status", "BATCH-1"}} {
		if doc, stderr, code := r.run(args...); code != 2 || (args[0] == "payout" && doc["status"] != "not-sent") || !strings.Contains(stderr, "--sandbox") || !strings.Contains(stderr, "--real-money") {
			t.Fatalf("no clear choice %v: %d %v %s", args, code, doc, stderr)
		}
	}
	keys := map[string]string{}
	for flag, want := range map[string][2]string{"--sandbox": {"sandbox", "SANDBOX TEST, no real money: "}, "--real-money": {"real-money", "REAL MONEY: "}} {
		doc, stderr, code := r.run(append(pay[:len(pay):len(pay)], flag)...)
		key, _ := doc["approval_key"].(string)
		if code != 6 || doc["environment"] != want[0] || key == "" {
			t.Fatalf("%s: %d %v %s", flag, code, doc, stderr)
		}
		view, _ := os.ReadFile(filepath.Join(r.appr, key+".json"))
		if !strings.Contains(string(view), want[1]+"Pay 10.00 USD to pat@example.test") {
			t.Fatalf("%s approval title: %s", flag, view)
		}
		keys[flag] = key
	}
	if keys["--sandbox"] == keys["--real-money"] {
		t.Fatal("one approval serves both")
	}
	r.decide(keys["--sandbox"], "allow", "yes")
	if doc, stderr, code := r.run(append(pay[:len(pay):len(pay)], "--sandbox")...); code != 0 || doc["status"] != "sent" || doc["environment"] != "sandbox" {
		t.Fatalf("sandbox: %d %v %s", code, doc, stderr)
	}
	if doc, _, code := r.run(append(pay[:len(pay):len(pay)], "--real-money")...); code != 6 || doc["status"] != "pending" {
		t.Fatalf("a sandbox receipt answered for real money: %d %v", code, doc)
	}
}

// PAYPAL_API cannot turn one choice into the other.
func TestAddressMatchesChoice(t *testing.T) {
	r := newRig(t)
	for flag, api := range map[string]string{"--sandbox": "https://api-m.paypal.com", "--real-money": "https://api-m.sandbox.paypal.com"} {
		r.api = api
		if doc, stderr, code := r.run("payout", "--to", "pat@example.test", "--amount", "10", flag); code != 2 || doc["status"] != "not-sent" || !strings.Contains(stderr, "PAYPAL_API") || r.approveCalls() != "" {
			t.Fatalf("%s with %s: %d %v %s", flag, api, code, doc, stderr)
		}
	}
}

// Without a working sign-in nothing can have been sent, and the answer says so.
func TestMissingSignInSendsNothing(t *testing.T) {
	r := newRig(t)
	pay := []string{"payout", "--sandbox", "--to", "pat@example.test", "--amount", "10"}
	doc, _, _ := r.run(pay...)
	key, _ := doc["approval_key"].(string)
	r.decide(key, "allow", "yes")
	r.noTok = true
	if doc, stderr, code := r.run(pay...); code == 0 || doc["status"] != "not-sent" || !strings.Contains(stderr, "PAYPAL_CLIENT_ID") || r.site.count() != 0 {
		t.Fatalf("missing sign-in: %d %v %s", code, doc, stderr)
	}
	r.noTok, r.badTok = false, true
	if doc, stderr, code := r.run(pay...); code == 0 || doc["status"] != "not-sent" || !strings.Contains(stderr, "sandbox") || r.site.count() != 0 {
		t.Fatalf("wrong sign-in: %d %v %s", code, doc, stderr)
	}
	r.badTok = false
	if doc, stderr, code := r.run(pay...); code != 0 || doc["status"] != "sent" || r.site.count() != 1 {
		t.Fatalf("after the sign-in: %d %v %s", code, doc, stderr)
	}
}

// A payee address that is not the contractor's own is named to the owner.
func TestDifferentAddressIsInTheApproval(t *testing.T) {
	r := newRig(t)
	pay := []string{"payout", "--real-money", "--to", "shop@example.test", "--amount", "10"}
	plain, _, _ := r.run(pay...)
	doc, stderr, code := r.run(append(pay, "--member", "pat@example.test")...)
	key, _ := doc["approval_key"].(string)
	view, _ := os.ReadFile(filepath.Join(r.appr, key+".json"))
	if code != 6 || key == plain["approval_key"] || !strings.Contains(string(view), "shop@example.test") || !strings.Contains(string(view), "differs from the contractor's address pat@example.test") {
		t.Fatalf("%d %s %s", code, stderr, view)
	}
}

// A receipt from before the choice existed does not say what it was.
func TestReceiptWithoutChoiceStops(t *testing.T) {
	r := newRig(t)
	sent := filepath.Join(r.home, ".bashy", "paypal", "sent")
	if err := os.MkdirAll(sent, 0o700); err != nil {
		t.Fatal(err)
	}
	seed, _ := json.Marshal([]any{"pat@example.test", "10.00", "USD", "", ""})
	if err := os.WriteFile(filepath.Join(sent, fmt.Sprintf("%x.json", sha256.Sum256(seed))), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if doc, stderr, code := r.run("payout", "--real-money", "--to", "pat@example.test", "--amount", "10"); code != 1 || doc != nil || !strings.Contains(stderr, "earlier receipt") || r.approveCalls() != "" {
		t.Fatalf("%d %v %s", code, doc, stderr)
	}
}

func TestInvalidPayoutIsNotSent(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{
		{"--to", "nonsense", "--amount", "10"},
		{"--to", "payee@example.test", "--amount", "NaN"},
		{"--to", "payee@example.test", "--amount", "10", "--currency", "123"},
		{"--to", "payee@example.test", "--amount", "10", "--unknown"},
	} {
		doc, stderr, code := r.run(append([]string{"payout", "--sandbox"}, args...)...)
		if code == 0 || doc["status"] != "not-sent" || r.approveCalls() != "" || r.site.count() != 0 {
			t.Fatalf("%v: %d %v %s", args, code, doc, stderr)
		}
	}
}

func TestLostPayoutReplyGivesLookupAndForbidsRetry(t *testing.T) {
	r := newRig(t)
	r.site.mu.Lock()
	r.site.disconnect = true
	r.site.mu.Unlock()
	pay := []string{"payout", "--sandbox", "--to", "payee@example.test", "--amount", "10"}
	doc, _, _ := r.run(pay...)
	key, _ := doc["approval_key"].(string)
	r.decide(key, "allow", "yes")
	doc, stderr, code := r.run(pay...)
	if code == 0 || doc["status"] == "not-sent" || r.site.count() != 1 ||
		strings.Contains(stderr, "PayPal refused") {
		t.Fatalf("lost reply: %d %v %s", code, doc, stderr)
	}
	for _, want := range []string{"No usable answer", "payment may have been sent", "Do not repeat", "sender batch ID", "status PAYOUT_BATCH_ID --sandbox"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("lost reply missing %q: %s", want, stderr)
		}
	}
}
