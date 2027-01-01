// Copyright (c) 2026 qiangli
// See LICENSE for licensing information

// Stand-in tests for the validate Bash# script (CONTRACT.md, assertions
// 1 to 26). Every run uses a throwaway home, a fixed clock
// (CHALLENGE_GUIDE_NOW) and made-up challenges and entries; nothing is
// opened on the network and nothing is published.
package challengeguide

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The validator's helpers carry the prefix val: the package shares its
// test files with remind.bsh's, whose TestMain and helpers exist already.

// valWork is the folder the validator tests share: the throwaway home of
// every run and the Go caches of the worker builds. The first test that
// needs it makes it and the last one that used it removes it, so this
// file has no TestMain (remind_test.go has the package's).
var (
	valWorkOnce sync.Once
	valWorkDir  string
	valWorkUses int
)

func valWork(t *testing.T) string {
	t.Helper()
	valWorkOnce.Do(func() {
		dir, err := os.MkdirTemp("", "challenge-validate-*")
		if err != nil {
			panic(err)
		}
		valWorkDir = dir
	})
	valWorkUses++
	t.Cleanup(func() {
		if valWorkUses--; valWorkUses == 0 {
			os.RemoveAll(valWorkDir)
		}
	})
	return valWorkDir
}

func valHere(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot find the test file")
	}
	return filepath.Dir(file)
}

