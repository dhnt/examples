package paidwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A second round with the same contractor: the award sends no new circle
// invitation to an active member, and onboarding reuses the recorded
// repository, GitHub login, account and checks while GitHub IDs are
// pinned afresh. The stand-in answers for three directory sprints.
const secondRoundDoor = `#!/bin/sh
set -eu
(
    IFS="$(printf '\t')"
    printf '%s\n' "$*"
) >> "$FAKE_LOG"
case "$*" in
    "sprint budget capabilities --json") printf '{"checked_delivery":true}\n' ;;
    "sprint budget set "*|"sprint budget bid "*|"directory publish "*|"profile card set "*|"shape scope set "*|"group open team") printf '{}\n' ;;
    "sprint budget show "*--json) printf '%s\n' "$FAKE_BUDGET" ;;
    "sprint budget onboard "*) printf '{}\n' ;;
    "group candidates team --json") printf '{"hiring":true,"candidates":[{"email":"pat@example.test"}]}\n' ;;
    "agent show pat") printf '{}\n' ;;
    "member invite pat@example.test --circle crew") touch "$HOME/invited"; printf '{}\n' ;;
    "member ls --circle crew --json")
        if [ -f "$HOME/invited" ]; then
            echo '{"members":[{"id":"mem_7","email":"pat@example.test","name":"Pat","circle":"crew","status":"active","mutual":true}],"stale":false}'
        else
            echo '{"members":[],"stale":false}'
        fi ;;
    "profile show --json") echo '{"profile":{"id":"customer-id"}}' ;;
    "profile show pat@example.test --json") echo '{"profile":{"id":"dev-id"}}' ;;
    "gh repo view team/bikes --json visibility") echo '{"visibility":"PUBLIC"}' ;;
    "gh api repos/team/bikes") echo '{"id":10,"default_branch":"main","private":false}' ;;
    "gh api users/pat-dev") echo '{"id":20}' ;;
    "gh api repos/team/bikes/collaborators/pat-dev/permission") echo '{"permission":"read","role_name":"read"}' ;;
    *) echo "unexpected call: $*" >&2; exit 42 ;;
esac
`

func secondRoundRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	if err := os.WriteFile(r.door, []byte(secondRoundDoor), 0o700); err != nil {
		t.Fatal(err)
	}
	return r
}

func secondRoundCreate(t *testing.T, r *rig, sprint string) {
	t.Helper()
	if out, code := r.run("job", "create", sprint, "--min", "400", "--max", "800", "--app", "bikes", "--team", "team", "--circle", "crew", "--summary", "Fix imports"); code != 0 {
		t.Fatalf("create %s: %s", sprint, out)
	}
	if out, code := r.run("job", "post", sprint, "--venue", "directory"); code != 0 {
		t.Fatalf("post %s: %s", sprint, out)
	}
}

func secondRoundAward(t *testing.T, r *rig, sprint string) (string, int) {
	t.Helper()
	return r.run("job", "award", sprint, "--bidder", "pat", "--email", "pat@example.test", "--amount", "600")
}

func TestSecondRoundAwardSkipsInvite(t *testing.T) {
	r := secondRoundRig(t)
	secondRoundCreate(t, r, "926")
	if out, code := secondRoundAward(t, r, "926"); code != 0 {
		t.Fatalf("round 1 award: %d %s", code, out)
	}
	if calls := readLog(t, r); strings.Count(calls, "member\tinvite\tpat@example.test") != 1 {
		t.Fatalf("round 1 must invite once: %s", calls)
	}
	secondRoundCreate(t, r, "927")
	out, code := secondRoundAward(t, r, "927")
	if code != 0 || !strings.Contains(out, "already an active member") {
		t.Fatalf("round 2 award: %d %s", code, out)
	}
	calls := readLog(t, r)
	if !strings.Contains(calls, "member\tls\t--circle\tcrew\t--json") {
		t.Fatalf("award did not read the circle: %s", calls)
	}
	if strings.Contains(calls, "member\tinvite") {
		t.Fatalf("round 2 re-invited: %s", calls)
	}
	if !strings.Contains(calls, "sprint\tbudget\tbid\t927") {
		t.Fatalf("award not recorded: %s", calls)
	}
}

