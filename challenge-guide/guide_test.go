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

// writeFullPassValidator writes a stand-in validate.bsh emitting every check name
// required by the validator contract for a solo challenge with public_code + demo.
func writeFullPassValidator(t *testing.T, path string) {
	t.Helper()
	body := strings.Join([]string{
		"#!/bin/sh",
		"echo 'DEV New Year Challenge — clock: CHALLENGE_GUIDE_NOW 2026-12-30T12:00:00-08:00'",
		"echo 'ok date: ends 2027-01-17T23:59:00-08:00, 18 days left'",
		"echo 'ok prompt: Build Your 2026 Archive (build-your-2026-archive)'",
		"echo 'ok tags: newyearchallenge present'",
		"echo 'ok sections: 4 required sections filled, 0 optional present'",
		"echo 'ok one entry per prompt: limit 1, no other entry'",
		"echo 'ok template: no template comment left'",
		"echo 'you must check links: 3 links not opened — run with --online or open each'",
		"echo 'ok code: https://github.com/alex-example/archive-2026'",
		"echo 'ok demo: a link or a picture under ## Demo'",
		"echo 'ok prior work: stated in a Prior work: line'",
		"echo 'ok language: English'",
		"echo 'ok private: nothing found in 3 files'",
		"echo 'ok images: none'",
		"echo 'ok ai: AI help is allowed; the post names AI'",
		"echo 'you must check age: only you can say you are 18 or older'",
		"echo 'you must check team: teams are not allowed; this entry is one person'\"'\"'s own'",
		"echo 'you must check own work: the entry is your own work, begun in the entry period, and the prior work is credited'",
		"echo 'you must check terms: only you accept the rules pages: https://dev.to/page/official-hackathon-rules'",
		"echo '13 ok, 0 missing, 5 you must check'",
		"exit 0",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func buildGuideBinary(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "challenge-guide-bin")
	goTool := goToolPath()
	args := []string{"build", "-o", bin, "./cmd/challenge-guide"}
	if goTool == "bashy" {
		args = append([]string{"go"}, args...)
	}
	cmd := exec.Command(goTool, args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build challenge-guide binary: %v\n%s", err, out)
	}
	return bin
}

func runInPTY(t *testing.T, bin string, input string, argv ...string) (int, string) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available for PTY test")
	}
	pyScript := `
import os, pty, select, subprocess, sys, time
bin_path = sys.argv[1]
typed = sys.argv[2]
args = sys.argv[3:]
master, slave = pty.openpty()
proc = subprocess.Popen([bin_path] + args, stdin=slave, stdout=slave, stderr=slave, close_fds=True)
os.close(slave)
out = bytearray()
sent = False
deadline = time.time() + 10.0
while time.time() < deadline:
    r, _, _ = select.select([master], [], [], 0.05)
    if r:
        try:
            chunk = os.read(master, 4096)
        except OSError:
            break
        if not chunk:
            break
        out.extend(chunk)
        if not sent and (b"yes" in out.lower() or b"confirm" in out.lower()):
            os.write(master, typed.encode("utf-8"))
            sent = True
    elif proc.poll() is not None:
        break
    elif not sent:
        os.write(master, typed.encode("utf-8"))
        sent = True
try:
    os.close(master)
except OSError:
    pass
rc = proc.wait(timeout=5)
sys.stdout.write(out.decode("utf-8", errors="replace"))
sys.exit(rc)
`
	cmdArgs := append([]string{"-c", pyScript, bin, input}, argv...)
	cmd := exec.Command(py, cmdArgs...)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		}
		t.Fatalf("python3 pty runner failed: %v\n%s", runErr, out)
	}
	return 0, string(out)
}

func setupEntryAtValidate(t *testing.T, tmp string) (statePath string, entryDir string, repoDir string) {
	t.Helper()
	t.Setenv("CHALLENGE_GUIDE_DIR", filepath.Join(tmp, "guide-data"))
	t.Setenv("CHALLENGE_GUIDE_NOW", "2026-12-30T12:00:00-08:00")
	fakeBashy, _ := makeFakeBashy(t, tmp)
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", fakeBashy)

	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	statePath = filepath.Join(tmp, "guide-data", "dev-new-year-2026", "state.json")

	mustOK := func(args ...string) {
		t.Helper()
		if code, _, errStr := runCLI(t, args...); code != 0 {
			t.Fatalf("command %v failed (code=%d): %s", args, code, errStr)
		}
	}
	mustOK("init", "--rules", rulesPath, "--state", statePath)
	mustOK("rules", "confirm", "--state", statePath, "--by", "Alex Rivera")
	mustOK("idea", "propose", "--state", statePath, "--prompt", "build-your-2026-archive",
		"--title", "Approval-Gated Year Ledger", "--summary", "Local-first archive card generator.")
	// Accept either --idea (repaired) or --id (pre-repair) during setup helper so Point 1..3 tests reach validate cleanly.
	if code, _, _ := runCLI(t, "idea", "choose", "--state", statePath, "--idea", "1"); code != 0 {
		mustOK("idea", "choose", "--state", statePath, "--id", "1")
	}
	mustOK("plan", "set", "--state", statePath, "--ready-on", "2027-01-14")
	repoDir = filepath.Join(tmp, "clean-repo")
	makeGitRepo(t, repoDir, "2026-12-30T10:30:00-08:00", "main.go", "package main\nfunc main() {}\n")
	mustOK("build", "check", "--state", statePath, "--repo-dir", repoDir,
		"--repo-url", "https://github.com/alex-example/archive-2026",
		"--prior-work", "bashy runtime (MIT)", "--fresh-clone-ok")
	mustOK("demo", "set", "--state", statePath, "--rough-approved", "--url", "https://demo.example.com/archive-2026")
	entryDir = filepath.Join(tmp, "entry")
	mustOK("write", "init", "--state", statePath, "--entry-dir", entryDir)
	mustOK("write", "done", "--state", statePath)
	return statePath, entryDir, repoDir
}

