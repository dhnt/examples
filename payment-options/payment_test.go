package payment

import (
	"fmt"
	"github.com/qiangli/bashy/examples/payment-options/standin"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func invoke(t *testing.T, success bool, match string, args ...string) string {
	t.Helper()
	b, e := exec.Command("bashy", append([]string{"--bashsharp", "payment-options.bsh"}, args...)...).CombinedOutput()
	if (e == nil) != success || !strings.Contains(string(b), match) || strings.Contains(string(b), "sentinel") {
		t.Fatalf("%s %v %s", args[0], e, b)
	}
	return string(b)
}
func TestCases6And7(t *testing.T) {
	invoke(t, true, `"kind":"cash"`, "options")
	invoke(t, true, `\u003c`, "options", `[{"kind":"zelle","label":"Zelle","text":"<b>"}]`)
	invoke(t, false, "HTTPS", "options", `[{"kind":"paypal","label":"Pay","link":"http://unsafe.invalid"}]`)
}
func TestCase5(t *testing.T) {
	t.Setenv("PAYMENT_FIXTURE", "")
	for _, key := range []string{"sk_test_sentinel", "rk_live_sentinel", ""} {
		t.Setenv("PAYMENT_KEY", key)
		invoke(t, false, "restricted test", "list")
	}
	t.Setenv("PAYMENT_FIXTURE", "http://127.0.0.1:1")
	t.Setenv("PAYMENT_KEY", "rk_test_sentinel")
	invoke(t, false, "loopback", "list")
}
func TestCases1To4(t *testing.T) {
	s := standin.Install(t, "")
	run := func(verb string, ok bool, match string) {
		t.Helper()
		args := []string{verb, "basket1", "1500", "Basket", "pickup"}
		if verb == "refund" {
			args = append(args, "pi_1")
		}
		invoke(t, ok, match, args...)
	}
	run("create", true, "pending")
	t.Setenv("DECISION", "deny")
	run("create", false, "declined")
	if calls(s) != 0 {
		t.Fatal("contacted Stripe before approval")
	}
	t.Setenv("DECISION", "allow")
	s.Lock()
	s.Timeout = "/v1/payment_links"
	s.Unlock()
	run("create", false, "unknown")
	s.Evict()
	run("create", true, "https://checkout.invalid/plink_1")
	run("create", true, "plink_1")
	run("status", true, "active")
	s.Lock()
	s.HideLinks = true
	s.Unlock()
	run("status", false, "The key belongs to another Stripe account than this link.")
	s.Lock()
	s.HideLinks = false
	s.Unlock()
	run("status", true, "plink_1")
	if s.Checkout("plink_1", false) != "pi_1" || s.Checkout("plink_1", false) != "Sold" {
		t.Fatal("link limit")
	}
	s.Lock()
	s.Duplicate = true
	s.Unlock()
	run("status", true, `"status":"paid"`)
	t.Setenv("DECISION", "pending")
	run("refund", true, "pending")
	files, _ := filepath.Glob(filepath.Join(os.Getenv("BASHY_HOME"), "payment-[a-f0-9]*"))
	count := 0
	for _, path := range files {
		if b, e := os.ReadFile(path); e == nil {
			if !strings.Contains(string(b), "USD 15.00 | Basket") || !strings.Contains(string(b), "basket1") {
				t.Fatal("approval title")
			}
			count++
		}
	}
	if count != 2 {
		t.Fatal("missing approval")
	}
	t.Setenv("DECISION", "allow")
	s.Lock()
	s.Lose = "/v1/refunds"
	s.Unlock()
	run("refund", false, "unknown")
	s.Evict()
	run("refund", true, "refunded")
	if l, r := s.Counts(); l != 1 || r != 1 || writes(s) != 2 {
		t.Fatal(l, r, writes(s))
	}
	s.Lock()
	s.Second = true
	s.Unlock()
	run("status", false, "second payment")
	s.Lock()
	s.Second = false
	s.Unlock()
	s.Lock()
	s.WrongTotal = true
	s.Unlock()
	run("status", false, "The Stripe payment total does not match the order total.")
	invoke(t, true, "plink_2", "create", "basket2", "1500", "Basket", "shipping")
	if s.Checkout("plink_2", false) != "address mismatch" || s.Checkout("plink_2", true) != "pi_2" {
		t.Fatal("shipping")
	}
}

func TestCancelPending(t *testing.T) {
	s := standin.Install(t, "")
	invoke(t, true, "pending", "create", "hold", "500", "Lamp", "pickup")
	invoke(t, true, "inactive", "deactivate", "hold", "500", "Lamp", "pickup")
	t.Setenv("DECISION", "allow")
	invoke(t, false, "cancelled", "create", "hold", "500", "Lamp", "pickup")
	if writes(s) != 0 {
		t.Fatal("late link")
	}
}

func TestFailedDeactivationHidesLink(t *testing.T) {
	s := standin.Install(t, "")
	t.Setenv("DECISION", "allow")
	invoke(t, true, "active", "create", "held", "500", "Lamp", "pickup")
	s.Lock()
	s.Refuse = "/v1/payment_links/plink_1"
	s.Unlock()
	invoke(t, false, "400", "deactivate", "held", "500", "Lamp", "pickup")
	invoke(t, false, "unknown", "status", "held", "500", "Lamp", "pickup")
	s.Lock()
	s.Refuse = ""
	s.Unlock()
	s.Open("plink_1")
	invoke(t, true, "inactive", "deactivate", "held", "500", "Lamp", "pickup")
	if s.Checkout("plink_1", false) != "Sold" {
		t.Fatal("open link")
	}
}

func TestApprovalBinding(t *testing.T) {
	s := standin.Install(t, "")
	invoke(t, true, "pending", "create", "hold", "500", "Lamp", "pickup")
	files, _ := filepath.Glob(filepath.Join(os.Getenv("BASHY_HOME"), "payment-[a-f0-9]*"))
	if len(files) != 1 {
		t.Fatal("missing decision")
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(files[0], []byte(strings.Replace(string(b), "Lamp", "Basket", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DECISION", "allow")
	invoke(t, false, "mismatch", "create", "hold", "500", "Lamp", "pickup")
	if calls(s) != 0 {
		t.Fatal("mismatched decision used")
	}
}

func TestFirstRefusalAllowsCancellation(t *testing.T) {
	s := standin.Install(t, "")
	t.Setenv("DECISION", "allow")
	s.Lock()
	s.Refuse = "/v1/payment_links"
	s.Unlock()
	invoke(t, false, "400", "create", "hold", "500", "Lamp", "pickup")
	s.Lock()
	s.Refuse = ""
	s.Unlock()
	s.Evict()
	invoke(t, true, "inactive", "deactivate", "hold", "500", "Lamp", "pickup")
	if writes(s) != 1 || calls(s) != 3 {
		t.Fatal("missing lookup or repeated POST")
	}
}

func calls(s *standin.Stripe) int  { s.Lock(); defer s.Unlock(); return s.Reads + s.Writes }
func writes(s *standin.Stripe) int { s.Lock(); defer s.Unlock(); return s.Writes }

func TestShopIsolation(t *testing.T) {
	s := standin.Install(t, "")
	t.Setenv("DECISION", "allow")
	t.Setenv("PAYMENT_SHOP", "first")
	invoke(t, true, "active", "create", "same", "500", "Lamp", "pickup")
	s.Checkout("plink_1", false)
	t.Setenv("PAYMENT_SHOP", "second")
	invoke(t, true, "inactive", "status", "same", "500", "Lamp", "pickup")
	invoke(t, true, "plink_2", "create", "same", "500", "Lamp", "pickup")
}

func TestInterruptedCreate(t *testing.T) {
	s := standin.Install(t, "")
	var offline atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			w.WriteHeader(503)
			return
		}
		s.ServeHTTP(w, r)
	}))
	defer proxy.Close()
	t.Setenv("PAYMENT_FIXTURE", proxy.URL)
	t.Setenv("DECISION", "allow")
	s.Refuse = "/v1/payment_links"
	s.RefusalCode = 503
	invoke(t, false, "503", "create", "hold", "500", "Lamp", "pickup")
	s.Lock()
	s.Refuse = ""
	s.Unlock()
	offline.Store(true)
	invoke(t, false, "503", "status", "hold", "500", "Lamp", "pickup")
	offline.Store(false)
	invoke(t, true, "inactive", "create", "hold", "500", "Lamp", "pickup")
	if writes(s) != 1 {
		t.Fatal("reconciliation sent a new POST")
	}
	invoke(t, true, "inactive", "deactivate", "hold", "500", "Lamp", "pickup")
}

func TestRetryableRefusalsAndMode(t *testing.T) {
	s := standin.Install(t, "")
	t.Setenv("DECISION", "allow")
	for _, code := range []int{409, 429} {
		s.Lock()
		s.Refuse = "/v1/payment_links"
		s.RefusalCode = code
		s.Unlock()
		invoke(t, false, strconv.Itoa(code), "create", "hold", "500", "Lamp", "pickup")
		invoke(t, true, "inactive", "status", "hold", "500", "Lamp", "pickup")
	}
	s.Lock()
	s.Live = true
	s.Refuse = ""
	s.Unlock()
	invoke(t, false, "owner review", "create", "hold", "500", "Lamp", "pickup")
}

func TestPartialJournalMark(t *testing.T) {
	s := standin.Install(t, "")
	t.Setenv("DECISION", "allow")
	s.Refuse = "/v1/payment_links"
	s.RefusalCode = 503
	invoke(t, false, "503", "create", "partial", "500", "Lamp", "pickup")
	var marker string
	err := filepath.WalkDir(os.Getenv("BASHY_HOME"), func(path string, d os.DirEntry, err error) error {
		if d.Name() == "link-partial" {
			marker = path
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(marker, 0); err != nil {
		t.Fatal(err)
	}
	invoke(t, true, "inactive", "deactivate", "partial", "500", "Lamp", "pickup")
}

func TestMissingLinkMode(t *testing.T) {
	s := standin.Install(t, "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, r)
		w.WriteHeader(rec.Code)
		fmt.Fprint(w, strings.ReplaceAll(rec.Body.String(), `"livemode":false,`, ""))
	}))
	defer server.Close()
	t.Setenv("PAYMENT_FIXTURE", server.URL)
	t.Setenv("DECISION", "allow")
	invoke(t, false, "owner review", "create", "mode", "500", "Lamp", "pickup")
}
