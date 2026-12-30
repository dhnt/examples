// Copyright (c) 2026 qiangli
// See LICENSE for licensing information

// Stand-in tests for the validate Bash# script (CONTRACT.md, assertions
// 1 to 26). Every run uses a throwaway home, a fixed clock
// (CHALLENGE_GUIDE_NOW) and made-up challenges and entries; nothing is
// opened on the network and nothing is published.
package challengeguide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var testWork string

func TestMain(m *testing.M) {
	var err error
	testWork, err = os.MkdirTemp("", "challenge-validate-*")
	if err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(testWork)
	os.Exit(code)
}

func here(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot find the test file")
	}
	return filepath.Dir(file)
}

// bashyBin finds the bashy that runs the script: VALIDATE_TEST_BASHY_BIN
// first, then the bashy on the PATH.
func bashyBin(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in proxy and the fixtures are POSIX files")
	}
	if bin := os.Getenv("VALIDATE_TEST_BASHY_BIN"); bin != "" {
		return bin
	}
	bin, err := exec.LookPath("bashy")
	if err != nil {
		t.Skip("no bashy on the PATH and VALIDATE_TEST_BASHY_BIN unset")
	}
	return bin
}

type fixture struct {
	t     *testing.T
	bin   string
	root  string
	rules string
	entry string
	home  string
	env   []string
}

// goodRules is a made-up challenge in the challenge-rules-1 shape with two
// prompts, as the finder writes it.
const goodRules = `{
  "schema": "challenge-rules-1", "name": "Test Challenge",
  "url": "https://example.com/challenges/test",
  "rules_urls": ["https://example.com/page/test-rules"],
  "starts": "2026-12-30T09:00:00-08:00", "ends": "2027-01-17T23:59:00-08:00",
  "team": "no", "min_age": 18, "ai_allowed": "yes", "language": "en",
  "credit_prior_work": true,
  "prompts": [
    {"id": "archive", "title": "Build Your Archive", "entries_max": 1,
     "tags": ["testchallenge"],
     "required_sections": ["What I Built", "Demo", "Code", "How I Built It"],
     "optional_sections": ["Prize Categories"], "needs": ["public_code", "demo"]},
    {"id": "goals", "title": "Write About Your Goals", "entries_max": 1,
     "tags": ["testchallenge"], "required_sections": [], "optional_sections": [],
     "needs": []}
  ]
}`

// goodPost is a complete entry for the first prompt.
const goodPost = `---
title: My Archive
tags: [testchallenge, showcase]
prompt: archive
---
*This is a submission for the [Test Challenge: Build Your Archive](https://example.com/challenges/test)*

## What I Built
A page that shows the year month by month.

## Demo
![The archive page](shot.png)

## Code
The repository is [octo/archive](https://git.example/octo/archive).

## How I Built It
Weekend work with plain HTML.

## Prior work
Built on the archive script from last year.
`

// goodFiles is the entry folder: the post, its image and a code folder.
func goodFiles() map[string]string {
	return map[string]string{"post.md": goodPost, "shot.png": "png", "code/README.md": "# Archive\n"}
}

// newFixture writes the rules file and the entry folder (files are
// relative to the entry folder).
func newFixture(t *testing.T, rules string, files map[string]string) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{t: t, bin: bashyBin(t), root: root,
		rules: filepath.Join(root, "rules.json"), entry: filepath.Join(root, "entry"),
		home: filepath.Join(testWork, "home")}
	if err := os.MkdirAll(f.entry, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.rules, []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	f.write(files)
	return f
}