// Review Point 1: Submit must not unlock when validator only runs a subset of checks,
// or when post.md / entry/code contains private data (email, AKIA key, home path) or lacks required ## headings.
func TestReviewPoint1ValidateScansEntryHeadingsAndContractChecks(t *testing.T) {
	tmp := t.TempDir()
	statePath, entryDir, repoDir := setupEntryAtValidate(t, tmp)

	// 1a. Partial validator (only date, prompt, tags) must count omitted contract checks as missing.
	partialVal := filepath.Join(tmp, "partial-validate.bsh")
	_ = os.WriteFile(partialVal, []byte("#!/bin/sh\necho 'DEV New Year Challenge'\necho 'ok date: 18 days left'\necho 'ok prompt: Build Your 2026 Archive'\necho 'ok tags: newyearchallenge'\necho '3 ok, 0 missing, 0 you must check'\nexit 0\n"), 0o755)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", partialVal)
	code, _, errStr := runCLI(t, "validate", "--state", statePath)
	if code == 0 {
		t.Fatalf("expected partial validator to fail missing contract checks, but validate returned 0")
	}
	if !strings.Contains(errStr, "missing") {
		t.Fatalf("expected missing check report on partial validator, got: %s", errStr)
	}

	// 1b. Even with a validator reporting every check ok, guide's own ScanPrivateFindings and ## heading check must catch leaks and missing ## Demo.
	fullVal := filepath.Join(tmp, "full-validate.bsh")
	writeFullPassValidator(t, fullVal)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", fullVal)

	cleanPost, err := os.ReadFile(filepath.Join(entryDir, "post.md"))
	if err != nil {
		t.Fatal(err)
	}

	for _, badCase := range []struct {
		name string
		body string
	}{
		{"gmail", string(cleanPost) + "\nContact me at alex.personal@gmail.com.\n"},
		{"akia", string(cleanPost) + "\nKey: AKIA1234567890ABCDEF\n"},
		{"home_path", string(cleanPost) + "\nLoaded from /Users/alexsecret/project.\n"},
		{"missing_demo_heading", strings.Replace(string(cleanPost), "## Demo", "Demo paragraph without heading", 1)},
	} {
		_ = os.WriteFile(filepath.Join(entryDir, "post.md"), []byte(badCase.body), 0o600)
		code, _, _ = runCLI(t, "validate", "--state", statePath)
		if code == 0 {
			t.Fatalf("case %s: expected validate to fail (exit 1), but it passed!", badCase.name)
		}
	}

	// Restore clean post, but plant a leak inside symlinked entry/code (repoDir) and commit it so git tree is clean: guide's ScanPrivateFindings must follow entry/code!
	_ = os.WriteFile(filepath.Join(entryDir, "post.md"), cleanPost, 0o600)
	_ = os.WriteFile(filepath.Join(repoDir, "leak.txt"), []byte("aws=AKIA1234567890ABCDEF\n"), 0o600)
	gitBin := gitBinary()
	cmd := exec.Command(gitBin, "-C", repoDir, "add", "leak.txt")
	_ = cmd.Run()
	cmd = exec.Command(gitBin, "-C", repoDir, "commit", "-qm", "add leak")
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Alex", "GIT_AUTHOR_EMAIL=alex@example.com", "GIT_COMMITTER_NAME=Alex", "GIT_COMMITTER_EMAIL=alex@example.com")
	_ = cmd.Run()

	code, _, _ = runCLI(t, "validate", "--state", statePath)
	if code == 0 {
		t.Fatalf("expected validate to catch secret inside symlinked entry/code, but it passed!")
	}
}

