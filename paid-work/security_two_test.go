package paidwork

import (
	"os"
	"strings"
	"testing"
)

func TestNonRepositoryCandidateApproval(t *testing.T) {
	r := approvalRig(t)
	door := strings.Replace(approvalDoor, `"repository":"fixture/project",`, `"repository":"",`, 1)
	if err := os.WriteFile(r.door, []byte(door), 0o700); err != nil {
		t.Fatal(err)
	}
	out, code := r.run("job", "approve", "1", "story123456", "--candidate", "candidate-7")
	if code != 0 {
		t.Fatalf("candidate approval: %d %s", code, out)
	}
	b, err := os.ReadFile(r.state + ".ledger")
	if err != nil || strings.TrimSpace(string(b)) != "accepted" {
		t.Fatalf("candidate not accepted: %q %v", b, err)
	}
}

func TestRenamedRiskyOldPathShown(t *testing.T) {
	r := approvalRig(t)
	patch(t, r, filesLine, filesLine+` printf '{"files":[{"filename":"docs/readme.md","previous_filename":".github/workflows/test.yml"}]}\n'; exit 0 ;; never)`)
	out, code := check(t, r)
	if code != 0 || !strings.Contains(out, "renamed from \".github/workflows/test.yml") || !strings.Contains(out, "[workflow/script/build/package/test]") {
		t.Fatalf("rename hidden: %d %s", code, out)
	}
}

func TestForkWithDifferentRepositoryName(t *testing.T) {
	r := approvalRig(t)
	door := strings.ReplaceAll(approvalDoor, "worker/project", "worker/renamed-project")
	if err := os.WriteFile(r.door, []byte(door), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, code := check(t, r); code != 0 {
		t.Fatalf("renamed fork rejected: %d %s", code, out)
	}
}

func TestPaymentRechecksGitHub(t *testing.T) {
	for _, scenario := range []string{"githubdown", "wrongparent", "wrongbase"} {
		t.Run(scenario, func(t *testing.T) {
			r := approvalRig(t)
			if out, code := check(t, r); code != 0 {
				t.Fatalf("check: %d %s", code, out)
			}
			if out, code := approve(t, r); code != 0 {
				t.Fatalf("approve: %d %s", code, out)
			}
			r.scenario = scenario
			if out, code := r.run("job", "pay", "1", "story123456", "--ref", "receipt"); code == 0 {
				t.Fatalf("paid stale GitHub state: %s", out)
			}
		})
	}
}

func TestIntentRetryWhilePROpen(t *testing.T) {
	r := approvalRig(t)
	if out, code := check(t, r); code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	r.scenario = "pushrace"
	if out, code := approve(t, r); code == 0 {
		t.Fatalf("race unexpectedly merged: %s", out)
	}
	r.scenario = ""
	if out, code := approve(t, r); code != 0 {
		t.Fatalf("intent retry: %d %s", code, out)
	}
}