func TestSecondRoundOnboardReusesTerms(t *testing.T) {
	r := secondRoundRig(t)
	secondRoundCreate(t, r, "926")
	if out, code := secondRoundAward(t, r, "926"); code != 0 {
		t.Fatalf("round 1 award: %d %s", code, out)
	}
	full := []string{"job", "onboard", "926", "--account", "dev-id", "--deadline", "2035-01-01T00:00:00Z", "--checks", "verification@99", "--repository", "team/bikes", "--github", "pat-dev", "--consent"}
	if out, code := r.run(full...); code != 0 {
		t.Fatalf("round 1 onboard: %d %s", code, out)
	}
	readLog(t, r)
	secondRoundCreate(t, r, "927")
	if out, code := secondRoundAward(t, r, "927"); code != 0 {
		t.Fatalf("round 2 award: %d %s", code, out)
	}
	out, code := r.run("job", "onboard", "927", "--deadline", "2035-02-01T00:00:00Z", "--consent")
	if code != 0 {
		t.Fatalf("round 2 onboard: %d %s", code, out)
	}
	for _, want := range []string{"team/bikes", "pat-dev", "dev-id", "verification@99", "926"} {
		if !strings.Contains(out, want) {
			t.Fatalf("reused terms hide %q: %s", want, out)
		}
	}
	calls := readLog(t, r)
	if !strings.Contains(calls, "sprint\tbudget\tonboard\t927") || !strings.Contains(calls, "--deadline\t2035-02-01T00:00:00Z") {
		t.Fatalf("round 2 terms not recorded: %s", calls)
	}
	if strings.Count(calls, "gh\tapi\trepos/team/bikes\n") != 1 || strings.Count(calls, "gh\tapi\tusers/pat-dev\n") != 1 {
		t.Fatalf("GitHub IDs not pinned afresh: %s", calls)
	}
	secondRoundCreate(t, r, "928")
	if out, code := secondRoundAward(t, r, "928"); code != 0 {
		t.Fatalf("round 3 award: %d %s", code, out)
	}
	if out, code := r.run("job", "onboard", "928", "--deadline", "2035-03-01T00:00:00Z"); code == 0 || !strings.Contains(out, "--consent") {
		t.Fatalf("consent not required: %d %s", code, out)
	}
	if out, code := r.run("job", "onboard", "928", "--consent"); code == 0 || !strings.Contains(out, "--deadline") {
		t.Fatalf("deadline not required: %d %s", code, out)
	}
	if calls := readLog(t, r); strings.Contains(calls, "sprint\tbudget\tonboard\t928") {
		t.Fatalf("refused onboard recorded terms: %s", calls)
	}
}

// The same reuse must work when the jobs folder path holds a space:
// the scan must not split paths at whitespace.
func TestSecondRoundOnboardReusesTermsWithSpaceInPath(t *testing.T) {
	r := secondRoundRig(t)
	spaced := filepath.Join(r.home, "my home")
	if err := os.MkdirAll(spaced, 0o755); err != nil {
		t.Fatal(err)
	}
	r.home = spaced
	r.door = filepath.Join(spaced, "door")
	r.log = filepath.Join(spaced, "calls")
	if err := os.WriteFile(r.door, []byte(secondRoundDoor), 0o700); err != nil {
		t.Fatal(err)
	}
	secondRoundCreate(t, r, "926")
	if out, code := secondRoundAward(t, r, "926"); code != 0 {
		t.Fatalf("round 1 award: %d %s", code, out)
	}
	full := []string{"job", "onboard", "926", "--account", "dev-id", "--deadline", "2035-01-01T00:00:00Z", "--checks", "verification@99", "--repository", "team/bikes", "--github", "pat-dev", "--consent"}
	if out, code := r.run(full...); code != 0 {
		t.Fatalf("round 1 onboard: %d %s", code, out)
	}
	secondRoundCreate(t, r, "927")
	if out, code := secondRoundAward(t, r, "927"); code != 0 {
		t.Fatalf("round 2 award: %d %s", code, out)
	}
	out, code := r.run("job", "onboard", "927", "--deadline", "2035-02-01T00:00:00Z", "--consent")
	if code != 0 {
		t.Fatalf("round 2 onboard with a space in the jobs path: %d %s", code, out)
	}
	for _, want := range []string{"team/bikes", "pat-dev", "dev-id", "verification@99", "926"} {
		if !strings.Contains(out, want) {
			t.Fatalf("reused terms hide %q: %s", want, out)
		}
	}
}

func secondRoundFullOnboard(t *testing.T, r *rig, sprint, deadline string) {
	t.Helper()
	full := []string{"job", "onboard", sprint, "--account", "dev-id", "--deadline", deadline, "--checks", "verification@99", "--repository", "team/bikes", "--github", "pat-dev", "--consent"}
	if out, code := r.run(full...); code != 0 {
		t.Fatalf("onboard %s: %d %s", sprint, code, out)
	}
}