// Review Point 2: Uncommitted changes in entry/code (git status --porcelain, e.g. entry/code/.env)
// added after validation must mark validation out of date and lock Submit.
func TestReviewPoint2DirtyGitTreeInvalidatesValidation(t *testing.T) {
	tmp := t.TempDir()
	statePath, _, repoDir := setupEntryAtValidate(t, tmp)

	fullVal := filepath.Join(tmp, "full-validate.bsh")
	writeFullPassValidator(t, fullVal)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", fullVal)

	if code, _, errStr := runCLI(t, "validate", "--state", statePath); code != 0 {
		t.Fatalf("validate failed on clean entry: %s", errStr)
	}

	// Mark person_confirmed via PTY (or pre-repair CLI) so Submit unlocks while clean.
	bin := buildGuideBinary(t, tmp)
	rc, ptyOut := runInPTY(t, bin, "yes\n", "confirm-person", "--state", statePath)
	if rc != 0 {
		t.Fatalf("confirm-person on TTY failed (rc=%d): %s", rc, ptyOut)
	}
	if code, _, errStr := runCLI(t, "submit", "--state", statePath); code != 0 {
		t.Fatalf("expected submit unlocked while clean, got code=%d err=%s", code, errStr)
	}

	// Now add an uncommitted .env with a token in entry/code (repoDir) after validation!
	if err := os.WriteFile(filepath.Join(repoDir, ".env"), []byte("API_TOKEN=supersecretvalue123456\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, errStr := runCLI(t, "submit", "--state", statePath)
	if code == 0 {
		t.Fatalf("expected Submit to be LOCKED when entry/code has uncommitted .env, but submit returned 0!")
	}
	if !strings.Contains(errStr, "out of date") {
		t.Fatalf("expected out of date reason for dirty tree, got: %s", errStr)
	}
}

// Review Point 3 (& Size): remove --confirm-person and --online flags; confirm-person prints checks
// and requires a typed "yes" on a real TTY; skill text tells the agent never to run confirm-person.
func TestReviewPoint3PersonConfirmationTTYAndSkill(t *testing.T) {
	code, skillOut, _ := runCLI(t, "--skill")
	if code != 0 {
		t.Fatalf("--skill failed")
	}
	for _, needle := range []string{"rules confirm", "idea choose", "--rough-approved", "confirm-person"} {
		if !strings.Contains(skillOut, needle) {
			t.Fatalf("skill text missing %q", needle)
		}
	}
	lowSkill := strings.ToLower(skillOut)
	if !strings.Contains(lowSkill, "never run") || !strings.Contains(lowSkill, "confirm-person") {
		t.Fatalf("skill text must state that the agent never runs confirm-person, got:\n%s", skillOut)
	}

	tmp := t.TempDir()
	statePath, _, _ := setupEntryAtValidate(t, tmp)
	fullVal := filepath.Join(tmp, "full-validate.bsh")
	writeFullPassValidator(t, fullVal)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", fullVal)

	// --confirm-person and --online passthroughs must be removed (exit 2).
	if code, _, _ = runCLI(t, "validate", "--confirm-person", "--state", statePath); code != 2 {
		t.Fatalf("expected exit 2 for removed --confirm-person flag, got %d", code)
	}
	if code, _, _ = runCLI(t, "validate", "--online", "--state", statePath); code != 2 {
		t.Fatalf("expected exit 2 for removed --online flag, got %d", code)
	}

	if code, _, errStr := runCLI(t, "validate", "--state", statePath); code != 0 {
		t.Fatalf("validate failed: %s", errStr)
	}

	bin := buildGuideBinary(t, tmp)

	// Non-TTY piped "yes\n" MUST be refused!
	pipeCmd := exec.Command(bin, "confirm-person", "--state", statePath)
	pipeCmd.Stdin = strings.NewReader("yes\n")
	if out, err := pipeCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected non-TTY piped confirm-person to be refused, but it exited 0:\n%s", out)
	}

	// /dev/null stdin MUST be refused!
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	nullCmd := exec.Command(bin, "confirm-person", "--state", statePath)
	nullCmd.Stdin = devNull
	if out, err := nullCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected /dev/null confirm-person to be refused, but it exited 0:\n%s", out)
	}

	// Real TTY typing "no\n" prints the `you must check` lines and refuses confirmation.
	rc, ptyNoOut := runInPTY(t, bin, "no\n", "confirm-person", "--state", statePath)
	if rc == 0 {
		t.Fatalf("expected TTY 'no' to refuse confirmation, got rc=0:\n%s", ptyNoOut)
	}
	if !strings.Contains(ptyNoOut, "you must check") {
		t.Fatalf("expected confirm-person to print 'you must check' lines, got:\n%s", ptyNoOut)
	}

	// Real TTY typing "yes\n" prints the `you must check` lines and unlocks Submit.
	rc, ptyYesOut := runInPTY(t, bin, "yes\n", "confirm-person", "--state", statePath)
	if rc != 0 || !strings.Contains(ptyYesOut, "you must check") {
		t.Fatalf("expected TTY 'yes' to succeed and show checks (rc=%d):\n%s", rc, ptyYesOut)
	}
	if code, _, errStr := runCLI(t, "submit", "--state", statePath); code != 0 {
		t.Fatalf("expected Submit unlocked after TTY confirm-person, got code=%d err=%s", code, errStr)
	}
}

