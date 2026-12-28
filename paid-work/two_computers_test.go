package paidwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const paidBudget = `{"bid":{"venue":"directory"},"stories":[{"story":"abcdef123456","assignee":"Pat Lee","status":"done","price_cents":30000}]}`

func readLog(t *testing.T, r *rig) string {
	t.Helper()
	b, err := os.ReadFile(r.log)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(r.log)
	return string(b)
}

func reservations(t *testing.T, r *rig) int {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(r.home, ".bashy", "paid-work", "payments"))
	return len(entries)
}

// The contractor never opens the owner's board, so job check says whether the
// pull request now counts as the bidder's delivery.
func TestCheckSaysWhoseDeliveryItIs(t *testing.T) {
	r := approvalRig(t)
	if out, code := check(t, r); code != 0 || !strings.Contains(out, "PR 7 commit "+headA+" is recorded as the delivery of worker-agent") {
		t.Fatalf("%d %s", code, out)
	}
	r = approvalRig(t)
	patch(t, r, "status=submitted;", "status=todo;")
	if out, code := check(t, r); code != 0 || strings.Contains(out, "is recorded as the delivery") || !strings.Contains(out, "Update bashy") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestMarkedFilesNeedTheirNames(t *testing.T) {
	r := approvalRig(t)
	const files = `{"files":[{"filename":".github/workflows/test.yml"},{"filename":"src/main.go"},{"filename":"docs/a b.md","previous_filename":"scripts/a b.sh"},{"filename":"tests/x\ny.txt"}]}`
	patch(t, r, filesLine, filesLine+` printf '%s\n' '`+files+`'; exit 0 ;; never)`)
	out, code := check(t, r)
	if code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	names := []string{`.github/workflows/test.yml`, `docs/a b.md`, `scripts/a b.sh`, `"tests/x\ny.txt"`}
	for _, name := range names {
		if !strings.Contains(out, "--confirm-file '"+name+"'") {
			t.Fatalf("check does not show how to confirm %s: %s", name, out)
		}
	}
	if strings.Contains(out, "--confirm-file 'src/main.go'") {
		t.Fatalf("ordinary file needs a confirmation: %s", out)
	}
	args := func(names ...string) []string {
		a := []string{"job", "approve", "1", "story123456", "--reviewed", headA}
		for _, n := range names {
			a = append(a, "--confirm-file", n)
		}
		return a
	}
	for _, try := range [][]string{nil, names[:3], append(names[:4:4], "src/main.go")} {
		out, code := r.run(args(try...)...)
		if code == 0 || !strings.Contains(out, "--confirm-file '.github/workflows/test.yml'") {
			t.Fatalf("approved with %q: %d %s", try, code, out)
		}
		if b, _ := os.ReadFile(r.state + ".audit"); strings.Contains(string(b), "delivery intent") || strings.Contains(string(b), "PUT") {
			t.Fatalf("intent with %q: %s", try, b)
		}
	}
	if out, code := r.run(args(append(names[:3:3], "tests/x\ny.txt")...)...); code == 0 {
		t.Fatalf("a name on two lines confirmed a file: %s", out)
	}
	if out, code := r.run(args(names...)...); code != 0 {
		t.Fatalf("confirmed approval: %d %s", code, out)
	}
	if b, _ := os.ReadFile(r.state + ".audit"); !strings.Contains(string(b), "sprint accept") || !strings.Contains(string(b), "confirmed .github/workflows/test.yml") {
		t.Fatalf("acceptance does not name the files: %s", b)
	}
}

func TestConfirmingAnOrdinaryPullRequestIsRefused(t *testing.T) {
	r := approvalRig(t)
	if out, code := check(t, r); code != 0 || strings.Contains(out, "--confirm-file") {
		t.Fatalf("%d %s", code, out)
	}
	if out, code := r.run("job", "approve", "1", "story123456", "--reviewed", headA, "--confirm-file", "src/main.go"); code == 0 {
		t.Fatalf("accepted a name that needs no confirmation: %s", out)
	}
}

func TestApproveNamesTheNewCommit(t *testing.T) {
	r := approvalRig(t)
	if out, code := check(t, r); code != 0 {
		t.Fatal(out)
	}
	r.scenario = "pushafter"
	next := strings.Repeat("c", 40)
	out, code := r.run("job", "approve", "1", "story123456", "--reviewed", next)
	if code == 0 || !strings.Contains(out, "now has commit "+next+", which was not checked") || !strings.Contains(out, "job check 1 story123456 --pr 7") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAwardNeedsAKnownBidder(t *testing.T) {
	r := newRig(t)
	if out, code := r.run("job", "create", "926", "--min", "400", "--max", "800", "--app", "bikes", "--team", "crew", "--summary", "Fix imports"); code != 0 {
		t.Fatal(out)
	}
	if out, code := r.run("job", "post", "926", "--venue", "directory"); code != 0 {
		t.Fatal(out)
	}
	readLog(t, r)
	out, code := r.run("job", "award", "926", "--bidder", "pta", "--email", "pat@example.test", "--amount", "600")
	if code == 0 || !strings.Contains(out, "bashy agent add pta") {
		t.Fatalf("%d %s", code, out)
	}
	if calls := readLog(t, r); strings.Contains(calls, "budget\tbid") {
		t.Fatalf("recorded an unknown bidder: %s", calls)
	}
	// Repeating the same award without --bid gives the same reference, so
	// the ledger sees one bid.
	refs := map[string]bool{}
	for range 2 {
		if out, code := r.run("job", "award", "926", "--bidder", "Pat Lee", "--email", "pat@example.test", "--amount", "600"); code != 0 {
			t.Fatalf("%d %s", code, out)
		}
		for _, line := range strings.Split(readLog(t, r), "\n") {
			if _, ref, ok := strings.Cut(line, "\t--ref\t"); ok {
				refs[strings.TrimSuffix(ref, "\t--dry-run")] = true
			}
		}
	}
	if len(refs) != 1 {
		t.Fatalf("references: %v", refs)
	}
}

func TestDeleteAndListSucceed(t *testing.T) {
	r := newRig(t)
	if out, code := r.run("job", "list"); code != 0 {
		t.Fatalf("empty list: %d %s", code, out)
	}
	if out, code := r.run("job", "create", "926", "--min", "400", "--max", "800", "--app", "bikes", "--team", "crew", "--summary", "Fix imports"); code != 0 {
		t.Fatal(out)
	}
	if out, code := r.run("job", "delete", "926"); code != 0 || !strings.Contains(out, `"status":"deleted"`) {
		t.Fatalf("delete: %d %s", code, out)
	}
}

func TestPayNeedsAnEnvironment(t *testing.T) {
	r := newRig(t)
	r.budget = paidBudget
	for _, flags := range [][]string{nil, {"--sandbox", "--real-money"}} {
		out, code := r.run(append([]string{"job", "pay", "926", "abcdef", "--email", "pat@example.test"}, flags...)...)
		if code != 2 || !strings.Contains(out, "--sandbox") || !strings.Contains(out, "--real-money") {
			t.Fatalf("%v: %d %s", flags, code, out)
		}
		if calls := readLog(t, r); strings.Contains(calls, "paypal") {
			t.Fatal(calls)
		}
	}
	// A sandbox payment leaves the story unpaid and never blocks the real one.
	out, code := r.run("job", "pay", "926", "abcdef", "--email", "pat@example.test", "--sandbox")
	if code != 0 || !strings.Contains(out, "not recorded as paid") {
		t.Fatalf("sandbox: %d %s", code, out)
	}
	if calls := readLog(t, r); !strings.Contains(calls, "\t--sandbox\t") || strings.Contains(calls, "--ref\tBATCH") {
		t.Fatalf("sandbox calls: %s", calls)
	}
	out, code = r.run("job", "pay", "926", "abcdef", "--email", "pat@example.test", "--real-money")
	if calls := readLog(t, r); code != 0 || !strings.Contains(calls, "\t--real-money\t") || !strings.Contains(calls, "--ref\tBATCH") {
		t.Fatalf("real: %d %s %s", code, out, calls)
	}
}

func TestPayToAnotherAddress(t *testing.T) {
	r := newRig(t)
	r.budget = paidBudget
	out, code := r.run("job", "pay", "926", "abcdef", "--email", "pat@example.test", "--paypal-email", "shop@example.test", "--real-money")
	if calls := readLog(t, r); code != 0 || !strings.Contains(calls, "\t--to\tshop@example.test\t") || !strings.Contains(calls, "\t--member\tpat@example.test") {
		t.Fatalf("%d %s %s", code, out, calls)
	}
}

func TestNothingSentFreesTheReservation(t *testing.T) {
	r := newRig(t)
	r.budget = paidBudget
	pay := []string{"job", "pay", "926", "abcdef", "--email", "pat@example.test", "--real-money"}
	r.notSent = "1"
	if out, code := r.run(pay...); code == 0 || !strings.Contains(out, "Nothing was sent") || strings.Contains(out, "outcome unknown") || reservations(t, r) != 0 {
		t.Fatalf("not sent: %d %s", code, out)
	}
	r.notSent = ""
	if out, code := r.run(pay...); code != 0 || reservations(t, r) != 1 {
		t.Fatalf("after the sign-in: %d %s", code, out)
	}
}

func TestPayPreview(t *testing.T) {
	r := newRig(t)
	r.budget = paidBudget
	out, code := r.run("job", "pay", "926", "abcdef", "--email", "pat@example.test", "--real-money", "--dry-run")
	if calls := readLog(t, r); code != 0 || strings.Contains(out, "outcome unknown") || !strings.Contains(out, "paypal payout") || strings.Contains(calls, "paypal\tpayout") || reservations(t, r) != 0 {
		t.Fatalf("%d %s %s", code, out, calls)
	}
}