// Javier's review finding: after onboarding rounds 1 and 2, `job update`
// on the older job rewrites its file, so newest-file-mtime wrongly points
// at round 1. Reuse must follow recorded onboarding order instead.
func TestSecondRoundOnboardIgnoresUnrelatedSave(t *testing.T) {
	r := secondRoundRig(t)
	secondRoundCreate(t, r, "936")
	if out, code := secondRoundAward(t, r, "936"); code != 0 {
		t.Fatalf("round 1 award: %d %s", code, out)
	}
	secondRoundFullOnboard(t, r, "936", "2035-01-01T00:00:00Z")
	secondRoundCreate(t, r, "937")
	if out, code := secondRoundAward(t, r, "937"); code != 0 {
		t.Fatalf("round 2 award: %d %s", code, out)
	}
	secondRoundFullOnboard(t, r, "937", "2035-02-01T00:00:00Z")
	if out, code := r.run("job", "update", "936", "--summary", "Fix imports, round 1 note"); code != 0 {
		t.Fatalf("update round 1: %d %s", code, out)
	}
	// The unrelated save rewrote the older job file; pin its mtime past
	// the newer job so the test does not depend on timestamp granularity.
	jobs := filepath.Join(r.home, ".bashy", "paid-work", "jobs")
	older := filepath.Join(jobs, "936.env")
	newer, err := os.Stat(filepath.Join(jobs, "937.env"))
	if err != nil {
		t.Fatal(err)
	}
	past := newer.ModTime().Add(time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}
	secondRoundCreate(t, r, "938")
	if out, code := secondRoundAward(t, r, "938"); code != 0 {
		t.Fatalf("round 3 award: %d %s", code, out)
	}
	out, code := r.run("job", "onboard", "938", "--deadline", "2035-03-01T00:00:00Z", "--consent")
	if code != 0 {
		t.Fatalf("round 3 onboard: %d %s", code, out)
	}
	if !strings.Contains(out, "reusing terms from sprint 937") {
		t.Fatalf("round 3 reused the wrong source: %s", out)
	}
}

// stripOnboardSeq drops the recorded onboarding order from a job file, as
// jobs onboarded before the order record existed carry none.
func stripOnboardSeq(t *testing.T, r *rig, sprint string) {
	t.Helper()
	path := filepath.Join(r.home, ".bashy", "paid-work", "jobs", sprint+".env")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "job_onboard_seq=") {
			continue
		}
		kept = append(kept, line)
	}
	if err := os.WriteFile(path, []byte(strings.Join(kept, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Two jobs without a recorded order are an ambiguous source: onboarding
// must refuse to guess and ask for explicit terms.
func TestSecondRoundOnboardAmbiguousSourceAsksForTerms(t *testing.T) {
	r := secondRoundRig(t)
	secondRoundCreate(t, r, "946")
	if out, code := secondRoundAward(t, r, "946"); code != 0 {
		t.Fatalf("round 1 award: %d %s", code, out)
	}
	secondRoundFullOnboard(t, r, "946", "2035-01-01T00:00:00Z")
	secondRoundCreate(t, r, "947")
	if out, code := secondRoundAward(t, r, "947"); code != 0 {
		t.Fatalf("round 2 award: %d %s", code, out)
	}
	secondRoundFullOnboard(t, r, "947", "2035-02-01T00:00:00Z")
	stripOnboardSeq(t, r, "946")
	stripOnboardSeq(t, r, "947")
	secondRoundCreate(t, r, "948")
	if out, code := secondRoundAward(t, r, "948"); code != 0 {
		t.Fatalf("round 3 award: %d %s", code, out)
	}
	out, code := r.run("job", "onboard", "948", "--deadline", "2035-03-01T00:00:00Z", "--consent")
	if code == 0 {
		t.Fatalf("ambiguous onboard reused silently: %s", out)
	}
	if !strings.Contains(out, "share the newest") {
		t.Fatalf("ambiguous onboard hides the cause: %s", out)
	}
	if calls := readLog(t, r); strings.Contains(calls, "sprint\tbudget\tonboard\t948") {
		t.Fatalf("ambiguous onboard recorded terms: %s", calls)
	}
}

// One job without a recorded order is unambiguous: its terms still reuse.
func TestSecondRoundOnboardSingleLegacySourceReuses(t *testing.T) {
	r := secondRoundRig(t)
	secondRoundCreate(t, r, "956")
	if out, code := secondRoundAward(t, r, "956"); code != 0 {
		t.Fatalf("round 1 award: %d %s", code, out)
	}
	secondRoundFullOnboard(t, r, "956", "2035-01-01T00:00:00Z")
	stripOnboardSeq(t, r, "956")
	secondRoundCreate(t, r, "957")
	if out, code := secondRoundAward(t, r, "957"); code != 0 {
		t.Fatalf("round 2 award: %d %s", code, out)
	}
	out, code := r.run("job", "onboard", "957", "--deadline", "2035-02-01T00:00:00Z", "--consent")
	if code != 0 {
		t.Fatalf("round 2 onboard: %d %s", code, out)
	}
	if !strings.Contains(out, "reusing terms from sprint 956") {
		t.Fatalf("lone legacy source did not reuse: %s", out)
	}
}