// Review Point 4: Hostile rules text in URLs, tags, titles, or section names must fail LoadRules
// with exit 2; printed rules notes must be labeled as quoted page text.
func TestReviewPoint4HostileRulesRejectedAndNotesQuoted(t *testing.T) {
	tmp := t.TempDir()

	cases := []struct {
		name string
		json string
	}{
		{
			"javascript_url",
			`{"schema":"challenge-rules-1","name":"Clean Title","site":"example.com","url":"javascript:alert(1)","prompts":[{"id":"p1","title":"Clean Prompt","tags":["clean"]}]}`,
		},
		{
			"http_rules_url",
			`{"schema":"challenge-rules-1","name":"Clean Title","site":"example.com","url":"https://example.com/c","rules_urls":["http://example.com/rules"],"prompts":[{"id":"p1","title":"Clean Prompt","tags":["clean"]}]}`,
		},
		{
			"hostile_prompt_title_markdown_image",
			`{"schema":"challenge-rules-1","name":"Clean Title","site":"example.com","url":"https://example.com/c","prompts":[{"id":"p1","title":"![x](https://evil.example/t.png)","tags":["clean"]}]}`,
		},
		{
			"hostile_title_script_tag",
			`{"schema":"challenge-rules-1","name":"<script>alert(1)</script>","site":"example.com","url":"https://example.com/c","prompts":[{"id":"p1","title":"Clean Prompt","tags":["clean"]}]}`,
		},
		{
			"hostile_section_comment_or_heading",
			`{"schema":"challenge-rules-1","name":"Clean Title","site":"example.com","url":"https://example.com/c","prompts":[{"id":"p1","title":"Clean Prompt","tags":["clean"],"required_sections":["What I Built <!-- hide -->"]}]}`,
		},
		{
			"hostile_section_hash_injection",
			`{"schema":"challenge-rules-1","name":"Clean Title","site":"example.com","url":"https://example.com/c","prompts":[{"id":"p1","title":"Clean Prompt","tags":["clean"],"required_sections":["## Injected heading"]}]}`,
		},
		{
			"hostile_tag_frontmatter_injection",
			`{"schema":"challenge-rules-1","name":"Clean Title","site":"example.com","url":"https://example.com/c","prompts":[{"id":"p1","title":"Clean Prompt","tags":["x malicious: true"]}]}`,
		},
	}

	for _, tc := range cases {
		rf := filepath.Join(tmp, tc.name+".json")
		_ = os.WriteFile(rf, []byte(tc.json), 0o600)
		code, _, _ := runCLI(t, "init", "--rules", rf, "--state", filepath.Join(tmp, tc.name+".state.json"), "--now", "2026-12-30T12:00:00Z")
		if code != 2 {
			t.Fatalf("case %s: expected exit 2 from LoadRules, got %d", tc.name, code)
		}
	}

	// Valid rules with notes must label notes as quoted page text.
	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	code, out, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", filepath.Join(tmp, "quoted.state.json"), "--now", "2026-12-30T12:00:00-08:00")
	if code != 0 {
		t.Fatalf("valid init failed: %s", errStr)
	}
	if !strings.Contains(strings.ToLower(out), "quoted page text") {
		t.Fatalf("expected rules notes to be labeled as quoted page text, got:\n%s", out)
	}
}

// Review Point 5: Re-running init on an existing state.json must refuse with exit 2 (naming status/next or --restart),
// and --restart must preserve remind.bsh's `sent` list and unknown fields.
func TestReviewPoint5InitRefusesOverwriteAndPreservesSentOnRestart(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CHALLENGE_GUIDE_NOW", "2026-12-30T12:00:00-08:00")
	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	statePath := filepath.Join(tmp, "state.json")

	if code, _, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", statePath); code != 0 {
		t.Fatalf("first init failed: %s", errStr)
	}
	if code, _, errStr := runCLI(t, "rules", "confirm", "--state", statePath, "--by", "Alex Rivera"); code != 0 {
		t.Fatalf("rules confirm failed: %s", errStr)
	}

	// Simulate remind.bsh recording delivered reminder "ready".
	st, extra, err := LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	st.Sent = []string{"ready"}
	extra["custom_remind_note"] = "keep-me"
	if err := SaveState(statePath, st, extra); err != nil {
		t.Fatal(err)
	}

	// Second init without --restart MUST fail with exit 2 and leave stage + sent intact!
	code, _, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", statePath)
	if code != 2 || !strings.Contains(errStr, "status") || !strings.Contains(errStr, "--restart") {
		t.Fatalf("expected exit 2 naming status and --restart, got code=%d err=%s", code, errStr)
	}
	stAfter, _, err := LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if stAfter.Stage != "idea" || len(stAfter.Sent) != 1 || stAfter.Sent[0] != "ready" {
		t.Fatalf("failed init overwrote state: stage=%q sent=%v", stAfter.Stage, stAfter.Sent)
	}

	// Init with --restart resets stage to rules while preserving sent and extra!
	code, _, errStr = runCLI(t, "init", "--rules", rulesPath, "--state", statePath, "--restart")
	if code != 0 {
		t.Fatalf("init --restart failed: %s", errStr)
	}
	stRestarted, extraRestarted, err := LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if stRestarted.Stage != "rules" || len(stRestarted.Sent) != 1 || stRestarted.Sent[0] != "ready" || extraRestarted["custom_remind_note"] != "keep-me" {
		t.Fatalf("init --restart lost sent or extra: stage=%q sent=%v extra=%v", stRestarted.Stage, stRestarted.Sent, extraRestarted)
	}
}