// write puts files into the entry folder (or beside it, with "..").
func (f *fixture) write(files map[string]string) {
	f.t.Helper()
	for name, body := range files {
		path := filepath.Join(f.entry, filepath.FromSlash(name))
		if strings.HasPrefix(name, "../") {
			path = filepath.Join(f.root, strings.TrimPrefix(name, "../"))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
}

// run runs the script at the given clock ("" for the system clock) with
// the extra arguments after RULES and ENTRY.
func (f *fixture) run(now string, args ...string) (string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, append([]string{"--bashsharp", filepath.Join(here(f.t), "validate.bsh"),
		f.rules, f.entry}, args...)...)
	cmd.Env = append(os.Environ(),
		"HOME="+f.home, "BASHY_HOME="+f.home, "BASHY_HINTS=off",
		"BASHY_FLEET_DIR="+filepath.Join(f.home, "fleet"),
		"BASHY_APPS_DIR="+filepath.Join(f.home, "apps"), "BASHY_APPS_PATH=",
		"GOMODCACHE="+filepath.Join(testWork, "modcache"),
		"GOCACHE="+filepath.Join(testWork, "gocache"),
		"GOPATH="+filepath.Join(testWork, "gopath"),
		"BASHPP_GO="+filepath.Join(runtime.GOROOT(), "bin", "go"),
		"CHALLENGE_GUIDE_NOW="+now)
	cmd.Env = append(cmd.Env, f.env...)
	cmd.Dir = f.root
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		f.t.Fatalf("run %v: %v", args, err)
	}
	return string(out), code
}

// line returns the one output line that starts with prefix.
func line(t *testing.T, out, prefix string) string {
	t.Helper()
	var got []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, prefix) {
			got = append(got, l)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one line starting %q, got %d:\n%s", prefix, len(got), out)
	}
	return got[0]
}

// ruleLine returns the one output line of a rule, whatever its kind.
func ruleLine(t *testing.T, out, rule string) string {
	t.Helper()
	var got []string
	for _, l := range strings.Split(out, "\n") {
		for _, kind := range []string{"ok ", "missing ", "you must check "} {
			if strings.HasPrefix(l, kind+rule+": ") {
				got = append(got, l)
			}
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one %s line, got %d:\n%s", rule, len(got), out)
	}
	return got[0]
}

func wantCode(t *testing.T, out string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("want exit %d, got %d:\n%s", want, got, out)
	}
}

// 1: --skill prints the guide with its front matter; --help the usage.
func TestSkillAndHelp(t *testing.T) {
	f := newFixture(t, goodRules, goodFiles())
	out, code := f.run("", "--skill")
	wantCode(t, out, code, 0)
	for _, want := range []string{"name: challenge-guide", "# challenge-guide — check an entry against the rules"} {
		if !strings.Contains(out, want) {
			t.Fatalf("skill text missing %q:\n%s", want, out)
		}
	}
	out, code = f.run("", "--help")
	wantCode(t, out, code, 0)
	if !strings.Contains(out, "Usage: validate.bsh [--online] RULES.json ENTRY [PROMPT_ID]") {
		t.Fatalf("usage missing:\n%s", out)
	}
}

// 2: bad input is exit 2 with one line and nothing else.
func TestBadInput(t *testing.T) {
	f := newFixture(t, goodRules, goodFiles())
	for _, tc := range []struct{ name, rules, want string }{
		{"not JSON", "{not json", "rules file is not JSON"},
		{"no prompts", `{"name": "Test Challenge"}`, "rules file has no prompts list"},
	} {
		if err := os.WriteFile(f.rules, []byte(tc.rules), 0o644); err != nil {
			t.Fatal(err)
		}
		out, code := f.run("2027-01-10T10:00:00Z")
		wantCode(t, out, code, 2)
		if lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n"); len(lines) != 1 || !strings.HasPrefix(lines[0], tc.want) {
			t.Fatalf("%s: want one line %q, got %q", tc.name, tc.want, out)
		}
	}
	if err := os.Remove(f.rules); err != nil {
		t.Fatal(err)
	}
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "rules file not found: ") {
		t.Fatalf("missing rules file: %q", out)
	}
	f = newFixture(t, goodRules, map[string]string{})
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "entry folder has no post.md") {
		t.Fatalf("entry without post.md: %q", out)
	}
	f = newFixture(t, goodRules, goodFiles())
	out, code = f.run("2027-01-10T10:00:00Z", "no-such-prompt")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "no prompt no-such-prompt in the rules file") {
		t.Fatalf("unknown prompt id: %q", out)
	}
	out, code = f.run("2026-12-31")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "CHALLENGE_GUIDE_NOW is not an RFC 3339 time") {
		t.Fatalf("bad clock: %q", out)
	}
	out, code = f.run("2027-01-10T10:00:00Z", "--wrong")
	wantCode(t, out, code, 2)
}