// valBashyBin finds the bashy that runs the script: VALIDATE_TEST_BASHY_BIN
// first, then the bashy on the PATH.
func valBashyBin(t *testing.T) string {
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

type valFixture struct {
	t     *testing.T
	bin   string
	root  string
	work  string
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

// goalsPost is an entry for the second prompt; noLinkPost names its
// prompt in the front matter only, so it has no link at all.
const goalsPost = `---
title: My Goals
tags: [testchallenge]
prompt: goals
---
*This is a submission for the [Test Challenge: Write About Your Goals](https://example.com/challenges/test)*

## The Goals
Write more, ship more, and sleep better.
`

const noLinkPost = `---
title: My Goals
tags: [testchallenge]
prompt: goals
---
## The Goals
Write more, ship more, and sleep better.
`

// goodFiles is the entry folder: the post, its image and a code folder.
func goodFiles() map[string]string {
	return map[string]string{"post.md": goodPost, "shot.png": "png", "code/README.md": "# Archive\n"}
}

// newValFixture writes the rules file and the entry folder (files are
// relative to the entry folder).
func newValFixture(t *testing.T, rules string, files map[string]string) *valFixture {
	t.Helper()
	root := t.TempDir()
	work := valWork(t)
	f := &valFixture{t: t, bin: valBashyBin(t), root: root, work: work,
		rules: filepath.Join(root, "rules.json"), entry: filepath.Join(root, "entry"),
		home: filepath.Join(work, "home")}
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
func (f *valFixture) write(files map[string]string) {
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
// the extra arguments after RULES and ENTRY, within the usual 2-minute
// budget (the script's own build included).
func (f *valFixture) run(now string, args ...string) (string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return f.runCtx(ctx, now, args...)
}

// runCtx is run with a caller-chosen context, so a test can bound just
// the walk itself once the script's build is already cached warm.
func (f *valFixture) runCtx(ctx context.Context, now string, args ...string) (string, int) {
	f.t.Helper()
	cmd := exec.CommandContext(ctx, f.bin, append([]string{"--bashsharp", filepath.Join(valHere(f.t), "validate.bsh"),
		f.rules, f.entry}, args...)...)
	cmd.Env = append(os.Environ(),
		"HOME="+f.home, "BASHY_HOME="+f.home, "BASHY_HINTS=off",
		"BASHY_FLEET_DIR="+filepath.Join(f.home, "fleet"),
		"BASHY_APPS_DIR="+filepath.Join(f.home, "apps"), "BASHY_APPS_PATH=",
		"GOMODCACHE="+filepath.Join(f.work, "modcache"),
		"GOCACHE="+filepath.Join(f.work, "gocache"),
		"GOPATH="+filepath.Join(f.work, "gopath"),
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
	f := newValFixture(t, goodRules, goodFiles())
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
	f := newValFixture(t, goodRules, goodFiles())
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
	f = newValFixture(t, goodRules, map[string]string{})
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "entry folder has no post.md") {
		t.Fatalf("entry without post.md: %q", out)
	}
	f = newValFixture(t, goodRules, goodFiles())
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
	f := newValFixture(t, goodRules, goodFiles())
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
	f := newValFixture(t, strings.Replace(goodRules, `"ends": "2027-01-17T23:59:00-08:00"`, `"ends": "not found"`, 1), goodFiles())
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "you must check date:"); got != "you must check date: ends not found — read the end date on the page" {
		t.Fatalf("not found: %q", got)
	}
	f = newValFixture(t, strings.Replace(goodRules, `"ends": "2027-01-17T23:59:00-08:00"`, `"ends": "2027-01-17"`, 1), goodFiles())
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 2)
	if !strings.HasPrefix(out, "ends is not an RFC 3339 date with a time zone: 2027-01-17") {
		t.Fatalf("bare date: %q", out)
	}
}

// Rules text is printed on one line: a line break in the rules file
// cannot forge an output line, so every rule keeps one line and the
// count stays the count of the rules.
func TestRulesTextOnOneLine(t *testing.T) {
	const noSubmission = "*This is a submission for the [Test Challenge: Build Your Archive](https://example.com/challenges/test)*\n\n"
	for _, tc := range []struct{ name, old, new, post string }{
		{"name", `"name": "Test Challenge"`, `"name": "Test\nmissing code: forged"`, goodPost},
		{"page", `"rules_urls": ["https://example.com/page/test-rules"]`, `"rules_urls": ["https://example.com/page/test-rules\nmissing links: forged"]`, goodPost},
		// the front matter chooses the prompt, so its title is printed
		{"prompt title", `"title": "Build Your Archive"`, `"title": "Build Your\nmissing demo: forged"`, strings.Replace(goodPost, noSubmission, "", 1)},
		{"section", `"How I Built It"],`, `"How I\nmissing ai: forged It"],`, goodPost},
		{"tag", `"tags": ["testchallenge"],`, `"tags": ["test\nmissing language: forged challenge"],`, goodPost},
	} {
		f := newValFixture(t, strings.Replace(goodRules, tc.old, tc.new, 1), postFiles(tc.post))
		out, _ := f.run("2027-01-10T10:00:00Z")
		if n := len(strings.Split(strings.TrimSuffix(out, "\n"), "\n")); n != 20 {
			t.Fatalf("%s: want 20 lines, got %d:\n%s", tc.name, n, out)
		}
		for _, rule := range []string{"date", "prompt", "tags", "sections", "one entry per prompt", "template", "links",
			"code", "demo", "prior work", "language", "private", "images", "ai", "age", "team", "own work", "terms"} {
			ruleLine(t, out, rule) // fails when a forged line gives a rule two lines
		}
	}
}

// 22 to 26: the four lines only a person can say, and the count.
func TestPersonLinesAndCount(t *testing.T) {
	f := newValFixture(t, goodRules, goodFiles())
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
	if got := line(t, out, "13 ok, "); got != "13 ok, 0 missing, 5 you must check" {
		t.Fatalf("count: %q", got)
	}
	if !strings.HasPrefix(out, "Test Challenge: https://example.com/challenges/test ; https://example.com/page/test-rules — clock: ") {
		t.Fatalf("first line must name the challenge and its pages:\n%s", out)
	}

	f = newValFixture(t, strings.Replace(goodRules, `"team": "no", "min_age": 18,`, `"team": "yes", "min_age": "not found",`, 1), goodFiles())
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
	f := newValFixture(t, goodRules, goodFiles())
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
	f = newValFixture(t, goodRules, postFiles(goals))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := line(t, out, "ok prompt:"); got != "ok prompt: Write About Your Goals (goals)" {
		t.Fatalf("front matter prompt: %q", got)
	}

	none := strings.Replace(goals, "prompt: goals", "", 1)
	f = newValFixture(t, goodRules, postFiles(none))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := line(t, out, "missing prompt:"); got != "missing prompt: say which prompt this entry is for" {
		t.Fatalf("no prompt: %q", got)
	}
	if strings.Contains(out, " tags: ") {
		t.Fatalf("no prompt chosen: tags are not checked:\n%s", out)
	}

	wrongPage := strings.Replace(goodPost, "(https://example.com/challenges/test)*", "(https://elsewhere.example/x)*", 1)
	f = newValFixture(t, goodRules, postFiles(wrongPage))
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := line(t, out, "missing prompt:"); got != "missing prompt: the submission line names https://elsewhere.example/x, this challenge's page is https://example.com/challenges/test" {
		t.Fatalf("other page: %q", got)
	}
	f = newValFixture(t, goodRules, map[string]string{"post.md": strings.Replace(goals, "prompt: goals", "prompt: nope", 1)})
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := line(t, out, "missing prompt:"); got != "missing prompt: the front matter names prompt nope, which is not in the rules file" {
		t.Fatalf("unknown front prompt: %q", got)
	}
}

// 9: a title and every tag of the prompt, however the tags are written.
func TestTagsRule(t *testing.T) {
	f := newValFixture(t, goodRules, goodFiles())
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
		f = newValFixture(t, goodRules, files)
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

// postFiles is an entry folder with this post and its picture.
func postFiles(body string) map[string]string {
	return map[string]string{"post.md": body, "shot.png": "png"}
}

// withPost is the good entry with the post changed by each replacement.
func withPost(pairs ...string) map[string]string {
	files := goodFiles()
	body := goodPost
	for i := 0; i+1 < len(pairs); i += 2 {
		body = strings.Replace(body, pairs[i], pairs[i+1], 1)
	}
	files["post.md"] = body
	return files
}

// 10: required sections present and filled; optional ones filled or absent.
func TestSectionsRule(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"good", goodFiles(), "ok sections: 4 required sections filled, 0 optional present"},
		{"heading missing", withPost("## Demo\n", ""), "missing sections: add ## Demo"},
		{"section empty", withPost("The repository is [octo/archive](https://git.example/octo/archive).", ""), "missing sections: write under ## Code or remove it"},
		{"optional empty", withPost("## How I Built It", "## Prize Categories\n\n## How I Built It"), "missing sections: write under ## Prize Categories or remove it"},
		{"other words for a heading", withPost("## What I Built", "## what i built!"), "ok sections: 4 required sections filled, 0 optional present"},
		{"only a comment", withPost("Weekend work with plain HTML.", "<!-- Tell us how -->"), "missing sections: write under ## How I Built It or remove it"},
		{"only a sub-heading with text", withPost("The repository is [octo/archive](https://git.example/octo/archive).", "### Where\nThe repository is [octo/archive](https://git.example/octo/archive)."),
			"ok sections: 4 required sections filled, 0 optional present"},
		{"only a sub-heading, no text", withPost("The repository is [octo/archive](https://git.example/octo/archive).", "### Where"), "missing sections: write under ## Code or remove it"},
		{"a required heading one level deeper", withPost("## How I Built It", "### How I Built It"), "ok sections: 4 required sections filled, 0 optional present"},
	} {
		f := newValFixture(t, goodRules, tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "sections"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	// the text under a sub-heading is the section's text for the other rules too
	f := newValFixture(t, goodRules, withPost("The repository is [octo/archive](https://git.example/octo/archive).", "### Where\nThe repository is [octo/archive](https://git.example/octo/archive)."))
	out, _ := f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "code"); got != "ok code: https://git.example/octo/archive" {
		t.Fatalf("a link under a sub-heading of ## Code: %q", got)
	}
	f = newValFixture(t, goodRules, postFiles(goalsPost))
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "sections"); got != "ok sections: none required" {
		t.Fatalf("no required sections: %q", got)
	}
}

// 11: a template comment left in the body is quoted.
func TestTemplateRule(t *testing.T) {
	f := newValFixture(t, goodRules, goodFiles())
	out, _ := f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "template"); got != "ok template: no template comment left" {
		t.Fatalf("good: %q", got)
	}
	f = newValFixture(t, goodRules, withPost("## What I Built\n", "## What I Built\n<!-- Tell us about what you built,\nand what it does -->\n"))
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "template"); got != "missing template: <!-- Tell us about what you built, and what it does --> — delete it or replace it with your text" {
		t.Fatalf("comment: %q", got)
	}
}