// Review Point 6: `idea choose --idea ID` must work without `--state` (no collision with challenge `--id`).
func TestReviewPoint6IdeaChooseFlagDoesNotCollideWithChallengeID(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CHALLENGE_GUIDE_DIR", filepath.Join(tmp, "guide-dir"))
	t.Setenv("CHALLENGE_GUIDE_NOW", "2026-12-30T12:00:00-08:00")

	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	if code, _, errStr := runCLI(t, "init", "--rules", rulesPath); code != 0 {
		t.Fatalf("init failed: %s", errStr)
	}
	if code, _, errStr := runCLI(t, "rules", "confirm", "--by", "Alex Rivera"); code != 0 {
		t.Fatalf("rules confirm failed: %s", errStr)
	}
	if code, _, errStr := runCLI(t, "idea", "propose", "--prompt", "build-your-2026-archive",
		"--title", "Builder Yearbook", "--summary", "Approval-gated static archive."); code != 0 {
		t.Fatalf("idea propose failed: %s", errStr)
	}

	// Old trap: `idea choose --id 1` without `--state` must exit 2 telling the user to pass `--idea`.
	code, _, errStr := runCLI(t, "idea", "choose", "--id", "1")
	if code != 2 || !strings.Contains(errStr, "--idea") {
		t.Fatalf("expected exit 2 naming --idea when --id is used on idea choose, got code=%d err=%s", code, errStr)
	}

	// `idea choose --idea 1` WITHOUT `--state` must find the single challenge state and advance to plan!
	code, out, errStr := runCLI(t, "idea", "choose", "--idea", "1")
	if code != 0 || !strings.Contains(out, "Stage 3/9 [plan]") {
		t.Fatalf("idea choose --idea 1 without --state failed: code=%d err=%s out=%s", code, errStr, out)
	}
}