// 6 and 7: the date rule, compared as instants.
func TestDateRule(t *testing.T) {
	f := newFixture(t, goodRules, goodFiles())
	out, code := f.run("2027-01-18T07:59:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "ok date:"); got != "ok date: ends 2027-01-17T23:59:00-08:00, under an hour left" {
		t.Fatalf("date line: %q", got)
	}
	if !strings.Contains(out, "clock: CHALLENGE_GUIDE_NOW 2027-01-18T07:59:00Z") {
		t.Fatalf("first line must say which clock:\n%s", out)
	}
	out, code = f.run("2027-01-18T08:00:00Z")
	wantCode(t, out, code, 1)
	if got := line(t, out, "missing date:"); got != "missing date: submissions ended on 2027-01-17T23:59:00-08:00" {
		t.Fatalf("ended: %q", got)
	}
	out, code = f.run("2026-12-29T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := line(t, out, "missing date:"); got != "missing date: the challenge opens on 2026-12-30T09:00:00-08:00; wait until then" {
		t.Fatalf("ahead: %q", got)
	}
	out, _ = f.run("2027-01-15T08:00:00Z")
	if got := line(t, out, "ok date:"); got != "ok date: ends 2027-01-17T23:59:00-08:00, 2 days left" {
		t.Fatalf("days left: %q", got)
	}
	out, _ = f.run("2027-01-16T12:00:00Z")
	if got := line(t, out, "ok date:"); got != "ok date: ends 2027-01-17T23:59:00-08:00, 43 hours left" {
		t.Fatalf("hours left: %q", got)
	}
	out, _ = f.run("")
	if !strings.Contains(out, "clock: system time ") {
		t.Fatalf("system clock must be named:\n%s", out)
	}
}

// 6: a missing or "not found" ends is for a person; a malformed date is bad input.
func TestDateNotGiven(t *testing.T) {
	f := newFixture(t, strings.Replace(goodRules, `"ends": "2027-01-17T23:59:00-08:00"`, `"ends": "not found"`, 1), goodFiles())
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "you must check date:"); got != "you must check date: ends not found — read the end date on the page" {
		t.Fatalf("not found: %q", got)
	}
	f = newFixture(t, strings.Replace(goodRules, `"ends": "2027-01-17T23:59:00-08:00"`, `"ends": "2027-01-17"`, 1), goodFiles())
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "ends is not an RFC 3339 date with a time zone: 2027-01-17") {
		t.Fatalf("bare date: %q", out)
	}
}

// 22 to 26: the four lines only a person can say, and the count.
func TestPersonLinesAndCount(t *testing.T) {
	f := newFixture(t, goodRules, goodFiles())
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	for prefix, want := range map[string]string{
		"you must check age:":      "you must check age: only you can say you are 18 or older",
		"you must check team:":     "you must check team: teams are not allowed; this entry is one person's own",
		"you must check own work:": "you must check own work: the entry is your own work, begun in the entry period, and the prior work is credited",
		"you must check terms:":    "you must check terms: only you accept the rules pages: https://example.com/page/test-rules",
	} {
		if got := line(t, out, prefix); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if got := line(t, out, "1 ok, "); got != "1 ok, 0 missing, 4 you must check" {
		t.Fatalf("count: %q", got)
	}
	if !strings.HasPrefix(out, "Test Challenge: https://example.com/challenges/test ; https://example.com/page/test-rules — clock: ") {
		t.Fatalf("first line must name the challenge and its pages:\n%s", out)
	}

	f = newFixture(t, strings.Replace(goodRules, `"team": "no", "min_age": 18,`, `"team": "yes", "min_age": "not found",`, 1), goodFiles())
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "ok team:"); got != "ok team: teams are allowed" {
		t.Fatalf("team yes: %q", got)
	}
	if got := line(t, out, "you must check age:"); got != "you must check age: min_age not found — read the rules page" {
		t.Fatalf("age not found: %q", got)
	}
}

