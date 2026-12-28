package paidwork

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The stand-in accepts only the REST reads and gh merge flags used by the
// contract. Unknown API paths, flags, and --json fields fail closed.
const approvalDoor = `#!/bin/sh
set -u
echo "$*" >> "$FAKE_STATE.audit"
ledger="$FAKE_STATE.ledger"
prstate="$FAKE_STATE.pr"
head=$(cat "$FAKE_STATE.head" 2>/dev/null || printf aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa)
merge=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
case "$1 $2" in
"sprint budget")
 case "$3" in
 show)
  stage=$(cat "$ledger" 2>/dev/null || true)
  delivery=
  if [ -n "$stage" ]; then
   result=; [ "$stage" = observed ] || result=passed
   delivery=\"deliveries\":[{\"story\":\"story123456\",\"state\":\"$stage\",\"base_sha\":\"dddddddddddddddddddddddddddddddddddddddd\",\"base\":\"main\",\"head_sha\":\"$head\",\"pr\":7,\"fork_id\":11,\"repository_id\":10,\"author_id\":20,\"check_result\":\"$result\",\"merge_commit\":\"$merge\"}],
  fi
  status=submitted; [ "$stage" = accepted ] && status=done
  protected='[]'; [ "$FAKE_SCENARIO" != protectedpath ] || protected='["spec.md"]'
  printf '{%s"currency":"USD","contract":true,"owner":"owner-agent","onboarding":{"repository":"fixture/project","repository_id":10,"github":"worker","github_id":20,"checks":"unit@99","protected":%s,"customer":"owner-profile","account":"worker-profile"},"bid":{"venue":"manual"},"stories":[{"story":"story123456","assignee":"worker-agent","status":"%s","price_cents":10000}]}\n' "$delivery" "$protected" "$status" ;;
 delivery)
  case "$4" in observe|checks|intent|merged|outside|accepted|abandon|rebind|preflight) printf '%s\n' "$4" > "$ledger"; [ "$4" = checks ] && printf 'checked\n' > "$ledger"; [ "$4" = observe ] && printf 'observed\n' > "$ledger"; printf '{}\n' ;; *) exit 42 ;; esac ;;
 paid) printf '{}\n' ;;
 *) exit 42 ;;
 esac ;;
"approve request")
 shift 2
 refs=
 while [ "$#" -gt 0 ]; do
  case "$1" in
   --title) title=$2; shift 2 ;;
   --key) key=$2; shift 2 ;;
   --ref) refs="$refs$2
"; shift 2 ;;
   *) shift ;;
  esac
 done
 /usr/bin/python3 -c 'import json,sys; key,title,refs=sys.argv[1:]; title=" ".join(title.split())[:512]; print(json.dumps(dict(key=key,title=title,refs=refs.splitlines(),kind="decision",risk=["money"])))' "$key" "$title" "$refs" > "$FAKE_STATE.$key" ;;
"approve show")
 key=${3#key:}
 [ -f "$FAKE_STATE.$key" ] || exit 1
 case "$FAKE_SCENARIO" in
   approval-pending)
     state=pending; via=human
     [ "$key" != "$(cat "$FAKE_STATE.human-key" 2>/dev/null || true)" ] || state=allow ;;
   approval-agent) state=allow; via=delegate ;;
   approval-no) state=deny; via=human ;;
   *) state=allow; via=human ;;
 esac
 option=yes; [ "$state" != deny ] || option=no
 printf '{"source":"needs","state":"%s","decision":{"by":"owner","via":"%s","option_id":"%s"},"need":%s}\n' "$state" "$via" "$option" "$(cat "$FAKE_STATE.$key")" ;;
"sprint accept") printf 'accepted\n' > "$ledger"; printf 'accepted\n' ;;
"profile show") case "$3" in --json) printf '{"profile":{"id":"owner-profile"}}\n' ;; *) printf '{"profile":{"id":"worker-profile"}}\n' ;; esac ;;
"member ls") printf '{"members":[{"email":"worker@example.test","circle":"work-apps","status":"active"}]}\n' ;;
"gh api")
 if [ "$3" = -X ]; then
  [ "$#" -eq 9 ] && [ "$4" = PUT ] && [ "$5" = repos/fixture/project/pulls/7/merge ] && [ "$6" = -f ] && [ "$7" = "sha=$head" ] && [ "$8" = -f ] && [ "$9" = merge_method=merge ] || exit 70
  [ "$FAKE_SCENARIO" != pushrace ] || exit 74
  printf 'merged\n' > "$prstate"
  [ "$FAKE_SCENARIO" != lostreply ] || exit 75
  printf '{"merged":true,"sha":"%s"}\n' "$merge"
  exit 0
 fi
 [ "$#" -eq 3 ] || exit 70
 [ "$FAKE_SCENARIO" != githubdown ] || exit 71
 case "$3" in
 user) if [ "$FAKE_SCENARIO" = contractor ]; then printf '{"id":20}\n'; else printf '{"id":30}\n'; fi ;;
 users/worker|user/20) printf '{"id":20,"login":"worker"}\n' ;;
 repos/fixture/project) printf '{"id":10,"default_branch":"main","private":false}\n' ;;
 repos/fixture/project/collaborators/worker/permission) printf '{"permission":"read","role_name":"read"}\n' ;;
 repos/worker/project) if [ "$FAKE_SCENARIO" = wrongfork ]; then printf '{"id":11,"fork":true,"parent":{"id":12},"owner":{"id":20}}\n'; else printf '{"id":11,"fork":true,"parent":{"id":10},"owner":{"id":20}}\n'; fi ;;
 repos/fixture/project/pulls/7)
  state=open; draft=false; merged=false; sha=$head; author=20; base=main
  [ "$FAKE_SCENARIO" != wrongauthor ] || author=21
  [ "$FAKE_SCENARIO" != wrongbase ] || base=other
  [ "$FAKE_SCENARIO" != closed ] || state=closed
  [ "$FAKE_SCENARIO" != draft ] || draft=true
  [ "$FAKE_SCENARIO" != pushafter ] || { [ "$(cat "$ledger" 2>/dev/null || true)" != checked ] || sha=cccccccccccccccccccccccccccccccccccccccc; }
  [ ! -f "$FAKE_STATE.race" ] || sha=cccccccccccccccccccccccccccccccccccccccc
  [ "$(cat "$prstate" 2>/dev/null || true)" != merged ] || { state=closed; merged=true; }
  printf '{"number":7,"state":"%s","draft":%s,"merged":%s,"merge_commit_sha":"%s","merged_at":"2026-01-01T00:00:00Z","merged_by":{"id":30},"user":{"id":%s},"head":{"sha":"%s","repo":{"id":11,"full_name":"worker/project","fork":true,"owner":{"id":20}}},"base":{"sha":"dddddddddddddddddddddddddddddddddddddddd","ref":"%s","repo":{"id":10}}}\n' "$state" "$draft" "$merged" "$merge" "$author" "$sha" "$base" ;;
 repos/fixture/project/commits/$head/check-runs?per_page=100)
  sha=$head; app=99; status=completed; conclusion=success; total=1
  [ "$FAKE_SCENARIO" != wrongsha ] || sha=cccccccccccccccccccccccccccccccccccccccc
  [ "$FAKE_SCENARIO" != wrongsource ] || app=98
  [ "$FAKE_SCENARIO" != pending ] || { status=in_progress; conclusion=; }
  [ "$FAKE_SCENARIO" != failed ] || conclusion=failure
  [ "$FAKE_SCENARIO" != nochecks ] || total=0
  if [ "$total" -eq 0 ]; then printf '{"total_count":0,"check_runs":[]}\n'; else printf '{"total_count":1,"check_runs":[{"name":"unit","head_sha":"%s","status":"%s","conclusion":"%s","app":{"id":%s}}]}\n' "$sha" "$status" "$conclusion" "$app"; fi ;;
 repos/fixture/project/compare/dddddddddddddddddddddddddddddddddddddddd...$head) if [ "$FAKE_SCENARIO" = protected ]; then printf '{"files":[{"filename":".github/workflows/test.yml"}]}\n'; elif [ "$FAKE_SCENARIO" = protectedpath ]; then printf '{"files":[{"filename":"spec.md"}]}\n'; else printf '{"merge_base_commit":{"sha":"dddddddddddddddddddddddddddddddddddddddd"},"files":[{"filename":"src/main.go","status":"modified"}]}\n'; fi ;;
 repos/fixture/project/git/commits/$head|repos/fixture/project/git/commits/dddddddddddddddddddddddddddddddddddddddd)
  sha=${3##*/}; printf '{"sha":"%s","tree":{"sha":"%s"}}\n' "$sha" "$sha" ;;
 repos/fixture/project/git/trees/$head?recursive=1|repos/fixture/project/git/trees/dddddddddddddddddddddddddddddddddddddddd?recursive=1)
  sha=${3##*/}; sha=${sha%%\?*}
  printf '{"sha":"%s","truncated":false,"tree":[{"path":"src/main.go","mode":"100644","type":"blob"}]}\n' "$sha" ;;
 repos/fixture/project/git/commits/$merge) parent=$head; [ "$FAKE_SCENARIO" != wrongparent ] || parent=cccccccccccccccccccccccccccccccccccccccc; printf '{"sha":"%s","parents":[{"sha":"dddddddddddddddddddddddddddddddddddddddd"},{"sha":"%s"}]}\n' "$merge" "$parent" ;;
 *) exit 72 ;;
 esac ;;
"gh pr")
 [ "$#" -eq 9 ] && [ "$3" = merge ] && [ "$4" = 7 ] && [ "$5" = --repo ] && [ "$6" = fixture/project ] && [ "$7" = --merge ] && [ "$8" = --match-head-commit ] && [ "$9" = "$head" ] || exit 73
 [ "$FAKE_SCENARIO" != pushrace ] || exit 74
 printf 'merged\n' > "$prstate"
 [ "$FAKE_SCENARIO" != lostreply ] || exit 75
 printf 'merged\n' ;;
"gh repo") [ "$#" -eq 6 ] && [ "$3" = view ] && [ "$5" = --json ] && [ "$6" = visibility ] || exit 76; printf '{"visibility":"PUBLIC"}\n' ;;
*) exit 79 ;;
esac
`

func approvalRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.state = filepath.Join(r.home, "approval")
	if err := os.WriteFile(r.door, []byte(approvalDoor), 0o700); err != nil {
		t.Fatal(err)
	}
	job := filepath.Join(r.home, ".bashy", "paid-work", "jobs")
	if err := os.MkdirAll(job, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(job, "1.env"), []byte("job_sprint=1\njob_email=worker@example.test\njob_circle=work-apps\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestApprovalFirstRunCheckApprovePay(t *testing.T) {
	r := approvalRig(t)
	for _, args := range [][]string{{"job", "check", "1", "story123456", "--pr", "7"}, {"job", "approve", "1", "story123456", "--reviewed", strings.Repeat("a", 40)}, {"job", "pay", "1", "story123456", "--ref", "receipt"}} {
		out, code := r.run(args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, out)
		}
	}
}

func TestApprovalRejectsUntrustedGitHubStates(t *testing.T) {
	for _, scenario := range []string{"wrongauthor", "wrongfork", "wrongbase", "closed", "draft", "wrongsha", "wrongsource", "pending", "failed", "nochecks", "githubdown"} {
		t.Run(scenario, func(t *testing.T) {
			r := approvalRig(t)
			r.scenario = scenario
			out, code := r.run("job", "check", "1", "story123456", "--pr", "7")
			if code == 0 || !strings.Contains(out, "paid-work:") {
				t.Fatalf("accepted %s: %d %s", scenario, code, out)
			}
		})
	}
}