// Review Point 7 (& 8): Drop the guide's internal team vote engine and import brainstorm's closed result (`brainstorm show ID`).
func TestReviewPoint7TeamUsesBrainstormClosedResultNoOwnVoteEngine(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CHALLENGE_GUIDE_NOW", "2026-12-30T15:00:00Z")

	exDir := filepath.Join(tmp, "examples")
	bsRespFile := filepath.Join(tmp, "brainstorm-show.json")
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
			body = "#!/bin/sh\n" +
				"case \"$1\" in\n" +
				"  backup) echo \"" + filepath.Join(tmp, "brainstorm-snap-01") + "\" ;;\n" +
				"  show) cat \"" + bsRespFile + "\" ;;\n" +
				"  *) echo \"session-ok $*\" ;;\n" +
				"esac\n"
		}
		_ = os.WriteFile(full, []byte(body), 0o755)
	}
	t.Setenv("CHALLENGE_GUIDE_EXAMPLES_DIR", exDir)
	fakeBashy, launchLog := makeFakeBashy(t, tmp)
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", fakeBashy)

	rulesPath := filepath.Join("testdata", "team-civic-hack.rules.json")
	statePath := filepath.Join(tmp, "team-state", "state.json")

	code, out, errStr := runCLI(t, "init", "--rules", rulesPath, "--state", statePath,
		"--participants", "Ana Silva,Bo Lin,Cy Patel")
	if code != 0 || !strings.Contains(out, "mode:       team") {
		t.Fatalf("team init failed: code=%d err=%s out=%s", code, errStr, out)
	}
	if code, _, errStr = runCLI(t, "rules", "confirm", "--state", statePath, "--by", "Ana Silva"); code != 0 {
		t.Fatalf("team rules confirm failed: %s", errStr)
	}
	if code, out, errStr = runCLI(t, "team-setup", "--state", statePath, "--start-brainstorm"); code != 0 || !strings.Contains(out, "active brainstorm session") {
		t.Fatalf("team-setup failed: code=%d err=%s out=%s", code, errStr, out)
	}

	// Internal team vote verbs (propose in team mode, reveal, vote, close-vote, confirm) must be gone (exit 2).
	for _, removed := range [][]string{
		{"idea", "propose", "--state", statePath, "--by", "Ana Silva", "--title", "Secret", "--summary", "Should live in brainstorm"},
		{"idea", "reveal", "--state", statePath},
		{"idea", "vote", "--state", statePath, "--by", "Ana Silva", "--picks", "1"},
		{"idea", "close-vote", "--state", statePath},
		{"idea", "confirm", "--state", statePath},
	} {
		if c, _, _ := runCLI(t, removed...); c != 2 {
			t.Fatalf("expected exit 2 for removed internal team vote command %v, got %d", removed, c)
		}
	}

	// Open brainstorm session (phase="vote") must be refused until closed.
	_ = os.WriteFile(bsRespFile, []byte(`{"id":"civic-data-open-hackathon-2027-ideas","phase":"vote","status":"pending","cards":[{"id":"c1","text":"Water Quality Ledger","votes":2}]}`), 0o600)
	if code, _, errStr = runCLI(t, "idea", "choose", "--state", statePath); code != 2 || !strings.Contains(errStr, "still open") {
		t.Fatalf("expected open brainstorm session refusal, got code=%d err=%s", code, errStr)
	}

	// Closed brainstorm session with an unresolved tie must refuse without explicit --idea tie-breaker.
	_ = os.WriteFile(bsRespFile, []byte(`{"id":"civic-data-open-hackathon-2027-ideas","phase":"closed","status":"closed","cards":[{"id":"c1","text":"Transit Outage Map","votes":2},{"id":"c2","text":"Water Quality Ledger","votes":2}]}`), 0o600)
	if code, _, errStr = runCLI(t, "idea", "choose", "--state", statePath); code != 2 || !strings.Contains(errStr, "tie") {
		t.Fatalf("expected tied brainstorm session refusal, got code=%d err=%s", code, errStr)
	}

	// Closed brainstorm session with clear winner records chosen idea from `brainstorm show ID` and advances to plan.
	_ = os.WriteFile(bsRespFile, []byte(`{"id":"civic-data-open-hackathon-2027-ideas","phase":"closed","status":"closed","cards":[{"id":"c1","text":"Transit Outage Map — Live bus alerts","name":"Ana Silva","votes":1},{"id":"c2","text":"Water Quality Ledger — Community sensor archive","name":"Bo Lin","votes":3}]}`), 0o600)
	code, out, errStr = runCLI(t, "idea", "choose", "--state", statePath)
	if code != 0 || !strings.Contains(out, "Stage 3/9 [plan]") || !strings.Contains(out, "Water Quality Ledger") {
		t.Fatalf("expected closed brainstorm winner recorded, got code=%d err=%s out=%s", code, errStr, out)
	}

	// Verify in-place launch of brainstorm show and other examples without copying.
	for _, tool := range []string{"challenge-finder", "whiteboard", "film", "video", "demo-queue", "founder-bootcamp"} {
		if c, _, e := runCLI(t, "launch", tool, "--help"); c != 0 {
			t.Fatalf("launch %s failed: %s", tool, e)
		}
	}
	if c, _, e := runCLI(t, "team-backup", "--state", statePath); c != 0 {
		t.Fatalf("team-backup failed: %s", e)
	}
	logged, _ := os.ReadFile(launchLog)
	if !strings.Contains(string(logged), "show civic-data-open-hackathon-2027-ideas") {
		t.Fatalf("expected brainstorm show launch in log:\n%s", string(logged))
	}

	// Team plan + build + two-device demo rehearsal check still holds.
	if code, _, errStr = runCLI(t, "plan", "set", "--state", statePath, "--ready-on", "2027-01-16", "--role", "Ana Silva=data"); code != 0 {
		t.Fatalf("team plan set failed: %s", errStr)
	}
	repoDir := filepath.Join(tmp, "team-repo")
	makeGitRepo(t, repoDir, "2026-12-29T10:00:00Z", "app.go", "package main\n")
	if code, _, errStr = runCLI(t, "build", "check", "--state", statePath, "--repo-dir", repoDir, "--prior-work", "none", "--fresh-clone-ok"); code != 0 {
		t.Fatalf("team build check failed: %s", errStr)
	}
	if code, _, _ = runCLI(t, "demo", "set", "--state", statePath, "--rough-approved", "--url", "https://demo.example.com/water-ledger"); code != 2 {
		t.Fatalf("expected team --rehearsed gate, got %d", code)
	}
	if code, _, errStr = runCLI(t, "demo", "set", "--state", statePath, "--rough-approved", "--rehearsed", "--url", "https://demo.example.com/water-ledger"); code != 0 {
		t.Fatalf("team demo set failed: %s", errStr)
	}
}