// 12: one entry per prompt, judged across the sibling folders.
func TestOneEntryRule(t *testing.T) {
	f := newValFixture(t, goodRules, goodFiles())
	out, _ := f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "one entry per prompt"); got != "ok one entry per prompt: limit 1, no other entry for Build Your Archive" {
		t.Fatalf("alone: %q", got)
	}
	files := goodFiles()
	files["../second/post.md"] = goodPost
	f = newValFixture(t, goodRules, files)
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "one entry per prompt"); got != "missing one entry per prompt: second/post.md also names Build Your Archive; only the first entry is judged" {
		t.Fatalf("second entry: %q", got)
	}
	files["../second/post.md"] = goalsPost
	f = newValFixture(t, goodRules, files)
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	f = newValFixture(t, strings.Replace(goodRules, `"entries_max": 1,
     "tags": ["testchallenge"],
     "required_sections"`, `"entries_max": 2,
     "tags": ["testchallenge"],
     "required_sections"`, 1), goodFiles())
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "one entry per prompt"); got != "ok one entry per prompt: limit 2 found" {
		t.Fatalf("limit 2: %q", got)
	}
}

// 13 and 14: links must have the right form; without --online they are not opened.
func TestLinksRule(t *testing.T) {
	local := "readers cannot open an address of this computer or a local network"
	noweb := "not a web address (use http:// or https://)"
	f := newValFixture(t, goodRules, goodFiles())
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "links"); got != "you must check links: 2 links not opened — run with --online or open each" {
		t.Fatalf("good: %q", got)
	}
	f = newValFixture(t, goodRules, withPost("Weekend work with plain HTML.",
		"Weekend work with plain HTML.\n[Local](http://localhost:3000/app)\nhttps://192.168.1.4/admin.\n"+
			"[Secret](https://admin:pw@example.com/x)\n[Intranet](https://intranet.local/x)\n"+
			"[Ftp](ftp://example.com/file)\n[Docs](README.md)"))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	want := "missing links: http://localhost:3000/app — " + local + "; https://192.168.1.4/admin — " + local +
		"; https://example.com/x — it carries a user name and password; remove them" +
		"; https://intranet.local/x — " + local + "; ftp://example.com/file — " + noweb + "; README.md — " + noweb +
		"; 2 more not opened (run with --online)"
	if got := ruleLine(t, out, "links"); got != want {
		t.Fatalf("bad links:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(out, "admin:pw") {
		t.Fatalf("a user name and password of the post are never printed back:\n%s", out)
	}
	// an anchor of the post and a mail address have the right form; they are not links to open
	f = newValFixture(t, goodRules, withPost("Weekend work with plain HTML.",
		"Weekend work with plain HTML. See [the demo](#demo) or [write us](mailto:team@example.com)."))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "links"); got != "you must check links: 2 links not opened — run with --online or open each" {
		t.Fatalf("anchor and mail address:\n got %q", got)
	}
	f = newValFixture(t, goodRules, postFiles(noLinkPost))
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "links"); got != "ok links: none" {
		t.Fatalf("no links (a picture file is not a link): %q", got)
	}
}

// withCode is the good entry with a code folder that is a git repository
// pushing to origin.
func withCode(origin string) map[string]string {
	files := goodFiles()
	files["code/.git/config"] = "[core]\n\tbare = false\n[remote \"origin\"]\n\turl = " + origin + "\n"
	return files
}

