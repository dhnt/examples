package paidwork

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The existing paid-work recipe makes all decisions. The stand-in only
// supplies identity, membership and Git host responses and records calls.
const onboardingDoor = `#!/bin/sh
set -eu
printf '%s\n' "$*" >> "$FAKE_LOG"
case "$1 $2 $3" in
    "shape remote set") case "$4" in org|upstream) ;; *) echo 'tier must be org or upstream' >&2; exit 2 ;; esac ;;
    "shape remote show") case "${4:-}" in ""|--*) ;; *) echo 'tier must be org or upstream' >&2; exit 2 ;; esac ;;
esac
case "$*" in
    "shape push "*" --to fork "*) echo 'fork promotion is not a shape submission push' >&2; exit 2 ;;
    "gh pr list "*"--head "*:*" "*) echo 'owner:branch is unsupported' >&2; exit 2 ;;
    "gh pr list "*" --json "*)
        for field do :; done
        case "$field" in headRefOid,headRepositoryOwner,baseRefName,state) ;; *) echo 'unknown PR JSON fields' >&2; exit 2 ;; esac ;;
esac
case "$*" in
    "profile show --json")
        case "$FAKE_PENDING" in
            missing-owner) exit 1 ;;
            worker*) echo '{"profile":{"id":"dev-id"}}' ;;
            other-account) echo '{"profile":{"id":"loser-id"}}' ;;
            *) echo '{"profile":{"id":"customer-id"}}' ;;
        esac ;;
    "profile show pat@example.test --json")
        [ "$FAKE_PENDING" != missing-worker ] || exit 1
        echo '{"profile":{"id":"dev-id"}}' ;;
    "member ls --circle crew --json")
        case "$FAKE_PENDING" in
            wrong-circle) echo '{"members":[{"email":"pat@example.test","circle":"friends","status":"active"}]}' ;;
            stale) echo '{"stale":true,"members":[{"email":"pat@example.test","circle":"crew","status":"active"}]}' ;;
            *) echo '{"members":[{"email":"pat@example.test","circle":"crew","status":"active"}]}' ;;
        esac ;;
    "sprint budget onboard 926 --by pat --customer customer-id --account dev-id --app bikes --circle crew --deadline 2035-01-01T00:00:00Z --checks verification@99 --repository team/bikes --github pat-dev --repository-id 10 --github-id 20")
        touch "$HOME/onboarded" ;;
    "shape scope set shape --app bikes --circle crew")
        test -f "$HOME/onboarded" && touch "$HOME/scope" ;;
    "sprint budget show 926 --json")
        if [ -f "$HOME/scope" ]; then
            echo '{"currency":"USD","contract":true,"stories":[{"story":"story123","status":"submitted","price_cents":60000,"assignee":"pat"}],"onboarding":{"by":"pat","account":"dev-id","app":"bikes","customer":"customer-id","repository":"team/bikes","github":"pat-dev"}}'
        else
            echo '{"contract":true}'
        fi ;;
    "gh api user --jq .login")
        if [ "$FAKE_PENDING" = worker-other-github ]; then echo other; else echo pat-dev; fi ;;
    "gh repo view team/bikes --json visibility")
        if [ "$FAKE_PENDING" = private-repo ]; then echo '{"visibility":"PRIVATE"}'; else echo '{"visibility":"PUBLIC"}'; fi ;;
    "gh api repos/team/bikes") echo '{"id":10,"default_branch":"main","private":false}' ;;
    "gh api users/pat-dev") echo '{"id":20}' ;;
    "gh api repos/team/bikes/collaborators/pat-dev/permission") echo '{"permission":"read","role_name":"read"}' ;;
    "gh repo view team/bikes --json defaultBranchRef")
        echo '{"defaultBranchRef":{"name":"main"}}' ;;
    "shape remote show --app bikes --json")
        case "$FAKE_PENDING" in
            worker-no-fork) echo '{"remotes":{"upstream":"https://github.com/team/bikes.git"}}' ;;
            worker-other-fork) echo '{"remotes":{"upstream":"https://github.com/team/bikes.git","org":"https://github.com/other/bikes.git"}}' ;;
            *) echo '{"remotes":{"upstream":"https://github.com/team/bikes.git","org":"https://github.com/pat-dev/bikes.git"}}' ;;
        esac ;;
    "shape submit bikes approved-rev --story story123 --json")
        echo '{"id":"proposal-1","branch":"shape-submit/proposal-1","proposal_revision":"abc123"}' ;;
    "shape push proposal-1 --to org --app bikes --json")
        touch "$HOME/pushed" ;;
    "gh pr list --repo team/bikes --head shape-submit/proposal-1 --state all --json headRefOid,headRepositoryOwner,baseRefName,state")
        test -f "$HOME/pushed"
        if [ -f "$HOME/pr" ]; then
            state=OPEN base=main
            [ "$FAKE_PENDING" != worker-closed ] || state=CLOSED
            [ "$FAKE_PENDING" != worker-merged ] || state=MERGED
            [ "$FAKE_PENDING" != worker-wrong-base ] || base=other
            printf '[{"headRefOid":"other-head","headRepositoryOwner":{"login":"other-dev"},"baseRefName":"main","state":"OPEN"},{"headRefOid":"%s","headRepositoryOwner":{"login":"PAT-DEV"},"baseRefName":"%s","state":"%s"}]\n' "$(cat "$HOME/pr")" "$base" "$state"
        else
            echo '[{"headRefOid":"other-head","headRepositoryOwner":{"login":"other-dev"},"baseRefName":"main","state":"OPEN"}]'
        fi ;;
    "gh pr create --repo team/bikes --head pat-dev:shape-submit/proposal-1 --title Story story123 --body Shape proposal abc123")
        echo abc123 > "$HOME/pr"
        [ "$FAKE_PENDING" != worker-lost-response ] || exit 1 ;;
    "sprint submit 926 story123 --as pat -m verified (proposal abc123)")
        test "$(cat "$HOME/pr")" = abc123 ;;
    "shape approve bikes proposal-1 --json") : ;;
    "sprint accept 926 story123 -m owner approved shaped change proposal-1 on bikes") : ;;
    *) echo "unexpected call: $*" >&2; exit 42 ;;
esac
`