func TestEveryApprovalNeedsExactOwnerReview(t *testing.T) {
	r := approvalRig(t)
	if out, code := r.run("job", "check", "1", "story123456", "--pr", "7"); code != 0 || !strings.Contains(out, "https://github.com/fixture/project/pull/7") || !strings.Contains(out, "src/main.go") {
		t.Fatalf("check: %d %s", code, out)
	}
	for _, args := range [][]string{{"job", "approve", "1", "story123456"}, {"job", "approve", "1", "story123456", "--reviewed", strings.Repeat("c", 40)}} {
		out, code := r.run(args...)
		if code == 0 || !strings.Contains(out, "src/main.go") || !strings.Contains(out, "--reviewed") {
			t.Fatalf("review guard: %d %s", code, out)
		}
	}
}

func TestApprovalRejectsPushAfterCheck(t *testing.T) {
	r := approvalRig(t)
	if out, code := r.run("job", "check", "1", "story123456", "--pr", "7"); code != 0 {
		t.Fatalf("check: %s", out)
	}
	r.scenario = "pushafter"
	if out, code := r.run("job", "approve", "1", "story123456", "--reviewed", strings.Repeat("a", 40)); code == 0 || !strings.Contains(out, "changed after check") {
		t.Fatalf("approved changed head: %d %s", code, out)
	}
}