// 15: a public repository link under Code, the same one the code folder pushes to.
func TestCodeRule(t *testing.T) {
	const repo = "https://git.example/octo/archive"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"no repository in the folder", goodFiles(), "ok code: " + repo},
		{"same address", withCode("git@git.example:octo/archive.git"), "ok code: " + repo},
		{"another address", withCode("https://other.example/octo/archive"),
			"missing code: the code folder pushes to https://other.example/octo/archive, the post names " + repo + " — make them the same"},
		{"same address with a password", withCode("https://deployer:s3cret-pw@git.example/octo/archive"), "ok code: " + repo},
		{"another address with a password", withCode("https://deployer:s3cret-pw@other.example/octo/archive"),
			"missing code: the code folder pushes to https://other.example/octo/archive, the post names " + repo + " — make them the same"},
		{"no link under Code", withPost("The repository is [octo/archive]("+repo+").", "Coming soon."),
			"missing code: add a link to your public repository under ## Code"},
		{"one path part only", withPost("The repository is [octo/archive]("+repo+").", "See https://git.example/octo."),
			"missing code: add a link to your public repository under ## Code"},
	} {
		f := newValFixture(t, goodRules, tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if strings.Contains(out, "s3cret-pw") {
			t.Fatalf("%s: a password is never printed:\n%s", tc.name, out)
		}
		if got := ruleLine(t, out, "code"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	f := newValFixture(t, goodRules, map[string]string{"post.md": goalsPost, "code/README.md": "# Goals\n"})
	out, _ := f.run("2027-01-10T10:00:00Z")
	if strings.Contains(out, " code: ") {
		t.Fatalf("prompt without public_code: no code line:\n%s", out)
	}
}

// 16: a link or a picture under Demo, else anywhere in the post.
func TestDemoRule(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"picture", goodFiles(), "ok demo: a link or a picture under ## Demo"},
		{"nothing", withPost("![The archive page](shot.png)", "Coming soon."), "missing demo: a link to the deployed project, a demo video, or screenshots under ## Demo"},
		{"no Demo heading, link elsewhere", withPost("## Demo\n![The archive page](shot.png)", ""), "ok demo: a link or a picture under ## Demo"},
		{"bracketed alt text still counts as a picture", withPost("![The archive page](shot.png)", "![The archive page […]](shot.png)"), "ok demo: a link or a picture under ## Demo"},
	} {
		f := newValFixture(t, goodRules, tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "demo"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	f := newValFixture(t, goodRules, postFiles(goalsPost))
	out, _ := f.run("2027-01-10T10:00:00Z")
	if strings.Contains(out, " demo: ") {
		t.Fatalf("prompt without demo: no demo line:\n%s", out)
	}
}

// 17: prior work credited under a heading or stated in a line; not asked: no line.
func TestPriorWorkRule(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"under a heading", goodFiles(), "ok prior work: credited under ## Prior work"},
		{"a line", withPost("## Prior work\nBuilt on the archive script from last year.", "Prior work: none"), "ok prior work: stated in a Prior work: line"},
		{"nothing", withPost("## Prior work\nBuilt on the archive script from last year.", ""), "missing prior work: name the prior work you built on, with a link, or write \"Prior work: none\""},
		{"empty heading", withPost("Built on the archive script from last year.", ""), "missing prior work: name the prior work you built on, with a link, or write \"Prior work: none\""},
		{"US spelling", withPost("## Prior work\nBuilt on the archive script from last year.", "## Acknowledgments\nBuilt on the archive script from last year."),
			"ok prior work: credited under ## Acknowledgments"},
	} {
		f := newValFixture(t, goodRules, tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "prior work"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	f := newValFixture(t, strings.Replace(goodRules, `"credit_prior_work": true`, `"credit_prior_work": false`, 1), goodFiles())
	out, _ := f.run("2027-01-10T10:00:00Z")
	if strings.Contains(out, " prior work: ") {
		t.Fatalf("credit not asked: no prior work line:\n%s", out)
	}
	f = newValFixture(t, strings.Replace(goodRules, `"credit_prior_work": true`, `"credit_prior_work": "not found"`, 1), goodFiles())
	out, _ = f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "prior work"); got != "you must check prior work: not found — read the rules page" {
		t.Fatalf("not found: %q", got)
	}
}

// 18: English function words in the post; another script is missing; else the person reads.
func TestLanguageRule(t *testing.T) {
	russian := strings.Replace(goodPost, "A page that shows the year month by month.",
		"Привет мир, это мой архив за год. Здесь собраны все записи и заметки, которые я делал каждый месяц и неделю.", 1)
	latin := "---\ntitle: Archive\ntags: [testchallenge]\nprompt: archive\n---\n" +
		"Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua.\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"english", goodFiles(), "ok language: English"},
		{"another script", map[string]string{"post.md": russian}, "missing language: the post is not in English; en is the challenge's language"},
		{"cannot tell", map[string]string{"post.md": latin}, "you must check language: the script cannot tell — read the post yourself"},
	} {
		f := newValFixture(t, goodRules, tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "language"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	f := newValFixture(t, strings.Replace(goodRules, `"ai_allowed": "yes", "language": "en",`, `"ai_allowed": "yes", "language": "fr",`, 1), goodFiles())
	out, _ := f.run("2027-01-10T10:00:00Z")
	if got := ruleLine(t, out, "language"); got != "you must check language: the script checks English only; fr is asked" {
		t.Fatalf("other language: %q", got)
	}
	f = newValFixture(t, strings.Replace(goodRules, `"ai_allowed": "yes", "language": "en",`, `"ai_allowed": "yes",`, 1), goodFiles())
	out, _ = f.run("2027-01-10T10:00:00Z")
	if strings.Contains(out, " language: ") {
		t.Fatalf("no language asked: no line:\n%s", out)
	}
}

// 19: no secret, address, home path or secret file in post.md or code.
func TestPrivateRule(t *testing.T) {
	key := "AIza" + strings.Repeat("a", 35)
	dirty := "API_KEY = \"" + key + "\"\npassword: \"hunter2hunter2hunter2\"\nmail me: someone@mail.example.org\n"
	files := goodFiles()
	files["code/config.py"] = dirty
	f := newValFixture(t, goodRules, files)
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	want := "missing private: code/config.py:1 — an API key; code/config.py:2 — a password; code/config.py:3 — an e-mail address" +
		" — remove it before the post or the repository is public"
	if got := ruleLine(t, out, "private"); got != want {
		t.Fatalf("findings:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(out, key) || strings.Contains(out, "hunter2") || strings.Contains(out, "someone@") {
		t.Fatalf("the finding itself must never be printed:\n%s", out)
	}

	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"clean", goodFiles(), "ok private: nothing found in 2 files"},
		{"skipped folders and templates", map[string]string{"post.md": goodPost, "code/node_modules/x/index.js": "token = " + strings.Repeat("t", 20) + "\n",
			"code/.git/config": "[remote \"origin\"]\n\turl = https://example.com/octo/archive\n", "code/.env.example": "API_KEY=\n",
			"code/vendor/lib.go": "const Key = \"AKIA" + strings.Repeat("B", 16) + "\"\n"}, "ok private: nothing found in 2 files"},
		{"placeholders", map[string]string{"post.md": goodPost, "code/README.md": "token: your-token-here\napi_key = <your key>\nOPENAI_KEY=sk-" + strings.Repeat("x", 24) + "\npassword = xxxxxxxxxxxxxxxx\n"},
			"ok private: nothing found in 2 files"},
		{"a secret file", map[string]string{"post.md": goodPost, "code/.env": "A=1\n", "code/certs/server.pem": "x\n", "code/id_ed25519": "x\n", "code/keys/signing.key": "x\n"},
			"missing private: code/.env — a secret file; code/certs/server.pem — a secret file; code/id_ed25519 — a secret file; code/keys/signing.key — a secret file — remove it before the post or the repository is public"},
		{"a service account home", map[string]string{"post.md": goodPost, "code/README.md": "Cache in /home/_apt/cache and /var/lib/app.\n"},
			"ok private: nothing found in 2 files"},
		{"home paths", map[string]string{"post.md": goodPost, "code/README.md": "# Archive\nRun from /Users/someone/Desktop/archive (or /home/_apt/cache).\nPath C:\\Users\\someone\\archive on Windows.\n"},
			"missing private: code/README.md:2 — a home path; code/README.md:3 — a home path — remove it before the post or the repository is public"},
		{"a local address in the post", withPost("A page that shows the year month by month.", "Served from http://192.168.1.20:8080 and http://printer.local/."),
			"missing private: post.md:9 — a local network address — remove it before the post or the repository is public"},
		{"localhost setup prose", withPost("Weekend work with plain HTML.", "Weekend work with plain HTML.\nTo run it: `npm start`, then open http://localhost:3000 or http://127.0.0.1:3000/."),
			"ok private: nothing found in 2 files"},
		{"a binary file is skipped", map[string]string{"post.md": goodPost, "code/shot.png": "\x89PNG\x00\x10" + key + "\n", "code/README.md": "# Archive\n"},
			"ok private: nothing found in 2 files"},
	} {
		f = newValFixture(t, goodRules, tc.files)
		out, _ = f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "private"); got != tc.want {
			t.Fatalf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// 19 (friction 4): private lists every finding (no three-item cap), and
// a person-confirmed mark bound to file, line and a hash of that line's
// text leaves it out of the report and is counted; an agent's
// unconfirmed proposal changes nothing, and a changed line is asked
// about again.
func TestPrivateReviewedMark(t *testing.T) {
	line := `password: "hunter2hunter2hunter2"`
	baseFiles := func(configLine string) map[string]string {
		return map[string]string{"post.md": goodPost, "shot.png": "png", "code/config.py": configLine + "\n"}
	}
	withMark := func(configLine, mark string) map[string]string {
		files := baseFiles(configLine)
		files["private-reviewed.json"] = mark
		return files
	}

	// No sidecar file at all: every finding is still reported, in full.
	f := newValFixture(t, goodRules, baseFiles(line))
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	want := "missing private: code/config.py:1 — a password — remove it before the post or the repository is public"
	if got := ruleLine(t, out, "private"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	sum := sha256.Sum256([]byte(line))
	hash := hex.EncodeToString(sum[:])
	proposed := fmt.Sprintf(`{"entries":[{"file":"code/config.py","line":1,"kind":"a password","hash":%q,"confirmed":false}]}`, hash)
	confirmed := fmt.Sprintf(`{"entries":[{"file":"code/config.py","line":1,"kind":"a password","hash":%q,"confirmed":true}]}`, hash)

	// An agent may propose a mark; unconfirmed, it changes nothing.
	f = newValFixture(t, goodRules, withMark(line, proposed))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); got != want {
		t.Fatalf("an unconfirmed proposal must not suppress the finding: got %q, want %q", got, want)
	}

	// Once the person confirms it, the finding is left out and counted.
	f = newValFixture(t, goodRules, withMark(line, confirmed))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "private"); got != "ok private: nothing found in 2 files (1 marked reviewed)" {
		t.Fatalf("a confirmed mark must suppress the finding and report it: %q", got)
	}

	// The same mark, but the line changed since: it asks again.
	changedLine := `password: "hunter2hunter2hunter3"`
	f = newValFixture(t, goodRules, withMark(changedLine, confirmed))
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	wantChanged := "missing private: code/config.py:1 — a password — remove it before the post or the repository is public"
	if got := ruleLine(t, out, "private"); got != wantChanged {
		t.Fatalf("a changed line must be asked about again: got %q, want %q", got, wantChanged)
	}
}

// 19: a secret file's review mark is bound to a hash of its own
// contents, not its name, so editing the file after marking asks again
// even though the file keeps the same name.
func TestPrivateReviewedMarkHashesSecretFileContents(t *testing.T) {
	first := "DB_PASS=firstvalue\n"
	sum := sha256.Sum256([]byte(first))
	hash := hex.EncodeToString(sum[:])
	mark := fmt.Sprintf(`{"entries":[{"file":"code/.env","line":0,"kind":"a secret file","hash":%q,"confirmed":true}]}`, hash)

	files := map[string]string{"post.md": goodPost, "shot.png": "png", "code/.env": first, "private-reviewed.json": mark}
	f := newValFixture(t, goodRules, files)
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "private"); got != "ok private: nothing found in 1 files (1 marked reviewed)" {
		t.Fatalf("mark on matching file contents must suppress the finding: %q", got)
	}

	// Same file name, new real secret inside: the old mark (bound to the
	// old contents) must not hide it.
	files["code/.env"] = "DB_PASS=AKIA1234567890ABCDEF\n"
	f = newValFixture(t, goodRules, files)
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); !strings.Contains(got, "code/.env — a secret file") {
		t.Fatalf("edited secret file contents must be asked about again: %q", got)
	}
}

