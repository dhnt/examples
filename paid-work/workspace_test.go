package paidwork

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAwardWorkspace(t *testing.T) {
	r := newRig(t)
	r.dir = r.home
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.home, name), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "HOME="+r.home)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(r.home, "init", "-b", "main", "source")
	src := filepath.Join(r.home, "source")
	commit := func(dir string) {
		git(dir, "-c", "user.name=fixture", "-c", "user.email=fixture", "commit", "--allow-empty", "-m", "fixture")
	}
	commit(src)
	write("base", git(src, "rev-parse", "HEAD"))
	if err := os.Mkdir(r.home+"/bin", 0700); err != nil {
		t.Fatal(err)
	}
	write("bin/git", `#!/bin/sh
[ "$GIT_CONFIG_VALUE_2" = /dev/null ] && [ "$GIT_CONFIG_VALUE_3" = false ] || exit 88
case "$1" in
fetch) [ "$2" = https://github.com/org/project.git ] || exit 2
 [ ! -f "$HOME/interrupt" ] || exit 1
 exec /usr/bin/git fetch "$HOME/source" "$3" ;;
push) [ "$2" = https://github.com/bidder/project.git ] || exit 2
 echo "$3" > "$HOME/pushed"; exit 0 ;;
*) exec /usr/bin/git "$@" ;;
esac
`)
	write("door", `#!/bin/sh
echo "$*" >> "$FAKE_LOG"
case "$*" in
"sprint budget capabilities --json") echo '{"checked_delivery":true}' ;;
"group apply "*) echo '{}' ;;
"sprint budget show 42 --json") echo "$FAKE_BUDGET" ;;
"profile show --json") echo "{\"profile\":{\"id\":\"$FAKE_STATE\"}}" ;;
"profile show owner --json")
 [ "$FAKE_SCENARIO" != hidden ] || { echo '404 profile not found' >&2; exit 1; }
 [ "$FAKE_SCENARIO" != offline ] || { echo 'connection refused' >&2; exit 1; }
 [ "$FAKE_SCENARIO" != cached ] || { echo '{"cached":true,"profile":{"id":"owner","card":{"tags":[]}}}'; exit; }
 echo "{\"profile\":{\"id\":\"owner\",\"card\":{\"tags\":[\"$FAKE_SCENARIO\"]}}}" ;;
"gh api user") [ ! -f "$HOME/wrong" ] || { echo '{"id":11,"login":"bidder"}'; exit; }; echo '{"id":7,"login":"bidder"}' ;;
"gh api repos/org/project") [ ! -f "$HOME/replaced" ] || { echo '{"id":12,"full_name":"org/project","private":false,"default_branch":"main"}'; exit; }; echo '{"id":5,"full_name":"org/project","private":false,"default_branch":"main"}' ;;
"gh api repos/org/project/commits/main") echo "{\"sha\":\"$(cat "$HOME/base")\"}" ;;
"gh repo fork org/project --clone=false --remote=false") touch "$HOME/fork" ;;
"gh api repos/bidder/project")
 [ -f "$HOME/fork" ] || exit 1
 [ ! -f "$HOME/unrelated" ] || { echo '{"id":6,"full_name":"bidder/project","fork":true,"parent":{"id":4},"owner":{"id":7}}'; exit; }
 echo '{"id":6,"full_name":"bidder/project","fork":true,"parent":{"id":5},"owner":{"id":7}}' ;;
"gh api repos/org/project/pulls?"*)
 [ -f "$HOME/open" ] || { echo '[]'; exit; }
 pushed=$(cat "$HOME/pushed")
 ref=${pushed#*:refs/heads/}
 echo "[{\"number\":8,\"state\":\"open\",\"user\":{\"id\":7},\"head\":{\"ref\":\"$ref\",\"sha\":\"${pushed%%:*}\",\"repo\":{\"id\":6,\"fork\":true,\"owner\":{\"id\":7}}},\"base\":{\"ref\":\"main\",\"repo\":{\"id\":5}}}]" ;;
"gh api repos/org/project/pulls -f "*) [ ! -f "$HOME/interrupt" ] || exit 1; touch "$HOME/open" ;;
*) exit 44 ;;
esac
`)
	if err := os.MkdirAll(r.home+"/.bashy/paid-work/jobs", 0700); err != nil {
		t.Fatal(err)
	}
	r.state = "owner"
	r.budget = `{"sprint":42,"contract":true,"min_cents":1234567,"stories":[{"story":"abcdef123456","title":"Fix display\u001b"}],"onboarding":{"customer":"owner","account":"worker","repository":"org/project","repository_id":5,"github":"previous","github_id":7,"checks":"unit@9","deadline":"2099-01-01T00:00:00Z","circle":"team","stories":{"abcdef123456":"digest"}}}`
	run := func(ok bool, args ...string) string {
		t.Helper()
		out, code := r.run(args...)
		if (code == 0) != ok {
			t.Fatalf("%s %d %s", args[1], code, out)
		}
		return out
	}
	write(".bashy/paid-work/jobs/42.env", "job_team='my crew'\n")
	if out := run(false, "job", "link", "42"); !strings.Contains(out, "team name") || !strings.Contains(out, "job link 42") {
		t.Fatal(out)
	}
	write(".bashy/paid-work/jobs/42.env", "job_team=crew\n")
	budget := r.budget
	r.budget = strings.Replace(budget, `"stories":[`, `"stories":[{"story":"other"},`, 1)
	if out := run(false, "job", "link", "42"); !strings.Contains(out, "exactly one story") {
		t.Fatal(out)
	}
	r.budget = budget
	out := run(true, "job", "link", "42")
	var link, tag string
	for _, v := range strings.Fields(out) {
		if strings.HasPrefix(v, "paid-work://") {
			link = v
		}
		if strings.HasPrefix(v, "award-") {
			tag = v
		}
	}
	if link == "" || tag == "" {
		t.Fatal(out)
	}
	decode := func(link string) map[string]any {
		t.Helper()
		data, err := base64.RawURLEncoding.DecodeString(filepath.Base(link))
		var obj map[string]any
		if err != nil || json.Unmarshal(data, &obj) != nil || strings.Contains(string(data), "1234567") {
			t.Fatal("invalid or priced award")
		}
		nonce, _ := obj["Nonce"].(string)
		if b, e := hex.DecodeString(nonce); e != nil || len(b) != 16 {
			t.Fatal("missing 128-bit nonce")
		}
		return obj
	}
	obj := decode(link)
	if strings.Contains(run(true, "job", "link", "42"), obj["Nonce"].(string)) {
		t.Fatal("repeated nonce")
	}
	start := func(ok bool) string { t.Helper(); return run(ok, "work", "start", link) }
	r.scenario = tag
	start(false)
	r.state = "worker"
	run(true, "work", "apply", "other/crew", "-m", "apply")
	run(true, "work", "apply", "owner/another", "-m", "apply")
	if !strings.Contains(start(false), "application") {
		t.Fatal("wrong owner or team")
	}
	run(true, "work", "apply", "owner/crew", "-m", "apply")
	for k, vals := range map[string][]string{"Repository": {"-org/project", "org/..", "ssh://org/project"}, "Commit": {"bad", strings.Repeat("z", 40)}, "Story": {"../outside"}} {
		for _, v := range vals {
			changed := decode(link)
			changed[k] = v
			b, _ := json.Marshal(changed)
			if !strings.Contains(run(false, "work", "start", "paid-work://award/owner/"+base64.RawURLEncoding.EncodeToString(b)), "onboarding link") {
				t.Fatalf("invalid %s", k)
			}
		}
	}
	for _, r.scenario = range []string{"hidden", "offline", "cached"} {
		if why := start(false); !strings.Contains(why, "live") {
			t.Fatal("need live card", r.scenario, why)
		}
	}
	r.scenario = tag
	run(false, "work", "start", strings.Replace(link, "/owner/", "/other/", 1))
	write("wrong", "1")
	start(false)
	remove := func(name string) {
		t.Helper()
		if err := os.Remove(filepath.Join(r.home, name)); err != nil {
			t.Fatal(err)
		}
	}
	remove("wrong")
	write("replaced", "1")
	start(false)
	remove("replaced")
	r.scenario = "withdrawn"
	start(false)
	if _, err := os.Stat(r.home + "/fork"); !os.IsNotExist(err) {
		t.Fatal("fork before authorization")
	}
	r.scenario = tag
	dir := "work-42-abcdef123456"
	write(dir, "unrelated")
	start(false)
	if err := os.Remove(r.home + "/" + dir); err != nil {
		t.Fatal(err)
	}
	commit(src)
	write("interrupt", "1")
	start(false)
	remove("interrupt")
	if _, err := os.Stat(r.home + "/fork"); err != nil {
		t.Fatal("missing fork after failed checkout")
	}
	write("unrelated", "1")
	start(false)
	remove("unrelated")
	out = start(true)
	for _, want := range []string{"Fix display", "another person", "No accepted amount", "\\x1b", "unit@9", "2099", dir} {
		if !strings.Contains(out, want) {
			t.Fatal(out)
		}
	}
	if got, _ := os.ReadFile(r.home + "/base"); string(got) != git(r.home+"/"+dir, "rev-parse", "HEAD") {
		t.Fatal("wrong base")
	}
	proof, err := os.ReadFile(r.home + "/" + dir + "/.git/paid-work")
	if err != nil || !strings.Contains(string(proof), link) || !strings.Contains(string(proof), tag) || !strings.Contains(string(proof), "Seen") {
		t.Fatal("no dated card receipt")
	}
	r.dir = filepath.Join(r.home, dir)
	if out := run(false, "work", "submit"); !strings.Contains(out, "Nothing to submit") {
		t.Fatal(out)
	}
	r.dir = r.home
	write(dir+"/draft", "keep")
	start(true)
	r.dir = r.home + "/" + dir
	out = start(true)
	if _, err := os.Lstat(filepath.Join(r.dir, dir)); !os.IsNotExist(err) {
		t.Fatal("work start nested a checkout")
	}
	if !strings.Contains(out, "Folder: .\n") || !strings.Contains(out, "Fix display") || !strings.Contains(out, "unit@9") || !strings.Contains(out, "2099") {
		t.Fatal(out)
	}
	if draft, _ := os.ReadFile(filepath.Join(r.dir, "draft")); string(draft) != "keep" {
		t.Fatal("lost draft")
	}
	if out := run(false, "work", "submit"); !strings.Contains(out, "Uncommitted changes") {
		t.Fatal(out)
	}
	git(r.dir, "add", "draft")
	commit(r.dir)
	var saved struct{ Seen string }
	if json.Unmarshal(proof, &saved) != nil || saved.Seen == "" {
		t.Fatal("missing start time")
	}
	for _, r.scenario = range []string{"hidden", "offline"} {
		out = run(false, "work", "submit")
		if strings.Contains(out, "withdrew") {
			t.Fatalf("%s: %s", r.scenario, out)
		}
		for _, want := range []string{"live owner card", "hidden", "connection", "try again", saved.Seen, "work is intact", "--after-withdrawal"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s: %s", r.scenario, out)
			}
		}
	}
	r.scenario = "cached"
	run(false, "work", "submit", "--after-withdrawal")
	r.scenario = "hidden"
	path := dir + "/.git/paid-work"
	remove(path)
	r.scenario = tag
	if out := start(false); !strings.Contains(out, "Missing start receipt") {
		t.Fatal(out)
	}
	r.scenario = "hidden"
	run(false, "work", "submit", "--after-withdrawal")
	for _, invalid := range []string{strings.Replace(string(proof), saved.Seen, "invalid", 1), strings.Replace(string(proof), tag, "other", 1)} {
		write(path, invalid)
		run(false, "work", "submit", "--after-withdrawal")
	}
	write(path, string(proof))
	if got, err := os.ReadFile(r.dir + "/draft"); err != nil || string(got) != "keep" {
		t.Fatal("lost work")
	}
	r.scenario = "withdrawn"
	out = run(false, "work", "submit")
	if !strings.Contains(out, "withdrew") || !strings.Contains(out, "--after-withdrawal") || !strings.Contains(out, "observed") {
		t.Fatal(out)
	}
	if _, err := os.Stat(r.home + "/pushed"); !os.IsNotExist(err) {
		t.Fatal("unexpected push")
	}
	r.scenario = tag
	write("interrupt", "1")
	run(false, "work", "submit")
	remove("interrupt")
	if _, err := os.Stat(r.home + "/pushed"); err != nil {
		t.Fatal("expected push before interrupted PR")
	}
	for _, r.scenario = range []string{"hidden", "withdrawn", tag} {
		if r.scenario != tag {
			out = run(true, "work", "submit", "--after-withdrawal")
		} else {
			out = run(true, "work", "submit")
		}
		if !strings.Contains(out, "https://github.com/org/project/pull/8") || !strings.Contains(out, "job check") {
			t.Fatal(out)
		}
		commit(r.dir)
	}
	calls, _ := os.ReadFile(r.log)
	if strings.Count(string(calls), "pulls -f ") != 2 || strings.Count(string(calls), "gh repo fork ") != 1 {
		t.Fatal(string(calls))
	}
}

func TestOwnerRejectsAnotherHeadOwner(t *testing.T) {
	r := approvalRig(t)
	// Keep the approved author, branch and fork ID, change just the PR head owner.
	doc := strings.Replace(approvalDoor, `"full_name":"worker/project","fork":true,"owner":{"id":20}`, `"full_name":"worker/project","fork":true,"owner":{"id":21}`, 1)
	if doc == approvalDoor {
		t.Fatal("missing head fixture")
	}
	if err := os.WriteFile(r.door, []byte(doc), 0700); err != nil {
		t.Fatal(err)
	}
	if out, code := r.run("job", "check", "1", "story123456", "--pr", "7"); code == 0 || !strings.Contains(out, "paid-work:") {
		t.Fatalf("wrong head owner: %d %s", code, out)
	}
}