func TestApprovalReconcilesLostMergeReply(t *testing.T) {
	r := approvalRig(t)
	if out, code := r.run("job", "check", "1", "story123456", "--pr", "7"); code != 0 {
		t.Fatalf("check: %s", out)
	}
	r.scenario = "lostreply"
	if out, code := r.run("job", "approve", "1", "story123456", "--reviewed", strings.Repeat("a", 40)); code != 0 {
		t.Fatalf("lost reply: %d %s", code, out)
	}
	if out, code := r.run("job", "approve", "1", "story123456", "--reviewed", strings.Repeat("a", 40)); code != 0 {
		t.Fatalf("reconcile retry: %d %s", code, out)
	}
}

func TestApprovalStopsOnMergeRaceOrInvalidProof(t *testing.T) {
	for _, scenario := range []string{"pushrace", "contractor", "wrongparent"} {
		t.Run(scenario, func(t *testing.T) {
			r := approvalRig(t)
			if out, code := r.run("job", "check", "1", "story123456", "--pr", "7"); code != 0 {
				t.Fatalf("check: %s", out)
			}
			r.scenario = scenario
			if out, code := r.run("job", "approve", "1", "story123456", "--reviewed", strings.Repeat("a", 40)); code == 0 {
				t.Fatalf("approved %s: %s", scenario, out)
			}
		})
	}
}

func TestGhStandInRejectsUnknownInputs(t *testing.T) {
	r := approvalRig(t)
	for _, args := range [][]string{{"gh", "api", "user", "--unknown"}, {"gh", "repo", "view", "fixture/project", "--json", "madeUpField"}, {"gh", "pr", "merge", "7", "--repo", "fixture/project", "--squash", "--match-head-commit", strings.Repeat("a", 40)}} {
		cmd := exec.Command(r.door, args...)
		cmd.Env = []string{"FAKE_STATE=" + r.state, "FAKE_SCENARIO="}
		if err := cmd.Run(); err == nil {
			t.Fatalf("accepted unsupported gh invocation: %q", args)
		}
	}
}

func TestApprovalDoesNotPretendReceiptInDryRun(t *testing.T) {
	r := approvalRig(t)
	if out, code := r.run("job", "check", "1", "story123456", "--pr", "7", "--dry-run"); code == 0 || !strings.Contains(out, "--dry-run is unavailable") {
		t.Fatalf("dry-run check: %d %s", code, out)
	}
	if _, err := os.Stat(r.state + ".ledger"); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote ledger: %v", err)
	}
}

func TestNewCheckedCommitNeedsItsOwnApproval(t *testing.T) {
	r := approvalRig(t)
	r.scenario = "approval-pending"
	if out, code := check(t, r); code != 0 {
		t.Fatal(out)
	}
	out, code := approve(t, r)
	_, key, ok := strings.Cut(out, "(key:")
	if code != 6 || !ok {
		t.Fatalf("expected first approval: %d %s", code, out)
	}
	key, _, _ = strings.Cut(key, ")")
	next := strings.Repeat("c", 40)
	for suffix, value := range map[string]string{".human-key": key, ".head": next} {
		if err := os.WriteFile(r.state+suffix, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, code := check(t, r); code != 0 {
		t.Fatal(out)
	}
	out, code = r.run("job", "approve", "1", "story123456", "--reviewed", next)
	if code != 6 || strings.Contains(out, key) || !strings.Contains(out, "(key:paid-work-") {
		t.Fatalf("expected new approval: %d %s", code, out)
	}
	if _, err := os.Stat(r.state + ".pr"); !os.IsNotExist(err) {
		t.Fatal("merged a new commit using approval for the previous commit")
	}
}