// 19: the review key carries kind, so marking one kind of finding on a
// line never hides a different kind on the same line.
func TestPrivateReviewedMarkKindDoesNotHideOtherKindsOnSameLine(t *testing.T) {
	line := "path /Users/alexsecret and key AKIA1234567890ABCDEF"
	sum := sha256.Sum256([]byte(line))
	hash := hex.EncodeToString(sum[:])
	mark := fmt.Sprintf(`{"entries":[{"file":"code/a.py","line":1,"kind":"a home path","hash":%q,"confirmed":true}]}`, hash)

	files := map[string]string{"post.md": goodPost, "shot.png": "png", "code/a.py": line + "\n", "private-reviewed.json": mark}
	f := newValFixture(t, goodRules, files)
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	want := "missing private: code/a.py:1 — an access key (1 marked reviewed) — remove it before the post or the repository is public"
	if got := ruleLine(t, out, "private"); got != want {
		t.Fatalf("marking the home path must not hide the access key on the same line: got %q, want %q", got, want)
	}
}

// 19: the entry's own `code` link is followed to its target folder, so a
// linked repository is scanned, not silently skipped; a link found
// inside that target which leads outside it is named a finding, never
// opened.
func TestPrivateRuleFollowsCodeSymlinkButNotLinksOutOfIt(t *testing.T) {
	files := goodFiles()
	delete(files, "code/README.md")
	f := newValFixture(t, goodRules, files)

	linkedRepo := filepath.Join(f.root, "linked-repo")
	if err := os.MkdirAll(linkedRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linkedRepo, ".env"), []byte("AWS_SECRET=AKIA1234567890ABCDEF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	codePath := filepath.Join(f.entry, "code")
	if err := os.RemoveAll(codePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(linkedRepo, codePath); err != nil {
		t.Fatal(err)
	}
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); !strings.Contains(got, "code/.env — a secret file") {
		t.Fatalf("a secret in the entry's own linked code folder must be found: %q", got)
	}

	outside := filepath.Join(f.root, "outside-secret")
	if err := os.WriteFile(outside, []byte("AKIA1234567890ABCDEF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linkedRepo, "escape.env")); err != nil {
		t.Fatal(err)
	}
	out, code = f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); !strings.Contains(got, "code/escape.env — a link outside the entry") {
		t.Fatalf("a link out of the linked repository must be named, not opened: %q", got)
	}
}

// 19 (story 2f966adfefed): a folder that holds a link
// to itself inside `code` (code/loop -> code) must not grow the walk
// without end — it once read 84 GB and was killed by the OS twice. The
// fix never follows any link found inside code, so the walk ends by
// itself; the loop is named, not opened. Small folder, and the walk
// itself (the script's own build is warmed first and excluded) is
// bounded to 5 s: a regression would fail this test, not the machine.
// Never run this case against code that still follows such a link.
func TestPrivateRuleEndsOnALinkLoopInsideCode(t *testing.T) {
	files := goodFiles()
	f := newValFixture(t, goodRules, files)
	f.run("2027-01-10T10:00:00Z") // warm the build cache before timing the walk

	codePath := filepath.Join(f.entry, "code")
	if err := os.Symlink(codePath, filepath.Join(codePath, "loop")); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, code := f.runCtx(ctx, "2027-01-10T10:00:00Z")
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("the walk through code did not end within 5s:\n%s", out)
	}
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); !strings.Contains(got, "code/loop — a link, not read") {
		t.Fatalf("a link looping inside code must be named, not followed: %q", got)
	}
}