// 8: the prompt is the one the submission line names, else the front matter.
func TestPromptRule(t *testing.T) {
	f := newFixture(t, goodRules, goodFiles())
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "ok prompt:"); got != "ok prompt: Build Your Archive (archive)" {
		t.Fatalf("good: %q", got)
	}
	out, code = f.run("2027-01-10T10:00:00Z", "archive")
	wantCode(t, out, code, 0)
	out, code = f.run("2027-01-10T10:00:00Z", "goals")
	wantCode(t, out, code, 1)
	if got := line(t, out, "missing prompt:"); got != "missing prompt: the post is for Build Your Archive (archive), goals was asked for" {
		t.Fatalf("other prompt asked: %q", got)
	}

	goals := strings.Replace(strings.Replace(goodPost, "prompt: archive", "prompt: goals", 1),
		"*This is a submission for the [Test Challenge: Build Your Archive](https://example.com/challenges/test)*\n\n", "", 1)
	f = newFixture(t, goodRules, map[string]string{"post.md": goals})
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "ok prompt:"); got != "ok prompt: Write About Your Goals (goals)" {
		t.Fatalf("front matter prompt: %q", got)
	}

	none := strings.Replace(goals, "prompt: goals", "", 1)
	f = newFixture(t, goodRules, map[string]string{"post.md": none})
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := line(t, out, "missing prompt:"); got != "missing prompt: say which prompt this entry is for" {
		t.Fatalf("no prompt: %q", got)
	}
	if strings.Contains(out, " tags: ") {
		t.Fatalf("no prompt chosen: tags are not checked:\n%s", out)
	}

	wrongPage := strings.Replace(goodPost, "(https://example.com/challenges/test)*", "(https://elsewhere.example/x)*", 1)
	f = newFixture(t, goodRules, map[string]string{"post.md": wrongPage})
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := line(t, out, "missing prompt:"); got != "missing prompt: the submission line names https://elsewhere.example/x, this challenge's page is https://example.com/challenges/test" {
		t.Fatalf("other page: %q", got)
	}
	f = newFixture(t, goodRules, map[string]string{"post.md": strings.Replace(goals, "prompt: goals", "prompt: nope", 1)})
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := line(t, out, "missing prompt:"); got != "missing prompt: the front matter names prompt nope, which is not in the rules file" {
		t.Fatalf("unknown front prompt: %q", got)
	}
}

// 9: a title and every tag of the prompt, however the tags are written.
func TestTagsRule(t *testing.T) {
	f := newFixture(t, goodRules, goodFiles())
	out, _ := f.run("2027-01-10T10:00:00Z")
	if got := line(t, out, "ok tags:"); got != "ok tags: testchallenge present" {
		t.Fatalf("good: %q", got)
	}
	for _, tc := range []struct{ name, front, want string }{
		{"tag missing", "title: My Archive\ntags: [showcase]", "missing tags: add #testchallenge"},
		{"title empty", "title: \ntags: [showcase]", "missing tags: add #testchallenge; the title is empty"},
		{"list with # and caps", "title: My Archive\ntags:\n  - Showcase\n  - #TestChallenge", "ok tags: testchallenge present"},
		{"comma line", "title: My Archive\ntags: Showcase, TestChallenge", "ok tags: testchallenge present"},
	} {
		files := goodFiles()
		files["post.md"] = strings.Replace(goodPost, "title: My Archive\ntags: [testchallenge, showcase]", tc.front, 1)
		f = newFixture(t, goodRules, files)
		out, code := f.run("2027-01-10T10:00:00Z")
		if strings.HasPrefix(tc.want, "missing") {
			wantCode(t, out, code, 1)
		} else {
			wantCode(t, out, code, 0)
		}
		if got := ruleLine(t, out, "tags"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// END OF TESTS
