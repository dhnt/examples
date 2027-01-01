package paidwork

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestCreateAndContractorApplyRequireCheckedDeliveryLedger(t *testing.T) {
	for _, args := range [][]string{
		{"job", "create", "926", "--min", "5", "--max", "10", "--app", "bikes", "--team", "crew", "--summary", "Fix imports"},
		{"work", "apply", "owner/crew", "-m", "I can help"},
	} {
		r := newRig(t)
		old := strings.Replace(fakeDoor, `case "$1 $2" in`, `case "$1 $2 $3" in
    "sprint budget capabilities") printf '{"checked_delivery":false}\n'; exit 0 ;;
esac
case "$1 $2" in`, 1)
		if err := os.WriteFile(r.door, []byte(old), 0700); err != nil {
			t.Fatal(err)
		}
		out, code := r.run(args...)
		if code == 0 || !strings.Contains(out, "update bashy") || !strings.Contains(out, "release newer than v1.0.0-rc.63") {
			t.Fatalf("%v: %d %s", args, code, out)
		}
		if calls := readLog(t, r); strings.Contains(calls, "budget\tset") || strings.Contains(calls, "group\tapply") {
			t.Fatalf("side effect before capability check: %s", calls)
		}
	}
}

func TestDetachedAgentCapabilityCheckSurfacesAttributionError(t *testing.T) {
	r := newRig(t)
	detached := strings.Replace(fakeDoor, `case "$1 $2" in`, `case "$1 $2 $3" in
    "sprint budget capabilities")
        printf 'bashy sprint: unattributed agent session: an agent id is required\n' >&2
        exit 2 ;;
esac
case "$1 $2" in`, 1)
	if err := os.WriteFile(r.door, []byte(detached), 0700); err != nil {
		t.Fatal(err)
	}
	out, code := r.run("work", "apply", "owner/crew", "-m", "I can help")
	if code != 2 || !strings.Contains(out, "unattributed agent session") || strings.Contains(out, "release newer than v1.0.0-rc.63") {
		t.Fatalf("expected unattributed session error without version misreport: code=%d out=%s", code, out)
	}
	if calls := readLog(t, r); strings.Contains(calls, "group\tapply") {
		t.Fatalf("side effect after unattributed session refusal: %s", calls)
	}
}

func TestOrdinarySourceAndTestsArePlainAcrossLanguages(t *testing.T) {
	plain := []string{"main.go", "tests/unit_test.go", "src/main.py", "lib/widget.ts", "cmd/main.sh", "pkg/x.rs", "internal/a.java", "app/main.jsx", "src/config.go", "src/clock.go", "pkg/workflow.go"}
	marked := []string{".github/workflows/test.yml", "ci/test.yml", "Makefile", "Jenkinsfile", "CMakeLists.txt", "tasks/release.sh", "package.json", "Package.swift", "Podfile", "go.mod", "package-lock.json", "requirements.txt", "Gemfile", "uv.lock", "gradlew", "scripts/install.sh", "build.sh", "deploy.sh", ".env", "hooks/pre-commit", "LICENSE", "SECURITY.md"}
	r := approvalRig(t)
	var files []map[string]string
	var tree []map[string]string
	for _, p := range append(plain, marked...) {
		file := map[string]string{"filename": p, "status": "modified"}
		if slices.Contains(marked, p) {
			file["sha"] = strings.Repeat("f", 40)
			file["patch"] = "@@ -1 +1 @@\n-old\n+new"
		}
		files = append(files, file)
		tree = append(tree, map[string]string{"path": p, "mode": "100644", "type": "blob"})
	}
	files = append(files, map[string]string{"filename": "src/handler.elm", "status": "modified", "sha": strings.Repeat("f", 40), "patch": "@@ -1 +1 @@\n-old\n+new"})
	tree = append(tree, map[string]string{"path": "src/handler.elm", "mode": "100644", "type": "blob"})
	plain = append(plain, "src/handler.elm")
	files = append(files, map[string]string{"filename": "src/payload.go", "status": "modified", "sha": strings.Repeat("e", 40)})
	tree = append(tree, map[string]string{"path": "src/payload.go", "mode": "100644", "type": "blob"})
	marked = append(marked, "src/payload.go")
	fileJSON, _ := json.Marshal(map[string]any{"merge_base_commit": map[string]string{"sha": strings.Repeat("d", 40)}, "files": files})
	treeJSON, _ := json.Marshal(tree)
	door := strings.Replace(approvalDoor, filesLine, filesLine+` printf '%s\n' '`+string(fileJSON)+`'; exit 0 ;; never)`, 1)
	door = strings.Replace(door, `sha=${3##*/}; sha=${sha%%\?*}`, `sha=${3##*/}; sha=${sha%%\?*}; printf '{"sha":"%s","truncated":false,"tree":%s}\n' "$sha" '`+string(treeJSON)+`'; exit 0`, 1)
	if err := os.WriteFile(r.door, []byte(door), 0700); err != nil {
		t.Fatal(err)
	}
	probe := exec.Command(r.door, "gh", "api", "repos/fixture/project/git/trees/"+headA+"?recursive=1")
	probe.Env = append(os.Environ(), "FAKE_STATE="+r.state, "FAKE_SCENARIO=")
	if b, err := probe.CombinedOutput(); err != nil || !strings.Contains(string(b), `"path":"main.go"`) {
		t.Fatalf("tree fixture: %v %s", err, b)
	}
	out, code := check(t, r)
	if code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	for _, p := range plain {
		if strings.Contains(out, `"`+p+`" [confirm file]`) {
			t.Errorf("ordinary path marked: %s: %s", p, out)
		}
	}
	for _, p := range marked {
		if !strings.Contains(out, `"`+p+`" [confirm file]`) {
			t.Errorf("sensitive path plain: %s", p)
		}
	}
}

func TestDeliveryRequestDescribesBothAnswersAndMarksIndividually(t *testing.T) {
	r := approvalRig(t)
	r.scenario = "protected"
	if out, code := check(t, r); code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	if out, code := r.run("job", "approve", "1", "story123456", "--reviewed", headA, "--confirm-file", ".github/workflows/test.yml"); code != 0 {
		t.Fatalf("approve: %d %s", code, out)
	}
	audit, err := os.ReadFile(r.state + ".audit")
	if err != nil {
		t.Fatal(err)
	}
	s := string(audit)
	for _, want := range []string{"--option yes:", "--option no:", "--recommend no", "--ref marked file: .github/workflows/test.yml", "--ref digest:sha256:"} {
		if !strings.Contains(s, want) {
			t.Errorf("request lacks %q: %s", want, s)
		}
	}
}

func TestNoAnswerExplainsHowToChangeIt(t *testing.T) {
	r := approvalRig(t)
	r.scenario = "approval-no"
	if out, code := check(t, r); code != 0 {
		t.Fatalf("check: %d %s", code, out)
	}
	out, code := r.run("job", "approve", "1", "story123456", "--reviewed", headA)
	if code == 0 || !strings.Contains(out, "change its answer to yes") || !strings.Contains(out, "approvals board") {
		t.Fatalf("no answer: %d %s", code, out)
	}
	if audit, _ := os.ReadFile(r.state + ".audit"); strings.Contains(string(audit), "merge_method=merge") {
		t.Fatal("merged after a no answer")
	}
}