// 19 (same review): a file that cannot be read is named "cannot be
// read (...)", never passed over as if it were ok.
func TestPrivateRuleNamesAnUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	files := goodFiles()
	files["code/locked.txt"] = "secret=redacted\n"
	f := newValFixture(t, goodRules, files)
	f.run("2027-01-10T10:00:00Z") // warm the build cache before timing the walk
	locked := filepath.Join(f.entry, "code", "locked.txt")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o644) })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, code := f.runCtx(ctx, "2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); !strings.Contains(got, "code/locked.txt — cannot be read") {
		t.Fatalf("an unreadable file must be named, not passed over as ok: %q", got)
	}
}

// 19: every match on a line is judged on its own, so an allowed
// placeholder earlier on a line never hides a real finding later on the
// same line.
func TestPrivateRuleEveryMatchOnALineIsJudged(t *testing.T) {
	files := goodFiles()
	files["code/a.py"] = "token sk-" + strings.Repeat("x", 20) + " and sk-REALSECRETKEY1234567890\n"
	f := newValFixture(t, goodRules, files)
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "private"); !strings.Contains(got, "code/a.py:1 — a token") {
		t.Fatalf("a real token after a placeholder on the same line must still be found: %q", got)
	}
}

// 19: a private-reviewed.json that cannot be read or parsed is named on
// the line, with the fix, and drops no finding — it is never ignored in
// silence.
func TestPrivateRuleBrokenReviewedJSONIsNamedNotSilent(t *testing.T) {
	files := goodFiles()
	files["private-reviewed.json"] = "not json {"
	f := newValFixture(t, goodRules, files)
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	got := ruleLine(t, out, "private")
	if !strings.Contains(got, "private-reviewed.json") || !strings.Contains(got, "fix it") {
		t.Fatalf("a broken private-reviewed.json must be named with its fix, not ignored in silence: %q", got)
	}
}