func TestPaidWorkOnboarding(t *testing.T) {
	r := newRig(t)
	run := func(mode string, ok bool, args ...string) {
		t.Helper()
		r.pending = mode
		out, code := r.run(args...)
		if (code == 0) != ok {
			t.Fatalf("%s %v exited %d: %s", mode, args, code, out)
		}
	}
	calls := func() string {
		t.Helper()
		raw, err := os.ReadFile(r.log)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	r.budget = `{"contract":true,"currency":"USD","min_cents":40000,"max_cents":80000}`
	run("", true, "job", "create", "926", "--min", "400", "--max", "800", "--app", "bikes", "--team", "team", "--circle", "crew", "--summary", "Fix imports")
	run("", true, "job", "post", "926", "--venue", "freelancer", "--title", "Bikes", "--workflow-compatible")
	run("", true, "job", "award", "926", "--bidder", "pat", "--bidder-id", "55", "--bid", "7", "--amount", "600", "--workflow-compatible")
	if err := os.WriteFile(r.door, []byte(onboardingDoor), 0700); err != nil {
		t.Fatal(err)
	}

	onboard := []string{"job", "onboard", "926", "--email", "pat@example.test", "--account", "dev-id", "--deadline", "2035-01-01T00:00:00Z", "--checks", "verification@99", "--repository", "team/bikes", "--github", "pat-dev"}
	submit := []string{"work", "submit", "926", "story123", "--as", "pat", "--app", "bikes", "--rev", "approved-rev", "-m", "verified"}
	run("worker", false, submit...)
	run("", false, onboard...) // consent absent
	onboard = append(onboard, "--consent")
	for _, mode := range []string{"missing-owner", "missing-worker", "wrong-circle", "stale"} {
		run(mode, false, onboard...)
	}
	r.pending = ""
	selfRepo := append(append([]string(nil), onboard...), "--consent")
	for i := range selfRepo {
		if selfRepo[i] == "team/bikes" {
			selfRepo[i] = "PAT-DEV/bikes"
		}
	}
	if out, code := r.run(selfRepo...); code == 0 || !strings.Contains(out, "contractor cannot own") {
		t.Fatalf("own repository was not refused: exit %d: %s", code, out)
	}
	r.pending = "private-repo"
	if out, code := r.run(append(append([]string(nil), onboard...), "--consent")...); code == 0 || !strings.Contains(out, "Only public repositories") {
		t.Fatalf("private repository was not refused: exit %d: %s", code, out)
	}
	r.pending = ""
	before := calls()
	for _, forbidden := range []string{"sprint budget onboard", "gh api --method PUT", "shape scope", "shape submit"} {
		if strings.Contains(before, forbidden) {
			t.Fatalf("early access: %s", before)
		}
	}
	run("", true, onboard...)
	run("existing-collaborator", true, onboard...) // retry with the selected account already on the repository
	if strings.Contains(calls(), "gh api --method PUT") || strings.Contains(calls(), "permission=push") {
		t.Fatalf("onboarding changed repository permissions: %s", calls())
	}
	run("other-account", false, submit...)
	run("worker-other-github", false, submit...)
	run("worker-no-fork", false, submit...)
	run("worker-other-fork", false, submit...)
	if strings.Contains(calls(), "shape submit") {
		t.Fatalf("a changed account submitted: %s", calls())
	}

	// A first submission creates its PR and records the proposal in one run.
	run("worker", true, submit...)
	first := calls()
	if strings.Count(first, "gh pr create") != 1 || strings.Count(first, "sprint submit 926 story123 --as pat -m verified (proposal abc123)") != 1 {
		t.Fatalf("first submission did not create and submit exactly once: %s", first)
	}
	for _, mode := range []string{"worker-closed", "worker-wrong-base"} {
		run(mode, false, submit...)
	}
	if strings.Count(calls(), "sprint submit 926 story123 --as pat -m verified (proposal abc123)") != 1 {
		t.Fatalf("invalid PR was delivered: %s", calls())
	}
	run("worker-merged", true, submit...)
	if err := os.Remove(filepath.Join(r.home, "pr")); err != nil {
		t.Fatal(err)
	}

	// The host creates a PR but loses the reply. A retry observes the
	// original branch. A different head must never count as delivery.
	run("worker-lost-response", false, submit...)
	pr := filepath.Join(r.home, "pr")
	if _, err := os.Stat(pr); err != nil {
		t.Fatalf("missing pull request: %v\n%s", err, calls())
	}
	if err := os.WriteFile(pr, []byte("different-head\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("worker", false, submit...)
	if strings.Count(calls(), "sprint submit 926 story123 --as pat -m verified (proposal abc123)") != 2 {
		t.Fatalf("wrong head accepted: %s", calls())
	}
	if err := os.WriteFile(pr, []byte("abc123\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("worker", true, submit...)
	log := calls()
	for call, want := range map[string]int{"freelancer\taward\t7": 1, "sprint budget onboard 926": 2, "shape push proposal-1 --to org": 7, "gh pr create": 2, "sprint submit 926 story123 --as pat -m verified (proposal abc123)": 3} {
		if strings.Count(log, call) != want {
			t.Fatalf("want %d %q in:\n%s", want, call, log)
		}
	}
	if strings.Contains(log, "--to upstream") || strings.Contains(log, "gh api --method PUT") {
		t.Fatalf("repository write path used: %s", log)
	}
	r.pending = ""
	if out, code := r.run("job", "approve", "926", "story123"); code == 0 || !strings.Contains(out, "job check") {
		t.Fatalf("approval without trusted revision must refuse: exit %d: %s", code, out)
	}
	if strings.Contains(calls(), "shape approve") || strings.Contains(calls(), "sprint accept") || strings.Contains(calls(), "gh pr merge") {
		t.Fatalf("untrusted revision approved, accepted or merged: %s", calls())
	}
}

func TestRealShapeRemoteTier(t *testing.T) {
	bin, err := buildBashy()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	run := func(args ...string) (map[string]any, error) {
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "HOME="+home, "BASHY_HOME="+filepath.Join(home, ".bashy"), "BASHY_HINTS=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			return nil, err
		}
		var result map[string]any
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("unreadable real shape output: %s: %v", out, err)
		}
		return result, nil
	}
	url := "https://github.com/pat-dev/bikes.git"
	if _, err := run("shape", "remote", "set", "fork", url, "--app", "bashy", "--json"); err == nil {
		t.Fatal("real shape accepted unsupported fork tier")
	}
	if _, err := run("shape", "remote", "set", "org", url, "--app", "bashy", "--json"); err != nil {
		t.Fatal(err)
	}
	got, err := run("shape", "remote", "show", "--app", "bashy", "--json")
	if err != nil {
		t.Fatal(err)
	}
	remotes, ok := got["remotes"].(map[string]any)
	if !ok || remotes["org"] != url {
		t.Fatalf("real shape remote lost org: %v", got)
	}
	if _, ok := remotes["fork"]; ok {
		t.Fatalf("real shape remote unexpectedly has fork: %v", got)
	}
}
