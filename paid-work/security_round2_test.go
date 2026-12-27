package paidwork

import (
	"os"
	"strings"
	"testing"
)

func patch(t *testing.T, r *rig, old, next string) {
	t.Helper()
	if !strings.Contains(approvalDoor, old) {
		t.Fatalf("stand-in missing %q", old)
	}
	if err := os.WriteFile(r.door, []byte(strings.Replace(approvalDoor, old, next, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
}

const filesLine = `repos/fixture/project/compare/dddddddddddddddddddddddddddddddddddddddd...$head)`
const headA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func check(t *testing.T, r *rig) (string, int) {
	t.Helper()
	return r.run("job", "check", "1", "story123456", "--pr", "7")
}
func approve(t *testing.T, r *rig) (string, int) {
	t.Helper()
	return r.run("job", "approve", "1", "story123456", "--reviewed", headA)
}

func TestSecScriptEdited(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, filesLine, filesLine+` printf '{"files":[{"filename":"scripts/test.sh"},{"filename":"Makefile"},{"filename":"package.json"}]}\n'; exit 0 ;; never)`)
	out, code := check(t, r)
	if code != 0 || !strings.Contains(out, "scripts/test.sh\" [") || !strings.Contains(out, "Makefile\" [") || !strings.Contains(out, "package.json\" [") {
		t.Fatalf("file review missing: %d %s", code, out)
	}
	out, code = r.run("job", "approve", "1", "story123456")
	if code == 0 || !strings.Contains(out, "scripts/test.sh") || !strings.Contains(out, "--reviewed") {
		t.Fatalf("unreviewed approval: %d %s", code, out)
	}
}
func TestSecFilesTOCTOU(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, filesLine, filesLine+` printf 'pushB\n' >> "$FAKE_STATE.race"; printf '{"files":[{"filename":"src/clean.go"}]}\n'; exit 0 ;; never)`)
	out, code := check(t, r)
	if code == 0 || !strings.Contains(out, "nothing recorded as passed") {
		t.Fatalf("file race passed: %d %s", code, out)
	}
}
func TestSecRetarget(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, `[ "$(cat "$prstate" 2>/dev/null || true)" != merged ] || {`, `[ "$(cat "$prstate" 2>/dev/null || true)" != merged ] || { base=release;`)
	if out, code := check(t, r); code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	out, code := approve(t, r)
	if code == 0 || !strings.Contains(out, "branch release") {
		t.Fatalf("retarget accepted or unclear: %d %s", code, out)
	}
	out, code = r.run("job", "pay", "1", "story123456", "--ref", "r1")
	if code == 0 {
		t.Fatalf("paid retargeted PR: %s", out)
	}
}
func TestSecForkGone(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, `repos/worker/project)`, `repos/worker/project) [ "$(cat "$prstate" 2>/dev/null || true)" != merged ] || exit 72; :
 `)
	if out, code := check(t, r); code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	if out, code := approve(t, r); code != 0 {
		t.Fatalf("deleted fork blocked merge recovery: %d %s", code, out)
	}
	if out, code := approve(t, r); code != 0 {
		t.Fatalf("deleted fork blocked retry: %d %s", code, out)
	}
}
func TestSecPermission(t *testing.T) {
	for _, permission := range []string{"write", "admin", "maintain", "unknown"} {
		t.Run(permission, func(t *testing.T) {
			r := approvalRig(t)
			patch(t, r, `{"permission":"read","role_name":"read"}`, `{"permission":"`+permission+`","role_name":"`+permission+`"}`)
			out, code := check(t, r)
			if code == 0 || !strings.Contains(out, "write access or higher") {
				t.Fatalf("permission accepted: %d %s", code, out)
			}
		})
	}
}

func TestSecOnboardWritePermission(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, `{"permission":"read","role_name":"read"}`, `{"permission":"write","role_name":"write"}`)
	job := r.home + "/.bashy/paid-work/jobs/1.env"
	if err := os.WriteFile(job, []byte("job_sprint=1\njob_email=worker@example.test\njob_circle=work-apps\njob_bidder=w\njob_app=a\njob_venue=directory\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := r.run("job", "onboard", "1", "--account", "worker-profile", "--deadline", "2035-01-01T00:00:00Z", "--checks", "unit@99", "--repository", "fixture/project", "--github", "worker", "--consent")
	if code == 0 || !strings.Contains(out, "write access or higher") {
		t.Fatalf("write collaborator onboarded: %d %s", code, out)
	}
}
func TestSecRemovedFlags(t *testing.T) {
	r := approvalRig(t)
	for _, flag := range []string{"--protected", "--workflow-reviewed"} {
		if out, code := r.run("job", "check", "1", "story123456", "--pr", "7", flag, "x"); code == 0 || !strings.Contains(out, "Unknown flag") {
			t.Fatalf("old flag accepted: %d %s", code, out)
		}
	}
}