// 20: every picture has a text, and a file source beside post.md.
func TestImagesRule(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a picture with a text", goodFiles(), "ok images: 1 pictures, each with a text"},
		{"no text", withPost("![The archive page](shot.png)", "![](shot.png)"), "missing images: shot.png: describe the picture"},
		{"file not there", withPost("![The archive page](shot.png)", "![The archive page](missing.png)"), "missing images: missing.png is not beside post.md"},
		{"html picture", withPost("![The archive page](shot.png)", `<img src="shot.png">`), "missing images: shot.png: describe the picture"},
		{"html picture with a text", withPost("![The archive page](shot.png)", `<img alt="The archive page" src="https://example.com/s.png">`), "ok images: 1 pictures, each with a text"},
		{"bracketed alt text is still counted and checked", withPost("![The archive page](shot.png)", "![The archive page […]](shot.png)"), "ok images: 1 pictures, each with a text"},
		{"bracketed alt text with no text beside it still fails", withPost("![The archive page](shot.png)", "![[…]](missing.png)"), "missing images: missing.png is not beside post.md"},
		{"none", postFiles(noLinkPost), "ok images: none"},
	} {
		f := newValFixture(t, goodRules, tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "images"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// 21: AI help allowed says what the post names; not allowed or not found is for the person.
func TestAIRule(t *testing.T) {
	withAI := withPost("Weekend work with plain HTML.", "Weekend work with plain HTML, with Claude for the first draft.")
	disclaimer := withPost("Weekend work with plain HTML.", "Weekend work with plain HTML.\nNo AI help was used.")
	for _, tc := range []struct {
		name, allowed string
		files         map[string]string
		want          string
	}{
		{"allowed, none named", "yes", goodFiles(), "ok ai: AI help is allowed; the post names no AI tool"},
		{"allowed, one named", "yes", withAI, "ok ai: AI help is allowed; the post names Claude"},
		{"allowed, a disclaimer", "yes", disclaimer, "ok ai: AI help is allowed; the post names no AI tool"},
		{"not allowed, one named", "no", withAI, "missing ai: AI help is not allowed in this challenge"},
		{"not allowed, the general word", "no", withPost("Weekend work with plain HTML.", "Weekend work with plain HTML and some AI for the text."), "missing ai: AI help is not allowed in this challenge"},
		{"not allowed, a disclaimer", "no", disclaimer, "you must check ai: only you can say that no AI help was used"},
		{"not allowed, none named", "no", goodFiles(), "you must check ai: only you can say that no AI help was used"},
		{"not found", "not found", goodFiles(), "you must check ai: not found — read the rules page about AI help"},
	} {
		f := newValFixture(t, strings.Replace(goodRules, `"ai_allowed": "yes"`, `"ai_allowed": "`+tc.allowed+`"`, 1), tc.files)
		out, _ := f.run("2027-01-10T10:00:00Z")
		if got := ruleLine(t, out, "ai"); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// standin is an HTTP proxy on 127.0.0.1: it answers each request with a
// set status (else 200) and records what was asked and by which client.
type standin struct {
	mu     sync.Mutex
	status map[string]int
	seen   []string
}

func (s *standin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.seen = append(s.seen, r.Method+" "+r.URL.String()+" "+r.Header.Get("User-Agent"))
	s.mu.Unlock()
	code, ok := s.status[r.URL.String()]
	if !ok {
		code = 200
	}
	if code >= 300 && code < 400 {
		w.Header().Set("Location", "https://elsewhere.example/x")
	}
	w.WriteHeader(code)
}

// asked counts the GETs for one address.
func (s *standin) asked(u string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, line := range s.seen {
		if line == "GET "+u+" challenge-guide" {
			n++
		}
	}
	return n
}

// onlineRules and onlinePost are the good files with plain http addresses,
// so the stand-in proxy receives them without TLS.
var onlineRules = strings.ReplaceAll(goodRules, "https://", "http://")
var onlinePost = strings.ReplaceAll(goodPost, "https://", "http://")

// 14 and 15 with --online: each link fetched once with the client name
// challenge-guide; 2xx and 3xx answer; a repository that is 4xx is not public.
func TestOnlineLinks(t *testing.T) {
	const page, repo = "http://example.com/challenges/test", "http://git.example/octo/archive"
	st := &standin{status: map[string]int{}}
	srv := httptest.NewServer(st)
	defer srv.Close()
	proxy := []string{"HTTP_PROXY=" + srv.URL, "http_proxy=" + srv.URL, "NO_PROXY=", "no_proxy="}

	f := newValFixture(t, onlineRules, postFiles(onlinePost))
	f.env = proxy
	out, code := f.run("2027-01-10T10:00:00Z", "--online")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "links"); got != "ok links: 2 links opened" {
		t.Fatalf("opened: %q", got)
	}
	if got := ruleLine(t, out, "code"); got != "ok code: "+repo {
		t.Fatalf("code online: %q", got)
	}
	if st.asked(page) != 1 || st.asked(repo) != 1 {
		t.Fatalf("each link once, got %v", st.seen)
	}

	f = newValFixture(t, onlineRules, postFiles(onlinePost))
	out, _ = f.run("2027-01-10T10:00:00Z")
	if st.asked(page) != 1 || st.asked(repo) != 1 {
		t.Fatalf("without --online nothing is opened, got %v", st.seen)
	}

	// an anchor and a mail address are never fetched
	onlineWithAnchor := goodFiles()
	onlineWithAnchor["post.md"] = strings.Replace(onlinePost, "Weekend work with plain HTML.",
		"Weekend work with plain HTML. See [the demo](#demo) or [write us](mailto:team@example.com).", 1)
	f = newValFixture(t, onlineRules, onlineWithAnchor)
	f.env = proxy
	out, code = f.run("2027-01-10T10:00:00Z", "--online")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "links"); got != "ok links: 2 links opened" {
		t.Fatalf("anchor and mail address online: %q", got)
	}
	if st.asked(page) != 2 || st.asked(repo) != 2 {
		t.Fatalf("only the two web links are fetched, got %v", st.seen)
	}

	st.status[repo] = 404
	f = newValFixture(t, onlineRules, postFiles(onlinePost))
	f.env = proxy
	out, code = f.run("2027-01-10T10:00:00Z", "--online")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "links"); got != "missing links: "+repo+" — 404 Not Found — open each and fix it" {
		t.Fatalf("404: %q", got)
	}
	if got := ruleLine(t, out, "code"); got != "missing code: the repository is not public or the link is wrong ("+repo+" answered 404 Not Found)" {
		t.Fatalf("repository 404: %q", got)
	}

	st.status[repo] = 302
	f = newValFixture(t, onlineRules, postFiles(onlinePost))
	f.env = proxy
	out, code = f.run("2027-01-10T10:00:00Z", "--online")
	wantCode(t, out, code, 0)
	if got := ruleLine(t, out, "links"); got != "ok links: 2 links opened" {
		t.Fatalf("redirect answers: %q", got)
	}
	if got := ruleLine(t, out, "code"); got != "you must check code: "+repo+" answered 302 Found — open it in a private browser window" {
		t.Fatalf("repository redirect: %q", got)
	}

	f = newValFixture(t, onlineRules, postFiles(onlinePost))
	f.env = []string{"HTTP_PROXY=http://127.0.0.1:1", "http_proxy=http://127.0.0.1:1", "NO_PROXY=", "no_proxy="}
	out, code = f.run("2027-01-10T10:00:00Z", "--online")
	wantCode(t, out, code, 1)
	if got := ruleLine(t, out, "links"); got != "missing links: "+page+" — no answer; "+repo+" — no answer — open each and fix it" {
		t.Fatalf("no answer: %q", got)
	}
}

// finderRules is the same made-up challenge in the finder's record shape.
const finderRules = `{
  "name": "Test Challenge", "challenge_url": "https://example.com/challenges/test",
  "contest_rules_url": "https://example.com/page/test-rules", "official_rules_url": "https://example.com/page/official-rules",
  "dates": {"opens_at": "2026-12-30T09:00:00-08:00", "closes_at": "2027-01-17T23:59:00-08:00"},
  "eligibility": {"team_allowed": false, "min_age_years": 18, "language_for_prizes": "en", "ai_help_allowed": true,
    "max_entries_per_prompt": 1, "prior_work_rule": "Any prior work must be credited explicitly."},
  "prompts": [
    {"id": "archive", "title": "Build Your Archive", "required_tags": ["testchallenge"],
     "required_headings": ["## What I Built", "## Demo", "## Code", "## How I Built It"],
     "optional_headings": ["## Prize Categories"], "requires_public_repo": true, "requires_demo": true},
    {"id": "goals", "title": "Write About Your Goals", "required_tags": ["testchallenge"],
     "required_headings": [], "optional_headings": [], "requires_public_repo": false, "requires_demo": false}
  ]
}`

// The finder's record shape reads the same as the contract's shape.
func TestFinderRecord(t *testing.T) {
	f := newValFixture(t, finderRules, goodFiles())
	out, code := f.run("2027-01-10T10:00:00Z")
	wantCode(t, out, code, 0)
	for prefix, want := range map[string]string{
		"ok date:":                 "ok date: ends 2027-01-17T23:59:00-08:00, 7 days left",
		"ok tags:":                 "ok tags: testchallenge present",
		"ok sections:":             "ok sections: 4 required sections filled, 0 optional present",
		"ok one entry per prompt:": "ok one entry per prompt: limit 1, no other entry for Build Your Archive",
		"ok code:":                 "ok code: https://git.example/octo/archive",
		"ok demo:":                 "ok demo: a link or a picture under ## Demo",
		"ok prior work:":           "ok prior work: credited under ## Prior work",
		"ok language:":             "ok language: English",
		"ok ai:":                   "ok ai: AI help is allowed; the post names no AI tool",
		"you must check team:":     "you must check team: teams are not allowed; this entry is one person's own",
		"you must check age:":      "you must check age: only you can say you are 18 or older",
		"you must check terms:":    "you must check terms: only you accept the rules pages: https://example.com/page/test-rules, https://example.com/page/official-rules",
	} {
		if got := line(t, out, prefix); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if !strings.HasPrefix(out, "Test Challenge: https://example.com/challenges/test ; https://example.com/page/test-rules ; https://example.com/page/official-rules — clock: ") {
		t.Fatalf("first line:\n%s", out)
	}
	f = newValFixture(t, finderRules, map[string]string{"post.md": goalsPost})
	out, _ = f.run("2027-01-10T10:00:00Z")
	if strings.Contains(out, " code: ") || strings.Contains(out, " demo: ") {
		t.Fatalf("prompt without needs: no code or demo line:\n%s", out)
	}
}

// privateTuple is one (file, line, kind) private finding, comparable so
// the two scanners' reports can be compared ignoring order.
type privateTuple struct {
	file string
	line int
	kind string
}

func (p privateTuple) String() string { return fmt.Sprintf("%s:%d: %s", p.file, p.line, p.kind) }

// parsePrivateMissing parses validate.bsh's "missing private: ..." line
// ("file — kind; file:line — kind; ...", line 0 for a whole-file finding)
// into tuples comparable with stages.go's PrivateFinding.
func parsePrivateMissing(t *testing.T, missingLine string) []privateTuple {
	t.Helper()
	text := strings.TrimPrefix(missingLine, "missing private: ")
	text = strings.TrimSuffix(text, " — remove it before the post or the repository is public")
	if i := strings.Index(text, " ("); i >= 0 {
		text = text[:i]
	}
	if i := strings.Index(text, " — private-reviewed.json"); i >= 0 {
		text = text[:i]
	}
	var out []privateTuple
	for _, part := range strings.Split(text, "; ") {
		fileAndLine, kind, ok := strings.Cut(part, " — ")
		if !ok {
			t.Fatalf("cannot parse private finding %q", part)
		}
		file, line := fileAndLine, 0
		if i := strings.LastIndex(fileAndLine, ":"); i >= 0 {
			if n, err := strconv.Atoi(fileAndLine[i+1:]); err == nil {
				file, line = fileAndLine[:i], n
			}
		}
		out = append(out, privateTuple{file, line, kind})
	}
	return out
}

// parseGoFindings parses ScanEntryPrivateFindings' "file:line: kind" strings.
func parseGoFindings(t *testing.T, findings []string) []privateTuple {
	t.Helper()
	var out []privateTuple
	for _, s := range findings {
		i := strings.Index(s, ": ")
		if i < 0 {
			t.Fatalf("cannot parse finding %q", s)
		}
		fileAndLine, kind := s[:i], s[i+2:]
		j := strings.LastIndex(fileAndLine, ":")
		if j < 0 {
			t.Fatalf("cannot parse finding %q", s)
		}
		line, err := strconv.Atoi(fileAndLine[j+1:])
		if err != nil {
			t.Fatalf("cannot parse finding %q", s)
		}
		out = append(out, privateTuple{fileAndLine[:j], line, kind})
	}
	return out
}

func sortedTuples(in []privateTuple) []string {
	var out []string
	for _, p := range in {
		out = append(out, p.String())
	}
	sort.Strings(out)
	return out
}

// validate.bsh and the guide's own ScanEntryPrivateFindings must name the
// same (file, line, kind) for the same private findings: CONTRACT.md's "a
// mark honored by one is honored by the other" (G-13) only holds when
// both scanners agree on a finding's kind name and line.
func TestPrivateScannersAgreeOnKindAndLine(t *testing.T) {
	files := map[string]string{
		"post.md":        goodPost,
		"code/.env":      "A=1\n",
		"code/config.py": "password = \"hunter2hunter2hunter2\"\n",
		"code/notes.txt": "Run from /Users/alexsecret/Desktop/archive and mail alex@realmail.test.\n",
	}
	f := newValFixture(t, goodRules, files)
	out, code := f.run("2026-12-30T12:00:00-08:00")
	if code != 1 {
		t.Fatalf("expected validate.bsh to exit 1 on unreviewed private findings, got %d:\n%s", code, out)
	}
	bashFindings := parsePrivateMissing(t, ruleLine(t, out, "private"))

	goRaw, err := ScanEntryPrivateFindings(f.entry, "")
	if err != nil {
		t.Fatalf("ScanEntryPrivateFindings: %v", err)
	}
	goFindings := parseGoFindings(t, goRaw)

	got, want := sortedTuples(goFindings), sortedTuples(bashFindings)
	if len(got) == 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("scanners disagree:\n validate.bsh: %v\n guide scanner:  %v", want, got)
	}
}

// END OF TESTS