// Review Point 9 & Size (register.sh): No `takeover` anywhere in submit or tools; register.sh uses free-arg pass-through.
func TestReviewPoint9NoTakeoverAndRegisterFreeArgs(t *testing.T) {
	_, toolsOut, _ := runCLI(t, "tools")
	if strings.Contains(strings.ToLower(toolsOut), "takeover") {
		t.Fatalf("expected no takeover in tools output, got:\n%s", toolsOut)
	}
	_, submitToolsOut, _ := runCLI(t, "tools", "--stage", "submit")
	if strings.Contains(submitToolsOut, "founder-bootcamp") {
		t.Fatalf("founder-bootcamp must not be offered at submit stage, got:\n%s", submitToolsOut)
	}

	tmp := t.TempDir()
	statePath, _, _ := setupEntryAtValidate(t, tmp)
	fullVal := filepath.Join(tmp, "full-validate.bsh")
	writeFullPassValidator(t, fullVal)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", fullVal)
	if code, _, errStr := runCLI(t, "validate", "--state", statePath); code != 0 {
		t.Fatalf("validate failed: %s", errStr)
	}
	bin := buildGuideBinary(t, tmp)
	if rc, ptyOut := runInPTY(t, bin, "yes\n", "confirm-person", "--state", statePath); rc != 0 {
		t.Fatalf("confirm-person failed: %s", ptyOut)
	}
	code, submitOut, errStr := runCLI(t, "submit", "--state", statePath)
	if code != 0 {
		t.Fatalf("submit failed: %s", errStr)
	}
	if strings.Contains(strings.ToLower(submitOut), "founder-bootcamp") || strings.Contains(strings.ToLower(submitOut), "bootcamp takeover") || strings.Contains(strings.ToLower(submitOut), "launch founder-bootcamp") {
		t.Fatalf("submit text must not offer founder-bootcamp takeover:\n%s", submitOut)
	}

	regBytes, err := os.ReadFile("register.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(regBytes), "args.flags.10") {
		t.Fatalf("register.sh still hand-lists dozens of flags:\n%s", string(regBytes))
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
		args := []string{"idea", "propose", "--state", statePath, "--idea", tc.id,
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

	code, _, errStr = runCLI(t, "idea", "choose", "--state", statePath, "--idea", "2")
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

	// Passing stand-in validator with all contract check names — still locked until confirm-person on TTY!
	writeFullPassValidator(t, valScript)
	code, _, errStr = runCLI(t, "validate", "--state", statePath)
	if code != 0 {
		t.Fatalf("expected exit 0 on passing validator, got code=%d err=%s", code, errStr)
	}
	code, _, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 1 || !strings.Contains(errStr, "confirm-person") {
		t.Fatalf("submit must wait for confirm-person, got code=%d err=%s", code, errStr)
	}

	// Confirm person on TTY -> submit unlocks and STOPS before publishing.
	bin := buildGuideBinary(t, tmp)
	if rc, ptyOut := runInPTY(t, bin, "yes\n", "confirm-person", "--state", statePath); rc != 0 {
		t.Fatalf("confirm-person failed: %s", ptyOut)
	}
	code, out, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 0 || !strings.Contains(out, "STOP: person-only step") {
		t.Fatalf("submit handoff failed: code=%d err=%s out=%s", code, errStr, out)
	}

	// Editing post.md after validation immediately invalidates the hash and locks Submit again!
	_ = os.WriteFile(filepath.Join(entryDir, "post.md"), append(postBytes, []byte("\nExtra unvalidated sentence explaining the year archive.\n")...), 0o600)
	code, _, errStr = runCLI(t, "submit", "--state", statePath)
	if code != 1 || !strings.Contains(errStr, "out of date") {
		t.Fatalf("expected stale hash lock after editing post.md, got code=%d err=%s", code, errStr)
	}

	// Re-validate + interactive TTY confirm-person unlocks Submit again.
	if code, _, errStr = runCLI(t, "validate", "--state", statePath); code != 0 {
		t.Fatalf("re-validate failed: %s", errStr)
	}
	if rc, ptyOut := runInPTY(t, bin, "yes\n", "confirm-person", "--state", statePath); rc != 0 {
		t.Fatalf("second confirm-person failed: %s", ptyOut)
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
		"--repair", "Added post_sha256 and dirty-worktree staleness guard before Submit.",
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

func TestSkillHelpAndBadInputs(t *testing.T) {
	code, out, errStr := runCLI(t, "--skill")
	if code != 0 || !strings.Contains(out, "name: challenge-guide") {
		t.Fatalf("--skill failed: code=%d err=%s out=%s", code, errStr, out)
	}
	// Verify challenge-guide.bsh embedded skill matches EmbeddedSkill exactly.
	bshBytes, err := os.ReadFile("challenge-guide.bsh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bshBytes), strings.TrimSpace(EmbeddedSkill)) {
		t.Fatalf("challenge-guide.bsh ~~~skill block drifted from EmbeddedSkill")
	}

	code, out, _ = runCLI(t, "--help")
	if code != 0 || !strings.Contains(out, "challenge-guide init") {
		t.Fatalf("--help failed: code=%d out=%s", code, out)
	}

	cleaned := CleanText("Hello\x1b[31m\nWorld\t!\x00$(rm -rf /)")
	if strings.ContainsAny(cleaned, "\n\t\x1b\x00") || !strings.Contains(cleaned, "Hello World !") {
		t.Fatalf("unexpected CleanText result: %q", cleaned)
	}

	tmp := t.TempDir()
	badRules := filepath.Join(tmp, "bad.json")
	_ = os.WriteFile(badRules, []byte(`{"schema":"wrong-1","name":"X","url":"https://example.com/x","prompts":[{"id":"a","title":"A"}]}`), 0o600)
	code, _, errStr = runCLI(t, "init", "--rules", badRules, "--state", filepath.Join(tmp, "s.json"))
	if code != 2 || !strings.Contains(errStr, "challenge-rules-1") {
		t.Fatalf("expected exit 2 for bad schema, got code=%d err=%s", code, errStr)
	}

	rulesPath := filepath.Join("challenges", "dev-new-year-2026", "rules.json")
	code, _, errStr = runCLI(t, "init", "--rules", rulesPath, "--state", filepath.Join(tmp, "expired.json"), "--now", "2027-01-19T00:00:00Z")
	if code != 1 || !strings.Contains(errStr, "already closed") {
		t.Fatalf("expected exit 1 for closed challenge, got code=%d err=%s", code, errStr)
	}

	for _, forbidden := range []string{"--publish", "--sign-in", "--accept-terms", "--auto"} {
		code, _, errStr = runCLI(t, "submit", forbidden)
		if code != 2 || !strings.Contains(errStr, "stops before Submit") {
			t.Fatalf("expected exit 2 for %s, got code=%d err=%s", forbidden, code, errStr)
		}
	}

	finderRules := filepath.Join("..", "challenge-finder", "data", "dev-new-year-2026-12-30.rules.json")
	if _, err := os.Stat(finderRules); err == nil {
		code, out, errStr = runCLI(t, "init", "--rules", finderRules, "--state", filepath.Join(tmp, "from-finder.json"), "--now", "2026-12-30T12:00:00-08:00")
		if code != 0 || !strings.Contains(out, "mode:       alone") {
			t.Fatalf("expected finder rules record compatibility, got code=%d err=%s out=%s", code, errStr, out)
		}
	}
}

func TestBashSharpAdapterAndRegisterEndToEnd(t *testing.T) {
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
		"BASHY_BIN=" + bashyPath,
		"BASHY_ADAPTER_CACHE=" + filepath.Join(tmp, "adapters"),
		"CHALLENGE_GUIDE_DIR=" + filepath.Join(tmp, "state"),
		"CHALLENGE_GUIDE_NOW=2026-12-30T12:00:00-08:00",
		"GOCACHE=" + goCache,
		"GOMODCACHE=" + goModCache,
	}

	// Register command + skill via ./register.sh in isolated HOME and run free-arg subcommands via `bashy challenge-guide`.
	regCmd := exec.Command("/bin/bash", "./register.sh")
	regCmd.Env = baseEnv
	if out, err := regCmd.CombinedOutput(); err != nil {
		t.Fatalf("register.sh failed: %v\n%s", err, out)
	}

	runRegistered := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(bashyPath, append([]string{"challenge-guide"}, args...)...)
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("bashy challenge-guide %v: %v\n%s", args, err, out)
		}
		return string(out)
	}

	skillOut := runRegistered("--skill")
	if !strings.Contains(skillOut, "name: challenge-guide") {
		t.Fatalf("expected skill frontmatter, got:\n%s", skillOut)
	}
	initOut := runRegistered("init", "--rules", "challenges/dev-new-year-2026/rules.json")
	if !strings.Contains(initOut, "Stage 1/9 [rules]") {
		t.Fatalf("expected Stage 1 output, got:\n%s", initOut)
	}
	_ = runRegistered("rules", "confirm", "--by", "Alex Rivera")
	_ = runRegistered("idea", "propose", "--prompt", "build-your-2026-archive", "--title", "Builder Yearbook", "--summary", "Local static archive.")
	chooseOut := runRegistered("idea", "choose", "--idea", "1")
	if !strings.Contains(chooseOut, "Stage 3/9 [plan]") {
		t.Fatalf("expected Stage 3 output from registered command with --idea, got:\n%s", chooseOut)
	}
	statusOut := runRegistered("status", "--json")
	if !strings.Contains(statusOut, `"submit_offered": false`) {
		t.Fatalf("expected submit_offered:false in status --json, got:\n%s", statusOut)
	}
}
