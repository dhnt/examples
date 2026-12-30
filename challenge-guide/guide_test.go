package challengeguide

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Main(args, &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func makeGitRepo(t *testing.T, dir string, commitDate string, extraFile string, extraBody string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("MIT License\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Sample Archive\n\nRun `go test ./...`.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if extraFile != "" {
		if err := os.WriteFile(filepath.Join(dir, extraFile), []byte(extraBody), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitBin := gitBinary()
	if gitBin == "" {
		t.Skip("git binary not found")
	}
	run := func(argv ...string) {
		t.Helper()
		cmd := exec.Command(gitBin, append([]string{"-C", dir}, argv...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Alex Rivera",
			"GIT_AUTHOR_EMAIL=alex@example.com",
			"GIT_COMMITTER_NAME=Alex Rivera",
			"GIT_COMMITTER_EMAIL=alex@example.com",
			"GIT_AUTHOR_DATE="+commitDate,
			"GIT_COMMITTER_DATE="+commitDate,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
	run("init", "-q")
	run("add", ".")
	run("commit", "-qm", "Initial commit")
}

func makeFakeBashy(t *testing.T, dir string) (string, string) {
	t.Helper()
	logFile := filepath.Join(dir, "launches.log")
	fakeBin := filepath.Join(dir, "fake-bashy")
	script := "#!/bin/sh\n" +
		"echo \"$@\" >> " + logFile + "\n" +
		"if [ \"$1\" = \"--bashsharp\" ]; then\n" +
		"  shift\n" +
		"fi\n" +
		"target=\"$1\"\n" +
		"shift\n" +
		"exec /bin/sh \"$target\" \"$@\"\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return fakeBin, logFile
}

func TestSkillHelpAndBadInputs(t *testing.T) {
	code, out, errStr := runCLI(t, "--skill")
	if code != 0 || !strings.Contains(out, "name: challenge-guide") {
		t.Fatalf("--skill failed: code=%d err=%s out=%s", code, errStr, out)
	}

	code, out, _ = runCLI(t, "--help")
	if code != 0 || !strings.Contains(out, "challenge-guide init") {
		t.Fatalf("--help failed: code=%d out=%s", code, out)
	}

	// Untrusted control characters and ANSI sequences are stripped to spaces.
	cleaned := CleanText("Hello\x1b[31m\nWorld\t!\x00$(rm -rf /)")
	if strings.ContainsAny(cleaned, "\n\t\x1b\x00") || !strings.Contains(cleaned, "Hello World !") {
		t.Fatalf("unexpected CleanText result: %q", cleaned)
	}

	// Bad schema and expired deadline checks.
	tmp := t.TempDir()
	badRules := filepath.Join(tmp, "bad.json")
	_ = os.WriteFile(badRules, []byte(`{"schema":"wrong-1","name":"X","prompts":[{"id":"a","title":"A"}]}`), 0o600)
	code, _, errStr = runCLI(t, "init", "--rules", badRules, "--state", filepath.Join(tmp, "s.json"))
	if code != 2 || !strings.Contains(errStr, "challenge-rules-1") {
		t.Fatalf("expected exit 2 for bad schema, got code=%d err=%s", code, errStr)
	}

	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	code, _, errStr = runCLI(t, "init", "--rules", rulesPath, "--state", filepath.Join(tmp, "expired.json"), "--now", "2027-01-19T00:00:00Z")
	if code != 1 || !strings.Contains(errStr, "already closed") {
		t.Fatalf("expected exit 1 for closed challenge, got code=%d err=%s", code, errStr)
	}

	// Forbidden automated publish flags are always refused.
	for _, forbidden := range []string{"--publish", "--sign-in", "--accept-terms", "--auto"} {
		code, _, errStr = runCLI(t, "submit", forbidden)
		if code != 2 || !strings.Contains(errStr, "stops before Submit") {
			t.Fatalf("expected exit 2 for %s, got code=%d err=%s", forbidden, code, errStr)
		}
	}

	// Also accepts challenge-finder's data/<id>.rules.json format seamlessly.
	finderRules := filepath.Join("..", "challenge-finder", "data", "dev-new-year-2026-12-30.rules.json")
	if _, err := os.Stat(finderRules); err == nil {
		code, out, errStr = runCLI(t, "init", "--rules", finderRules, "--state", filepath.Join(tmp, "from-finder.json"), "--now", "2026-12-30T12:00:00-08:00")
		if code != 0 || !strings.Contains(out, "mode:       alone") {
			t.Fatalf("expected finder rules record compatibility, got code=%d err=%s out=%s", code, errStr, out)
		}
	}
}

func TestAloneFullNineStagesAndValidatorGate(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CHALLENGE_GUIDE_DIR", filepath.Join(tmp, "guide-data"))
	t.Setenv("CHALLENGE_GUIDE_NOW", "2026-12-30T12:00:00-08:00")

	fakeBashy, _ := makeFakeBashy(t, tmp)
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", fakeBashy)

	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	statePath := filepath.Join(tmp, "guide-data", "dev-new-year-2026", "state.json")

	// DEV New Year bars teams: --mode team must be refused with exit 2.
	code, _, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", statePath, "--mode", "team")
	if code != 2 || !strings.Contains(errStr, "allows only one individual") {
		t.Fatalf("expected team mode refusal, got code=%d err=%s", code, errStr)
	}

	// Stage 1: init selects alone automatically.
	code, out, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", statePath, "--participants", "Alex Rivera")
	if code != 0 || !strings.Contains(out, "mode:       alone") {
		t.Fatalf("init failed: code=%d err=%s out=%s", code, errStr, out)
	}

	// Simulate remind.bsh marking "ready" in sent + an extra field; SaveState must preserve both.
	rawBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var rawMap map[string]any
	if err := json.Unmarshal(rawBytes, &rawMap); err != nil {
		t.Fatal(err)
	}
	rawMap["sent"] = []string{"ready"}
	rawMap["remind_custom_tag"] = "kept"
	patched, _ := json.Marshal(rawMap)
	_ = os.WriteFile(statePath, patched, 0o600)

	// Proposing ideas before rules confirm is refused.
	code, _, errStr = runCLI(t, "idea", "propose", "--state", statePath, "--prompt", "build-your-2026-archive", "--title", "T", "--summary", "S")
	if code != 2 || !strings.Contains(errStr, "rules confirm") {
		t.Fatalf("expected rules confirm gate, got code=%d err=%s", code, errStr)
	}

	code, _, errStr = runCLI(t, "rules", "confirm", "--state", statePath, "--by", "Alex Rivera", "--note", "18+, eligible jurisdiction, solo work")
	if code != 0 {
		t.Fatalf("rules confirm failed: %s", errStr)
	}

	// Unknown prompt is refused.
	code, _, errStr = runCLI(t, "idea", "propose", "--state", statePath, "--prompt", "nonexistent", "--title", "T", "--summary", "S")
	if code != 2 || !strings.Contains(errStr, "not in rules.json") {
		t.Fatalf("expected unknown prompt refusal, got code=%d err=%s", code, errStr)
	}

	// Stage 2: propose 3 ideas in alone mode.
	for _, tc := range []struct {
		id, title string
		rec       bool
	}{
		{"1", "Weekly Digest Vault", false},
		{"2", "Approval-Gated Year Ledger", true},
		{"3", "Milestone Postcard Timeline", false},
	} {
		args := []string{"idea", "propose", "--state", statePath, "--id", tc.id,
			"--prompt", "build-your-2026-archive",
			"--title", tc.title,
			"--summary", "Local-first archive card generator with explicit item review.",
			"--public-data", "none without owner approval",
			"--days", "4",
		}
		if tc.rec {
			args = append(args, "--recommend")
		}
		if code, _, errStr = runCLI(t, args...); code != 0 {
			t.Fatalf("idea propose %s failed: %s", tc.id, errStr)
		}
	}

	// No plan/build transition before person chooses an idea!
	code, _, errStr = runCLI(t, "plan", "set", "--state", statePath, "--ready-on", "2027-01-14")
	if code != 2 || !strings.Contains(errStr, "no idea is chosen yet") {
		t.Fatalf("expected choice gate before plan, got code=%d err=%s", code, errStr)
	}

	code, _, errStr = runCLI(t, "idea", "choose", "--state", statePath, "--id", "2")
	if code != 0 {
		t.Fatalf("idea choose failed: %s", errStr)
	}

	// Stage 3: plan set with .ics calendar fallback.
	icsPath := filepath.Join(tmp, "reminders.ics")
	code, _, errStr = runCLI(t, "plan", "set", "--state", statePath, "--ready-on", "2027-01-14", "--fallback", "Ship static HTML export if chart filter slips", "--ics", icsPath, "--tz", "America/Los_Angeles")
	if code != 0 {
		t.Fatalf("plan set failed: %s", errStr)
	}
	icsData, err := os.ReadFile(icsPath)
	if err != nil || !strings.Contains(string(icsData), "BEGIN:VCALENDAR") || !strings.Contains(string(icsData), "ends-3d") {
		t.Fatalf("expected valid .ics file, err=%v data=%s", err, string(icsData))
	}

	// Stage 4: build check rejects pre-window git repo and secret leaks, then passes clean repo.
	oldRepo := filepath.Join(tmp, "old-repo")
	makeGitRepo(t, oldRepo, "2026-12-25T10:00:00-08:00", "main.go", "package main\n")
	code, _, errStr = runCLI(t, "build", "check", "--state", statePath, "--repo-dir", oldRepo, "--prior-work", "bashy", "--fresh-clone-ok")
	if code != 1 || !strings.Contains(errStr, "predates official start") {
		t.Fatalf("expected pre-window commit failure, got code=%d err=%s", code, errStr)
	}

	dirtyRepo := filepath.Join(tmp, "dirty-repo")
	makeGitRepo(t, dirtyRepo, "2026-12-30T10:30:00-08:00", "config.txt", "path=/Users/alexsecret/private\n")
	code, _, errStr = runCLI(t, "build", "check", "--state", statePath, "--repo-dir", dirtyRepo, "--prior-work", "bashy", "--fresh-clone-ok")
	if code != 1 || !strings.Contains(errStr, "home directory path") {
		t.Fatalf("expected private path scan failure, got code=%d err=%s", code, errStr)
	}

	cleanRepo := filepath.Join(tmp, "clean-repo")
	makeGitRepo(t, cleanRepo, "2026-12-30T10:30:00-08:00", "main.go", "package main\nfunc main() {}\n")
	code, _, errStr = runCLI(t, "build", "check", "--state", statePath,
		"--repo-dir", cleanRepo,
		"--repo-url", "https://github.com/alex-example/archive-2026",
		"--prior-work", "bashy runtime (MIT, pre-existing)",
		"--fresh-clone-ok")
	if code != 0 {
		t.Fatalf("clean build check failed: %s", errStr)
	}

	// Stage 5: demo requires --rough-approved and public https:// link (or file).
	code, _, errStr = runCLI(t, "demo", "set", "--state", statePath, "--url", "https://demo.example.com/archive-2026")
	if code != 2 || !strings.Contains(errStr, "--rough-approved") {
		t.Fatalf("expected --rough-approved gate, got code=%d err=%s", code, errStr)
	}
	code, _, errStr = runCLI(t, "demo", "set", "--state", statePath, "--rough-approved", "--url", "http://localhost:8080/demo")
	if code != 2 || !strings.Contains(errStr, "https://") {
		t.Fatalf("expected localhost demo URL rejection, got code=%d err=%s", code, errStr)
	}
	code, _, errStr = runCLI(t, "demo", "set", "--state", statePath, "--rough-approved", "--url", "https://demo.example.com/archive-2026")
	if code != 0 {
		t.Fatalf("demo set failed: %s", errStr)
	}

	// Stage 6: write init scaffolds post.md with zero HTML comments; write done advances to validate.
	entryDir := filepath.Join(tmp, "entry")
	code, _, errStr = runCLI(t, "write", "init", "--state", statePath, "--entry-dir", entryDir)
	if code != 0 {
		t.Fatalf("write init failed: %s", errStr)
	}
	postBytes, err := os.ReadFile(filepath.Join(entryDir, "post.md"))
	if err != nil {
		t.Fatal(err)
	}
	postText := string(postBytes)
	if strings.Contains(postText, "<!--") || !strings.Contains(postText, "## What I Built") || !strings.Contains(postText, "newyearchallenge") {
		t.Fatalf("unexpected scaffolded post.md:\n%s", postText)
	}
	code, _, errStr = runCLI(t, "write", "done", "--state", statePath)
	if code != 0 {
		t.Fatalf("write done failed: %s", errStr)
	}

	// Stage 7 & 8: Submit MUST NOT be offered before validator passes!
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", filepath.Join(tmp, "missing-validate.bsh"))
	code, _, errStr = runCLI(t, "validate", "--state", statePath)
	if code != 1 || !strings.Contains(errStr, "validator script not found") {
		t.Fatalf("expected missing validator failure, got code=%d err=%s", code, errStr)
	}
	code, _, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 1 || !strings.Contains(errStr, "Submit is NOT offered") {
		t.Fatalf("submit must be locked when validator missing, got code=%d err=%s", code, errStr)
	}

	// Failing stand-in validator (1 missing line, exit 1).
	valScript := filepath.Join(tmp, "standin-validate.bsh")
	_ = os.WriteFile(valScript, []byte("#!/bin/sh\necho 'DEV New Year Challenge'\necho 'ok date: 18 days left'\necho 'missing tags: add newyearchallenge'\necho '1 ok, 1 missing, 0 you must check'\nexit 1\n"), 0o755)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", valScript)
	code, _, _ = runCLI(t, "validate", "--state", statePath)
	if code != 1 {
		t.Fatalf("expected exit 1 on validator missing line, got %d", code)
	}
	code, _, _ = runCLI(t, "submit", "--state", statePath)
	if code != 1 {
		t.Fatalf("submit must remain locked when validator fails")
	}

	// Passing stand-in validator (0 missing, 2 you must check, exit 0) — still locked until confirm-person!
	_ = os.WriteFile(valScript, []byte("#!/bin/sh\necho 'DEV New Year Challenge'\necho 'ok date: 18 days left'\necho 'ok tags: newyearchallenge'\necho 'you must check: age — only you can say you are 18 or older'\necho 'you must check: terms — only you accept the rules pages'\necho '2 ok, 0 missing, 2 you must check'\nexit 0\n"), 0o755)
	code, _, errStr = runCLI(t, "validate", "--state", statePath)
	if code != 0 {
		t.Fatalf("expected exit 0 on passing validator, got code=%d err=%s", code, errStr)
	}
	code, _, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 1 || !strings.Contains(errStr, "confirm-person") {
		t.Fatalf("submit must wait for confirm-person, got code=%d err=%s", code, errStr)
	}

	// Confirm person gates -> submit unlocks and STOPS before publishing.
	code, _, errStr = runCLI(t, "confirm-person", "--state", statePath)
	if code != 0 {
		t.Fatalf("confirm-person failed: %s", errStr)
	}
	code, out, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 0 || !strings.Contains(out, "STOP: person-only step") {
		t.Fatalf("submit handoff failed: code=%d err=%s out=%s", code, errStr, out)
	}

	// Editing post.md after validation immediately invalidates the hash and locks Submit again!
	_ = os.WriteFile(filepath.Join(entryDir, "post.md"), append(postBytes, []byte("\nExtra unvalidated sentence.\n")...), 0o600)
	code, _, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 1 || !strings.Contains(errStr, "out of date") {
		t.Fatalf("expected stale hash lock after editing post.md, got code=%d err=%s", code, errStr)
	}

	// Re-validate + confirm-person unlocks Submit again.
	code, _, errStr = runCLI(t, "validate", "--confirm-person", "--state", statePath)
	if code != 0 {
		t.Fatalf("re-validate failed: %s", errStr)
	}

	// Person publishes in browser and records URL -> submitted=true, moves to look back.
	code, _, errStr = runCLI(t, "record-submitted", "--state", statePath, "--url", "https://dev.to/alex-example/archive-2026-entry", "--side-forms-done")
	if code != 0 {
		t.Fatalf("record-submitted failed: %s", errStr)
	}

	// Stage 9: look back + resumable status --json + verify remind.bsh fields were preserved!
	kbFile := filepath.Join(tmp, "kb-note.md")
	code, _, errStr = runCLI(t, "look-back", "--state", statePath,
		"--lesson", "Fresh-clone check caught an undocumented flag before demo recording.",
		"--repair", "Added post_sha256 staleness guard before Submit.",
		"--kb-note", kbFile)
	if code != 0 {
		t.Fatalf("look-back failed: %s", errStr)
	}

	code, statusJSON, errStr := runCLI(t, "status", "--state", statePath, "--json")
	if code != 0 {
		t.Fatalf("status --json failed: %s", errStr)
	}
	var parsedStatus map[string]any
	if err := json.Unmarshal([]byte(statusJSON), &parsedStatus); err != nil {
		t.Fatal(err)
	}
	if parsedStatus["stage"] != "look back" {
		t.Fatalf("expected stage look back, got %v", parsedStatus["stage"])
	}

	// Verify state.json kept remind.bsh's `sent: ["ready"]` and custom key!
	finalRaw, _ := os.ReadFile(statePath)
	var finalMap map[string]any
	_ = json.Unmarshal(finalRaw, &finalMap)
	if finalMap["remind_custom_tag"] != "kept" {
		t.Fatalf("expected custom field preserved in state.json, got %v", finalMap["remind_custom_tag"])
	}
	sentArr, _ := finalMap["sent"].([]any)
	if len(sentArr) != 1 || sentArr[0] != "ready" {
		t.Fatalf("expected sent=[\"ready\"] preserved, got %v", finalMap["sent"])
	}
	if finalMap["submitted"] != true {
		t.Fatalf("expected submitted=true, got %v", finalMap["submitted"])
	}
}

func TestTeamWorkflowTieRunoffAndExistingExamples(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CHALLENGE_GUIDE_NOW", "2026-12-30T15:00:00Z")

	// Create stand-in sibling examples directory to verify in-place launch without copying.
	exDir := filepath.Join(tmp, "examples")
	for _, rel := range []string{
		"challenge-finder/challenge-finder.bsh",
		"brainstorm/brainstorm.bsh",
		"whiteboard/whiteboard.bsh",
		"team-space/team-space.bsh",
		"film/film.bsh",
		"video/video.sh",
		"demo-queue/demo-queue.bsh",
		"founder-bootcamp/bootcamp.bsh",
	} {
		full := filepath.Join(exDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o700)
		body := "#!/bin/sh\necho \"ran " + filepath.Base(rel) + " $*\"\n"
		if strings.HasSuffix(rel, "brainstorm.bsh") {
			body = "#!/bin/sh\nif [ \"$1\" = \"backup\" ]; then echo \"" + filepath.Join(tmp, "brainstorm-snap-01") + "\"; else echo \"session-ok $*\"; fi\n"
		}
		_ = os.WriteFile(full, []byte(body), 0o755)
	}
	t.Setenv("CHALLENGE_GUIDE_EXAMPLES_DIR", exDir)
	fakeBashy, launchLog := makeFakeBashy(t, tmp)
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", fakeBashy)

	rulesPath := filepath.Join("testdata", "team-civic-hack.rules.json")
	statePath := filepath.Join(tmp, "team-state", "state.json")

	// 4 fictitious participants -> automatically selects team mode.
	code, out, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", statePath,
		"--participants", "Maya Chen,Leo Park,Priya Nair,Sam Ortiz")
	if code != 0 || !strings.Contains(out, "mode:       team") {
		t.Fatalf("team init failed: code=%d err=%s out=%s", code, errStr, out)
	}
	code, _, errStr = runCLI(t, "rules", "confirm", "--state", statePath, "--by", "Maya Chen")
	if code != 0 {
		t.Fatalf("team rules confirm failed: %s", errStr)
	}

	// Start brainstorm via team-setup and verify launch of other sibling examples without copying.
	code, out, errStr = runCLI(t, "team-setup", "--state", statePath, "--start-brainstorm")
	if code != 0 || !strings.Contains(out, "active brainstorm session") {
		t.Fatalf("team-setup failed: code=%d err=%s out=%s", code, errStr, out)
	}
	for _, tool := range []string{"challenge-finder", "whiteboard", "film", "video", "demo-queue", "founder-bootcamp"} {
		code, _, errStr = runCLI(t, "launch", tool, "--help")
		if code != 0 {
			t.Fatalf("launch %s failed: %s", tool, errStr)
		}
	}
	code, _, errStr = runCLI(t, "team-backup", "--state", statePath)
	if code != 0 {
		t.Fatalf("team-backup failed: %s", errStr)
	}
	logged, _ := os.ReadFile(launchLog)
	for _, want := range []string{"brainstorm.bsh", "challenge-finder.bsh", "whiteboard.bsh", "film.bsh", "video.sh", "demo-queue.bsh", "bootcamp.bsh"} {
		if !strings.Contains(string(logged), want) {
			t.Fatalf("expected in-place launch of %s in log:\n%s", want, string(logged))
		}
	}
	// Verify no example scripts were copied into team-state/.
	entries, _ := os.ReadDir(filepath.Dir(statePath))
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("expected only state.json in state folder (no copied examples), found %d files", len(entries))
	}

	// Private idea proposals by 3 fictitious teammates.
	for _, tc := range []struct{ id, by, title string }{
		{"1", "Maya Chen", "Transit Outage Map"},
		{"2", "Leo Park", "Water Quality Ledger"},
		{"3", "Priya Nair", "Permit Queue Watch"},
	} {
		code, _, errStr = runCLI(t, "idea", "propose", "--state", statePath, "--id", tc.id, "--by", tc.by, "--title", tc.title, "--summary", "Civic data tool")
		if code != 0 {
			t.Fatalf("team propose %s failed: %s", tc.id, errStr)
		}
	}

	// Simultaneous reveal locks idea writing.
	code, _, errStr = runCLI(t, "idea", "reveal", "--state", statePath)
	if code != 0 {
		t.Fatalf("idea reveal failed: %s", errStr)
	}
	code, _, errStr = runCLI(t, "idea", "propose", "--state", statePath, "--by", "Sam Ortiz", "--title", "Late Idea", "--summary", "Too late")
	if code != 2 || !strings.Contains(errStr, "writing is closed") {
		t.Fatalf("expected post-reveal propose refusal, got code=%d err=%s", code, errStr)
	}

	// Duplicate vote for same idea by one person is rejected.
	code, _, errStr = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Maya Chen", "--picks", "1,1")
	if code != 2 || !strings.Contains(errStr, "duplicate vote") {
		t.Fatalf("expected duplicate vote rejection, got code=%d err=%s", code, errStr)
	}

	// Round 1 votes produce a 3-3 tie between ideas 1 and 2 (idea 3 gets 1 vote).
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Maya Chen", "--picks", "1,2")
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Leo Park", "--picks", "2,3")
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Priya Nair", "--picks", "1")
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Sam Ortiz", "--picks", "1,2")

	code, out, errStr = runCLI(t, "idea", "close-vote", "--state", statePath)
	if code != 0 || !strings.Contains(out, "Opened runoff round 2") {
		t.Fatalf("expected tie runoff round 2, got code=%d err=%s out=%s", code, errStr, out)
	}

	// Eliminated idea 3 cannot receive votes in runoff round 2.
	code, _, errStr = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Maya Chen", "--picks", "3")
	if code != 2 || !strings.Contains(errStr, "not eligible in round 2") {
		t.Fatalf("expected eliminated candidate rejection, got code=%d err=%s", code, errStr)
	}

	// Runoff round 2 breaks tie: idea 2 wins 3-1.
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Maya Chen", "--picks", "1")
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Leo Park", "--picks", "2")
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Priya Nair", "--picks", "2")
	_, _, _ = runCLI(t, "idea", "vote", "--state", statePath, "--by", "Sam Ortiz", "--picks", "2")

	code, out, errStr = runCLI(t, "idea", "close-vote", "--state", statePath)
	if code != 0 || !strings.Contains(out, "idea 2 won") {
		t.Fatalf("expected round 2 winner idea 2, got code=%d err=%s out=%s", code, errStr, out)
	}
	code, _, errStr = runCLI(t, "idea", "confirm", "--state", statePath)
	if code != 0 {
		t.Fatalf("idea confirm failed: %s", errStr)
	}

	// Advance through plan & build to verify team demo requires two-device rehearsal (--rehearsed).
	code, _, errStr = runCLI(t, "plan", "set", "--state", statePath, "--ready-on", "2027-01-16",
		"--role", "Maya Chen=data pipeline", "--role", "Leo Park=demo video")
	if code != 0 {
		t.Fatalf("team plan set failed: %s", errStr)
	}
	repoDir := filepath.Join(tmp, "team-repo")
	makeGitRepo(t, repoDir, "2026-12-29T10:00:00Z", "app.go", "package main\n")
	code, _, errStr = runCLI(t, "build", "check", "--state", statePath, "--repo-dir", repoDir, "--prior-work", "none", "--fresh-clone-ok")
	if code != 0 {
		t.Fatalf("team build check failed: %s", errStr)
	}
	code, _, errStr = runCLI(t, "demo", "set", "--state", statePath, "--rough-approved", "--url", "https://demo.example.com/water-ledger")
	if code != 2 || !strings.Contains(errStr, "--rehearsed") {
		t.Fatalf("expected team two-device rehearsal gate, got code=%d err=%s", code, errStr)
	}
	code, _, errStr = runCLI(t, "demo", "set", "--state", statePath, "--rough-approved", "--rehearsed", "--url", "https://demo.example.com/water-ledger")
	if code != 0 {
		t.Fatalf("team demo set failed: %s", errStr)
	}
}

func TestBashSharpAdapterEndToEnd(t *testing.T) {
	bashyPath, err := exec.LookPath("bashy")
	if err != nil {
		t.Skip("bashy not on PATH")
	}
	tmp := t.TempDir()
	isoHome := filepath.Join(tmp, "home")
	_ = os.MkdirAll(isoHome, 0o700)

	goEnv := func(key string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		out, _ := exec.Command(bashyPath, "go", "env", key).Output()
		return strings.TrimSpace(string(out))
	}
	goCache := goEnv("GOCACHE")
	goModCache := goEnv("GOMODCACHE")
	goRoot := goEnv("GOROOT")

	baseEnv := []string{
		"PATH=" + filepath.Join(goRoot, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + isoHome,
		"BASHY_HOME=" + filepath.Join(isoHome, ".bashy"),
		"BASHY_FLEET_DIR=" + filepath.Join(isoHome, "fleet"),
		"BASHY_APPS_DIR=" + filepath.Join(isoHome, "apps"),
		"BASHY_APPS_PATH=",
		"BASHY_ADAPTER_CACHE=" + filepath.Join(tmp, "adapters"),
		"CHALLENGE_GUIDE_DIR=" + filepath.Join(tmp, "state"),
		"CHALLENGE_GUIDE_NOW=2026-12-30T12:00:00-08:00",
		"GOCACHE=" + goCache,
		"GOMODCACHE=" + goModCache,
	}

	runBsh := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(bashyPath, append([]string{"--bashsharp", "./challenge-guide.bsh"}, args...)...)
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("bashy --bashsharp challenge-guide.bsh %v: %v\n%s", args, err, out)
		}
		return string(out)
	}

	skillOut := runBsh("--skill")
	if !strings.Contains(skillOut, "name: challenge-guide") {
		t.Fatalf("expected skill frontmatter from challenge-guide.bsh --skill, got:\n%s", skillOut)
	}

	initOut := runBsh("init", "--rules", "challenges/dev-new-year-2026/rules.json")
	if !strings.Contains(initOut, "Stage 1/9 [rules]") {
		t.Fatalf("expected Stage 1 output from challenge-guide.bsh init, got:\n%s", initOut)
	}

	statusOut := runBsh("status", "--json")
	if !strings.Contains(statusOut, `"submit_offered": false`) {
		t.Fatalf("expected submit_offered:false in status --json, got:\n%s", statusOut)
	}
}
