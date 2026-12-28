package paidwork

import (
	"os"
	"strings"
	"testing"
)

func TestRound3Pay(t *testing.T) {
	for _, unknown := range []bool{true, false} {
		r := approvalRig(t)
		d := strings.Replace(approvalDoor, `"venue":"manual"`, `"venue":"directory"`, 1)
		d = strings.Replace(d, `"sprint accept")`, `"paypal payout") echo "$*" >> "$FAKE_STATE.pay"; [ "$FAKE_SCENARIO" != unknown ] || exit 9; echo '{"status":"sent","result":{"batch_header":{"payout_batch_id":"B"}}}' ;;
"sprint accept")`, 1)
		d = strings.Replace(d, ` paid) printf`, ` paid) case "$*" in *--dry-run*) ;; *) exit 9 ;; esac; printf`, 1)
		if err := os.WriteFile(r.door, []byte(d), 0700); err != nil {
			t.Fatal(err)
		}
		if unknown {
			r.scenario = "unknown"
		}
		if o, c := check(t, r); c != 0 {
			t.Fatal(o)
		}
		if o, c := approve(t, r); c != 0 {
			t.Fatal(o)
		}
		for _, s := range []string{"story12", "story123456"} {
			o, c := r.run("job", "pay", "1", s, "--email", "worker@example.test", "--real-money")
			if c == 0 || s == "story123456" && !strings.Contains(o, "reconcile") {
				t.Errorf("retry %s", o)
			}
		}
		b, _ := os.ReadFile(r.state + ".pay")
		if strings.Count(string(b), "paypal payout") != 1 || !strings.Contains(string(b), "story story123456 --real-money --payment-key ") {
			t.Errorf("calls %s", b)
		}
	}
}

func TestRound3Web(t *testing.T) {
	r := approvalRig(t)
	if o, c := check(t, r); c != 0 {
		t.Fatal(o)
	}
	if err := os.WriteFile(r.state+".pr", []byte("merged"), 0600); err != nil {
		t.Fatal(err)
	}
	if o, c := approve(t, r); c != 0 {
		t.Fatal(o)
	}
	if b, _ := os.ReadFile(r.state + ".audit"); !strings.Contains(string(b), "--merged-by 30 --merged-at 2026-01-01T00:00:00Z") || !strings.Contains(string(b), "delivery preflight") || strings.Count(string(b), "/check-runs") != 2 || strings.Count(string(b), "/compare/") != 2 || strings.Contains(string(b), "PUT") {
		t.Fatalf("audit %s", b)
	}
}

func TestRound3ABA(t *testing.T) {
	r := approvalRig(t)
	if o, c := check(t, r); c != 0 || !strings.Contains(o, "src/main.go") {
		t.Fatal(o)
	}
	b, _ := os.ReadFile(r.state + ".audit")
	if !strings.Contains(string(b), "compare/"+strings.Repeat("d", 40)+"..."+headA) || strings.Contains(string(b), "/files?") {
		t.Fatal(string(b))
	}
}

func TestRound3Escape(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, filesLine, filesLine+` printf '%s\n' '{"files":[{"filename":"src/Makefile","previous_filename":"x\u001b\r\ny"},{"filename":"conftest.py"},{"filename":"action.yml"},{"filename":"a/action.yaml"},{"filename":"x/setup.py"},{"filename":"package.json"},{"filename":"build.rs"},{"filename":"a.bsh"},{"filename":"Dockerfile"}]}'; exit 0 ;; never)`)
	o, c := check(t, r)
	if c != 0 || strings.ContainsAny(o, "\x1b\r") || !strings.Contains(o, `\r\ny`) || strings.Count(o, "[confirm file") != 9 || !strings.Contains(o, "read the commit on GitHub") {
		t.Fatalf("%q", o)
	}
}

func TestRound3Abandon(t *testing.T) {
	for _, scenario := range []string{"closed", "githubdown", "open", "merged", "elsewhere"} {
		r := approvalRig(t)
		r.scenario = scenario
		if err := os.WriteFile(r.state+".ledger", []byte("intent"), 0600); err != nil {
			t.Fatal(err)
		}
		if scenario == "merged" || scenario == "elsewhere" {
			os.WriteFile(r.state+".pr", []byte("merged"), 0600)
		}
		if scenario == "elsewhere" {
			patch(t, r, "merged=true;", "merged=true; base=release;")
		}
		o, c := r.run("job", "abandon", "1", "story123456", "--reason", "closed for good")
		b, _ := os.ReadFile(r.state + ".ledger")
		want := scenario == "closed" || scenario == "elsewhere"
		if (c == 0) != want || (strings.TrimSpace(string(b)) == "abandon") != want {
			t.Errorf("%s %s", scenario, o)
		}
	}
}

func TestAmbiguousPaymentPrefix(t *testing.T) {
	r := newRig(t)
	r.budget = `{"currency":"USD","bid":{"venue":"directory"},"stories":[{"story":"abcdef1","status":"done","price_cents":100},{"story":"abcdef2","status":"done","price_cents":100}]}`
	if out, c := r.run("job", "pay", "926", "abcdef", "--email", "worker@example.test"); c == 0 || !strings.Contains(out, "ambiguous") {
		t.Fatal(out)
	}
	r.checkCalls("sprint\tbudget\tshow\t926\t--json")
}

func TestExternalMergeRepeatsChecks(t *testing.T) {
	for _, scenario := range []string{"failed", "wrongparent", "pushafter", "wrongbase", "contractor"} {
		t.Run(scenario, func(t *testing.T) {
			r := approvalRig(t)
			if out, c := check(t, r); c != 0 {
				t.Fatal(out)
			}
			if err := os.WriteFile(r.state+".pr", []byte("merged"), 0600); err != nil {
				t.Fatal(err)
			}
			r.scenario = scenario
			out, c := approve(t, r)
			if c == 0 || scenario == "pushafter" && !strings.Contains(out, "revert") {
				t.Fatal(out)
			}
			b, _ := os.ReadFile(r.state + ".audit")
			if strings.Contains(string(b), "delivery outside") || strings.Contains(string(b), "sprint accept") || strings.Contains(string(b), "PUT") {
				t.Fatal(string(b))
			}
		})
	}
}
