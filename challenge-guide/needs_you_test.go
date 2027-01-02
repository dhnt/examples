package challengeguide

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The stand-in bashy of these tests is this test program itself: a small
// launcher script runs it with needsStandInEnv set, and TestNeedsStandInBashy
// then plays `bashy approve request|show` over one folder of request views in
// the shape of bashy-approve-v1, and `bashy --bashsharp SCRIPT` for the
// stand-in validator. It never decides a request: `approve allow` and
// `approve deny` are refused and logged, so a test sees a guide that tried.
const needsStandInEnv = "CHALLENGE_GUIDE_NEEDS_STANDIN_DIR"

func TestNeedsStandInBashy(t *testing.T) {
	dir := os.Getenv(needsStandInEnv)
	if dir == "" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	os.Exit(needsStandIn(dir, args))
}

func needsStandIn(dir string, args []string) int {
	logf, _ := os.OpenFile(filepath.Join(dir, "calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintln(logf, strings.Join(args, " "))
	logf.Close()
	if len(args) >= 2 && args[0] == "--bashsharp" {
		cmd := exec.Command("/bin/sh", args[1:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return 1
		}
		return 0
	}
	if len(args) < 2 || args[0] != "approve" {
		fmt.Fprintln(os.Stderr, "stand-in bashy: unsupported command")
		return 2
	}
	switch args[1] {
	case "request":
		var title, key, kind, deadline string
		var refs []string
		var options []map[string]any
		for i := 2; i < len(args); i++ {
			next := func() string {
				i++
				if i < len(args) {
					return args[i]
				}
				return ""
			}
			switch args[i] {
			case "--kind":
				kind = next()
			case "--title":
				title = next()
			case "--key":
				key = next()
			case "--deadline":
				deadline = next()
			case "--ref":
				refs = append(refs, next())
			case "--option":
				id, label, _ := strings.Cut(next(), ":")
				o := map[string]any{"id": id}
				if label != "" {
					o["name"] = label
				}
				options = append(options, o)
			case "--json":
			default:
				fmt.Fprintf(os.Stderr, "stand-in bashy: unknown flag %s\n", args[i])
				return 2
			}
		}
		// The same key while undecided returns the open request (hitl A-08).
		files, _ := filepath.Glob(filepath.Join(dir, "req-*.json"))
		for _, f := range files {
			raw, _ := os.ReadFile(f)
			var v map[string]any
			if json.Unmarshal(raw, &v) == nil && v["state"] == "pending" {
				if n, _ := v["need"].(map[string]any); n != nil && n["key"] == key {
					os.Stdout.Write(raw)
					return 0
				}
			}
		}
		due, err := time.ParseDuration(deadline)
		if err != nil {
			fmt.Fprintln(os.Stderr, "stand-in bashy: --deadline must be a duration")
			return 2
		}
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d %s", len(files), key)))
		id := hex.EncodeToString(sum[:16])
		now := time.Now()
		need := map[string]any{
			"kind": kind, "title": title, "refs": refs, "urgency": "normal", "key": key,
			"human": "tester", "from": "worker-agent", "route": "human",
			"deadline": now.Add(due).Format(time.RFC3339Nano),
		}
		// bashy clips a long title and keeps the whole text in question.
		if r := []rune(title); len(r) > 512 {
			need["title"] = string(r[:512]) + "…"
			need["question"] = title
		}
		view := map[string]any{
			"schema_version": "bashy-approve-v1", "id": id, "state": "pending", "source": "needs",
			"created": now.Format(time.RFC3339Nano), "expires": now.Add(30 * 24 * time.Hour).Format(time.RFC3339Nano),
			"need": need, "options": options, "need_state": "open",
		}
		raw, _ := json.Marshal(view)
		if err := os.WriteFile(filepath.Join(dir, "req-"+id+".json"), raw, 0o600); err != nil {
			return 1
		}
		os.Stdout.Write(raw)
		return 0
	case "show":
		if len(args) < 3 {
			return 2
		}
		raw, err := os.ReadFile(filepath.Join(dir, "req-"+filepath.Base(args[2])+".json"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "ask: no pending request matching %q\n", args[2])
			return 1
		}
		os.Stdout.Write(raw)
		return 0
	}
	fmt.Fprintln(os.Stderr, "approve: only the human this request is for may answer it")
	return 1
}

type needsFixture struct {
	t         *testing.T
	dir       string // the stand-in's request folder
	statePath string
	entryDir  string
}

// newNeedsFixture brings a made-up entry to a passing validation with the
// stand-in bashy in place. All people and answers here are fixture data.
func newNeedsFixture(t *testing.T) *needsFixture {
	t.Helper()
	tmp := t.TempDir()
	statePath, entryDir, _ := setupEntryAtValidate(t, tmp)
	dir := filepath.Join(tmp, "needs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(tmp, "stand-in-bashy")
	script := "#!/bin/sh\n" + needsStandInEnv + "='" + dir + "' exec '" + self + "' -test.run='^TestNeedsStandInBashy$' -- \"$@\"\n"
	if err := os.WriteFile(launcher, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", launcher)
	val := filepath.Join(tmp, "full-validate.bsh")
	writeFullPassValidator(t, val)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", val)
	fx := &needsFixture{t: t, dir: dir, statePath: statePath, entryDir: entryDir}
	fx.validate()
	return fx
}

func (fx *needsFixture) validate() {
	fx.t.Helper()
	if code, _, errStr := runCLI(fx.t, "validate", "--state", fx.statePath); code != 0 {
		fx.t.Fatalf("validate failed: %s", errStr)
	}
}

func (fx *needsFixture) confirm() (int, string, string) {
	fx.t.Helper()
	return runCLI(fx.t, "confirm-request", "--state", fx.statePath)
}

// raise runs the first call and returns the id recorded in the state file.
func (fx *needsFixture) raise() string {
	fx.t.Helper()
	code, out, errStr := fx.confirm()
	if code != 0 {
		fx.t.Fatalf("confirm-request did not raise a request (code=%d): %s%s", code, out, errStr)
	}
	id := fx.recordedID()
	if id == "" {
		fx.t.Fatalf("no request id recorded in the state file after: %s", out)
	}
	return id
}

func (fx *needsFixture) recordedID() string {
	fx.t.Helper()
	raw, err := os.ReadFile(fx.statePath)
	if err != nil {
		fx.t.Fatal(err)
	}
	var doc struct {
		Validation struct {
			NeedsYou struct {
				RequestID string `json:"request_id"`
			} `json:"needs_you"`
		} `json:"validation"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		fx.t.Fatal(err)
	}
	return doc.Validation.NeedsYou.RequestID
}

func (fx *needsFixture) view(id string) map[string]any {
	fx.t.Helper()
	raw, err := os.ReadFile(filepath.Join(fx.dir, "req-"+id+".json"))
	if err != nil {
		fx.t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		fx.t.Fatal(err)
	}
	return v
}

func (fx *needsFixture) put(id string, v map[string]any) {
	fx.t.Helper()
	raw, _ := json.Marshal(v)
	if err := os.WriteFile(filepath.Join(fx.dir, "req-"+id+".json"), raw, 0o600); err != nil {
		fx.t.Fatal(err)
	}
}

// answer writes a decision into the stand-in's view, as bashy would show it.
func (fx *needsFixture) answer(id string, decision map[string]any, needState string, inPerson bool) {
	fx.t.Helper()
	v := fx.view(id)
	if _, ok := decision["at"]; !ok {
		decision["at"] = time.Now().Format(time.RFC3339Nano)
	}
	v["state"] = decision["verdict"]
	v["decision"] = decision
	v["need_state"] = needState
	delete(v, "answered_in_person")
	if inPerson {
		v["answered_in_person"] = true
	}
	fx.put(id, v)
}

// personAllow is the view after the person chose confirm on the page.
func (fx *needsFixture) personAllow(id string) {
	fx.t.Helper()
	fx.answer(id, map[string]any{
		"verdict": "allow", "by": "tester", "via": "board", "option_id": "confirm", "rule_id": "no rule",
		"person": map[string]any{"name": "tester", "way": "page"},
	}, "answered-by-human", true)
}

func (fx *needsFixture) calls() string {
	raw, _ := os.ReadFile(filepath.Join(fx.dir, "calls.log"))
	return string(raw)
}

func (fx *needsFixture) raisedCount() int {
	files, _ := filepath.Glob(filepath.Join(fx.dir, "req-*.json"))
	return len(files)
}

// mustStayLocked asserts one refused second call: exit 1, the words
// "not confirmed", a next step, exactly one line, and a locked Submit.
func (fx *needsFixture) mustStayLocked(what string, wantWords ...string) {
	fx.t.Helper()
	code, out, errStr := fx.confirm()
	if code != 1 {
		fx.t.Fatalf("%s: want exit 1, got %d\nstdout: %s\nstderr: %s", what, code, out, errStr)
	}
	line := strings.TrimSpace(errStr)
	if strings.Contains(line, "\n") || !strings.Contains(line, "not confirmed") || !strings.Contains(line, "challenge-guide ") {
		fx.t.Fatalf("%s: want one line with `not confirmed` and the next command, got:\n%s", what, errStr)
	}
	for _, w := range wantWords {
		if !strings.Contains(line, w) {
			fx.t.Fatalf("%s: want %q in the line, got: %s", what, w, line)
		}
	}
	fx.mustSubmitLocked(what)
}

func (fx *needsFixture) mustSubmitLocked(what string) {
	fx.t.Helper()
	if code, out, _ := runCLI(fx.t, "submit", "--state", fx.statePath); code == 0 {
		fx.t.Fatalf("%s: Submit must stay locked, but submit exited 0:\n%s", what, out)
	}
	if strings.Contains(fx.calls(), "approve allow") || strings.Contains(fx.calls(), "approve deny") {
		fx.t.Fatalf("%s: the guide tried to answer a request:\n%s", what, fx.calls())
	}
}

// G-18: one request, with the points, the name and the fingerprint.
func TestNeedsYouRaisesOneRequest(t *testing.T) {
	fx := newNeedsFixture(t)
	code, out, errStr := fx.confirm()
	if code != 0 {
		t.Fatalf("first confirm-request failed (code=%d): %s", code, errStr)
	}
	id := fx.recordedID()
	if id == "" || fx.raisedCount() != 1 {
		t.Fatalf("want one raised request recorded in the state file, got id=%q count=%d", id, fx.raisedCount())
	}
	if !strings.Contains(out, id) || !strings.Contains(out, "Needs you") || !strings.Contains(out, "confirm-request") {
		t.Fatalf("first call must name the request, Needs you and the next step, got:\n%s", out)
	}
	v := fx.view(id)
	need := v["need"].(map[string]any)
	question, _ := need["question"].(string)
	if question == "" {
		question, _ = need["title"].(string)
	}
	st, _, err := LoadState(fx.statePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Validation.PersonChecks) != 5 {
		t.Fatalf("fixture must record five person checks, got %d", len(st.Validation.PersonChecks))
	}
	for i, line := range st.Validation.PersonChecks {
		rule := ExtractValidatorRuleName(strings.TrimPrefix(line, "you must check"))
		if !strings.Contains(question, fmt.Sprintf("(%d) %s: ", i+1, rule)) {
			t.Fatalf("question lacks the person check %q:\n%s", line, question)
		}
	}
	refs, _ := need["refs"].([]any)
	if len(refs) != 1 || !strings.HasPrefix(refs[0].(string), "challenge-guide-entry:") {
		t.Fatalf("want one ref challenge-guide-entry:FINGERPRINT, got %v", refs)
	}
	fp := strings.TrimPrefix(refs[0].(string), "challenge-guide-entry:")
	if len(fp) != 64 || !strings.Contains(question, "["+fp[:12]+"]") || !strings.Contains(question, st.ChallengeName) {
		t.Fatalf("question must carry the entry's name and the short fingerprint %s:\n%s", fp, question)
	}
	opts, _ := v["options"].([]any)
	if len(opts) != 2 || opts[0].(map[string]any)["id"] != "confirm" || opts[1].(map[string]any)["id"] != "refuse" {
		t.Fatalf("want options confirm and refuse, got %v", opts)
	}
	if need["kind"] != "approval" {
		t.Fatalf("want kind approval, got %v", need["kind"])
	}
	fx.mustSubmitLocked("after raising")

	// Undecided: a second call raises nothing and waits.
	code, _, errStr = fx.confirm()
	if code != 1 || !strings.Contains(errStr, "not confirmed") || fx.raisedCount() != 1 || fx.recordedID() != id {
		t.Fatalf("undecided request: want exit 1, not confirmed, still one request; got code=%d count=%d err=%s", code, fx.raisedCount(), errStr)
	}

	// Before a passing validation, or after a change, nothing is raised.
	fx2 := newNeedsFixture(t)
	if err := os.WriteFile(filepath.Join(fx2.entryDir, "post.md"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := fx2.confirm(); code == 0 || fx2.raisedCount() != 0 {
		t.Fatalf("changed entry: confirm-request must refuse and raise nothing, got code=%d count=%d", code, fx2.raisedCount())
	}
}

// G-19: the person's own confirm on the page unlocks Submit.
func TestNeedsYouAllowedUnlocksSubmit(t *testing.T) {
	fx := newNeedsFixture(t)
	id := fx.raise()
	fx.personAllow(id)
	code, out, errStr := fx.confirm()
	if code != 0 {
		t.Fatalf("allowed in person: want exit 0, got %d: %s", code, errStr)
	}
	if !strings.Contains(out, "submit") {
		t.Fatalf("want the submit step named, got:\n%s", out)
	}
	if code, _, errStr := runCLI(t, "submit", "--state", fx.statePath); code != 0 {
		t.Fatalf("Submit must be unlocked after the person's confirm, got code=%d err=%s", code, errStr)
	}
	if fx.raisedCount() != 1 {
		t.Fatalf("want one request in all, got %d", fx.raisedCount())
	}
	if strings.Contains(fx.calls(), "approve allow") {
		t.Fatalf("the guide answered a request itself:\n%s", fx.calls())
	}

	// The terminal way counts as well; the field names alone do not.
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.answer(id, map[string]any{"verdict": "allow", "by": "tester", "via": "human", "option_id": "confirm",
		"person": map[string]any{"name": "tester", "way": "terminal"}}, "answered-by-human", true)
	if code, _, errStr := fx.confirm(); code != 0 {
		t.Fatalf("allowed at the person's terminal: want exit 0, got %d: %s", code, errStr)
	}
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.answer(id, map[string]any{"verdict": "allow", "by": "tester", "via": "human", "option_id": "confirm"}, "answered-by-human", false)
	fx.mustStayLocked("via, by and need_state without answered_in_person", "confirm-request")
}

// G-20: a changed entry, or a new validation, voids the request.
func TestNeedsYouChangedEntry(t *testing.T) {
	fx := newNeedsFixture(t)
	id := fx.raise()
	fx.personAllow(id)
	post := filepath.Join(fx.entryDir, "post.md")
	orig, err := os.ReadFile(post)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(post, append(orig, []byte("\nOne more line.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errStr := fx.confirm(); code == 0 || !strings.Contains(errStr, "validate") {
		t.Fatalf("changed entry: want a refusal that names validate, got code=%d err=%s", code, errStr)
	}
	fx.mustSubmitLocked("changed entry")

	// The same bytes again, validated anew: the old answer is not this run's.
	if err := os.WriteFile(post, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	fx.validate()
	id2 := fx.raise()
	if id2 == id || fx.raisedCount() != 2 {
		t.Fatalf("a new validation must raise a new request, got old=%s new=%s count=%d", id, id2, fx.raisedCount())
	}
	fx.mustStayLocked("new request undecided")

	// Changed after Submit was unlocked: locked again.
	fx.personAllow(id2)
	if code, _, errStr := fx.confirm(); code != 0 {
		t.Fatalf("second request allowed: want exit 0, got %d: %s", code, errStr)
	}
	if err := os.WriteFile(post, append(orig, []byte("\nLate edit.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.mustSubmitLocked("changed after unlock")
}

// G-21: a refusal, in either form.
func TestNeedsYouRefused(t *testing.T) {
	fx := newNeedsFixture(t)
	id := fx.raise()
	fx.answer(id, map[string]any{"verdict": "deny", "by": "tester", "via": "board", "reason": "not yet",
		"person": map[string]any{"name": "tester", "way": "page"}}, "answered-by-human", true)
	fx.mustStayLocked("deny", "refused", "validate")

	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.answer(id, map[string]any{"verdict": "allow", "by": "tester", "via": "board", "option_id": "refuse",
		"person": map[string]any{"name": "tester", "way": "page"}}, "answered-by-human", true)
	fx.mustStayLocked("allow with option refuse", "refused", "validate")

	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.answer(id, map[string]any{"verdict": "allow", "by": "tester", "via": "board",
		"person": map[string]any{"name": "tester", "way": "page"}}, "answered-by-human", true)
	fx.mustStayLocked("allow without an option", "validate")
}

// G-22: too late, never answered, or gone.
func TestNeedsYouExpired(t *testing.T) {
	fx := newNeedsFixture(t)
	id := fx.raise()
	v := fx.view(id)
	past := time.Now().Add(-time.Minute)
	v["need"].(map[string]any)["deadline"] = past.Add(-time.Hour).Format(time.RFC3339Nano)
	v["created"] = past.Add(-25 * time.Hour).Format(time.RFC3339Nano)
	fx.put(id, v)
	fx.answer(id, map[string]any{"verdict": "allow", "by": "tester", "via": "board", "option_id": "confirm",
		"at":     past.Format(time.RFC3339Nano),
		"person": map[string]any{"name": "tester", "way": "page"}}, "answered-by-human", true)
	fx.mustStayLocked("answered after it was due", "expired", "validate")

	fx = newNeedsFixture(t)
	id = fx.raise()
	v = fx.view(id)
	v["need"].(map[string]any)["deadline"] = past.Format(time.RFC3339Nano)
	v["need_state"] = "overdue"
	fx.put(id, v)
	fx.mustStayLocked("undecided after it was due", "expired", "validate")

	fx = newNeedsFixture(t)
	id = fx.raise()
	if err := os.Remove(filepath.Join(fx.dir, "req-"+id+".json")); err != nil {
		t.Fatal(err)
	}
	fx.mustStayLocked("request no longer known", "validate")
}

// G-23: answers given for the person, and ways that are not the person's page or terminal.
func TestNeedsYouAgentAnswer(t *testing.T) {
	cases := []struct {
		name     string
		decision map[string]any
		state    string
		inPerson bool
	}{
		{"delegate", map[string]any{"verdict": "allow", "by": "steward-agent", "via": "delegate", "option_id": "confirm", "on_behalf_of": "tester"}, "answered-by-delegate", false},
		{"assistant on instruction", map[string]any{"verdict": "allow", "by": "assistant-agent", "via": "human", "option_id": "confirm", "instruction": "yes, go ahead"}, "answered-by-human", false},
		{"agent named as the person", map[string]any{"verdict": "allow", "by": "tester", "via": "human", "option_id": "confirm"}, "answered-by-human", false},
		{"instruction beside a person record", map[string]any{"verdict": "allow", "by": "tester", "via": "board", "option_id": "confirm", "instruction": "yes",
			"person": map[string]any{"name": "tester", "way": "page"}}, "answered-by-human", true},
		{"paired chat", map[string]any{"verdict": "allow", "by": "tester", "via": "chat", "option_id": "confirm",
			"person": map[string]any{"name": "tester", "way": "paired-chat"}}, "answered-by-human", true},
		{"another host", map[string]any{"verdict": "allow", "by": "tester", "via": "remote", "option_id": "confirm",
			"person": map[string]any{"name": "tester", "way": "remote"}}, "answered-by-human", true},
		{"person record without the flag", map[string]any{"verdict": "allow", "by": "tester", "via": "board", "option_id": "confirm",
			"person": map[string]any{"name": "tester", "way": "page"}}, "answered-by-human", false},
		{"person record of another name", map[string]any{"verdict": "allow", "by": "mallory", "via": "board", "option_id": "confirm",
			"person": map[string]any{"name": "mallory", "way": "page"}}, "answered-by-human", true},
		{"flag without a person record", map[string]any{"verdict": "allow", "by": "tester", "via": "board", "option_id": "confirm"}, "answered-by-human", true},
	}
	for _, c := range cases {
		fx := newNeedsFixture(t)
		id := fx.raise()
		fx.answer(id, c.decision, c.state, c.inPerson)
		fx.mustStayLocked(c.name, "validate")
	}
	if strings.Contains(usageText, "approve allow") {
		t.Fatalf("the guide must not offer a command that answers a request")
	}
}

// G-24: answers bashy gave itself.
func TestNeedsYouDefaultOrTimeoutAnswer(t *testing.T) {
	cases := []struct {
		name     string
		decision map[string]any
	}{
		{"timeout pass", map[string]any{"verdict": "deny", "by": "bashy", "via": "timeout", "reason": "nobody answered in time"}},
		{"owner rule", map[string]any{"verdict": "allow", "by": "bashy", "via": "rule", "option_id": "confirm", "rule_id": "r-1"}},
		{"precedent", map[string]any{"verdict": "allow", "by": "bashy", "via": "precedent", "option_id": "confirm", "precedent": "req-0"}},
		{"default option", map[string]any{"verdict": "allow", "by": "bashy", "via": "default", "option_id": "confirm"}},
	}
	for _, c := range cases {
		fx := newNeedsFixture(t)
		id := fx.raise()
		fx.answer(id, c.decision, "answered-by-human", false)
		fx.mustStayLocked(c.name, "validate")
	}
}

// G-25: a request that is not this entry's, even when allowed in person.
func TestNeedsYouAnotherEntrysRequest(t *testing.T) {
	// Another entry's allowed request, put under this entry's recorded id.
	other := newNeedsFixture(t)
	otherID := other.raise()
	other.personAllow(otherID)
	otherView := other.view(otherID)

	fx := newNeedsFixture(t)
	if err := os.WriteFile(filepath.Join(fx.entryDir, "post.md"), append(mustRead(t, filepath.Join(fx.entryDir, "post.md")), []byte("\nA different entry.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errStr := runCLI(t, "write", "done", "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "Fictional test participant: I approve the shown wording.", "--state", fx.statePath); code != 0 {
		t.Fatalf("write done: %s", errStr)
	}
	fx.validate()
	id := fx.raise()
	otherView["id"] = id
	fx.put(id, otherView)
	fx.mustStayLocked("another entry's ref and question", "validate")

	// The right ref under a different question: the person was asked something else.
	fx = newNeedsFixture(t)
	id = fx.raise()
	v := fx.view(id)
	need := v["need"].(map[string]any)
	need["title"] = "Allow a small change?"
	delete(need, "question")
	fx.put(id, v)
	fx.personAllow(id)
	fx.mustStayLocked("another question", "validate")

	// The same question under another fingerprint in the ref.
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.personAllow(id)
	v = fx.view(id)
	ref := v["need"].(map[string]any)["refs"].([]any)[0].(string)
	v["need"].(map[string]any)["refs"] = []any{ref[:len(ref)-8] + "00000000"}
	fx.put(id, v)
	fx.mustStayLocked("another fingerprint in the ref", "validate")

	// Other options than confirm and refuse.
	fx = newNeedsFixture(t)
	id = fx.raise()
	v = fx.view(id)
	v["options"] = []any{map[string]any{"id": "confirm", "name": "OK"}, map[string]any{"id": "refuse"}}
	fx.put(id, v)
	fx.personAllow(id)
	fx.mustStayLocked("other option labels", "validate")

	// bashy shows a request under another id than the recorded one.
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.personAllow(id)
	v = fx.view(id)
	v["id"] = "0123456789abcdef0123456789abcdef"
	fx.put(id, v)
	fx.mustStayLocked("another id", "validate")

	// Not a needs request of kind approval.
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.personAllow(id)
	v = fx.view(id)
	v["source"] = "confirm"
	fx.put(id, v)
	fx.mustStayLocked("not a needs request", "validate")
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// G-26: the state file is not evidence.
func TestNeedsYouForgedStateRecord(t *testing.T) {
	edit := func(fx *needsFixture, change func(validation map[string]any)) {
		fx.t.Helper()
		var doc map[string]any
		if err := json.Unmarshal(mustRead(fx.t, fx.statePath), &doc); err != nil {
			fx.t.Fatal(err)
		}
		change(doc["validation"].(map[string]any))
		raw, _ := json.MarshalIndent(doc, "", "  ")
		if err := os.WriteFile(fx.statePath, raw, 0o600); err != nil {
			fx.t.Fatal(err)
		}
	}

	// A confirmation written into the file with a request nobody answered.
	fx := newNeedsFixture(t)
	id := fx.raise()
	edit(fx, func(v map[string]any) {
		v["person_confirmed"] = true
		v["person_confirmed_via"] = "needs-you"
		v["needs_you"].(map[string]any)["answered"] = true
		v["needs_you"].(map[string]any)["answered_in_person"] = true
	})
	fx.mustSubmitLocked("forged confirmation, request undecided")
	fx.mustStayLocked("forged confirmation, second call")
	_ = id

	// A confirmation that names a request bashy does not know.
	fx = newNeedsFixture(t)
	edit(fx, func(v map[string]any) {
		v["person_confirmed"] = true
		v["person_confirmed_via"] = "needs-you"
		v["needs_you"] = map[string]any{"request_id": "ffffffffffffffffffffffffffffffff", "fingerprint": strings.Repeat("a", 64)}
	})
	fx.mustSubmitLocked("forged confirmation, unknown request")

	// A confirmation without any request record.
	fx = newNeedsFixture(t)
	edit(fx, func(v map[string]any) {
		v["person_confirmed"] = true
		v["person_confirmed_via"] = "needs-you"
	})
	fx.mustSubmitLocked("forged confirmation, no request")

	// The record points at another entry's request that a person did allow.
	other := newNeedsFixture(t)
	otherID := other.raise()
	other.personAllow(otherID)
	fx = newNeedsFixture(t)
	fx.raise()
	fx.put(otherID, other.view(otherID))
	edit(fx, func(v map[string]any) {
		v["needs_you"].(map[string]any)["request_id"] = otherID
	})
	fx.mustStayLocked("record points at another allowed request", "validate")

	// Reused: after a new validation of the same bytes, the record is pointed
	// back at the request the person allowed for the earlier run.
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.personAllow(id)
	if code, _, errStr := fx.confirm(); code != 0 {
		t.Fatalf("first run allowed: want exit 0, got %d: %s", code, errStr)
	}
	fx.validate()
	st, _, err := LoadState(fx.statePath)
	if err != nil {
		t.Fatal(err)
	}
	nowFP := EntryFingerprint(st)
	edit(fx, func(v map[string]any) {
		v["person_confirmed"] = true
		v["person_confirmed_via"] = "needs-you"
		v["needs_you"] = map[string]any{"request_id": id, "fingerprint": nowFP}
	})
	fx.mustSubmitLocked("reused answer of an earlier validation run")
	fx.mustStayLocked("reused answer, second call", "validate")

	// The validated hashes are rewritten to fit a changed entry.
	fx = newNeedsFixture(t)
	id = fx.raise()
	fx.personAllow(id)
	post := filepath.Join(fx.entryDir, "post.md")
	changed := append(mustRead(t, post), []byte("\nSlipped in after the answer.\n")...)
	if err := os.WriteFile(post, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(changed)
	edit(fx, func(v map[string]any) {
		v["post_sha256"] = hex.EncodeToString(sum[:])
		delete(v, "entry_tree_sha256")
	})
	if code, _, _ := fx.confirm(); code == 0 {
		t.Fatalf("rewritten hashes: the answer for the old bytes must not count")
	}
	fx.mustSubmitLocked("rewritten hashes")
}

// TestNeedsYouLive runs the rule against a real bashy: the test build named in
// CHALLENGE_GUIDE_TEST_BASHY (built with -tags bashy_ask_fake, so that a
// caller without agent marks stands in for the person at a terminal). It
// needs its own HOME, BASHY_HOME, BASHY_ASK_DIR and XDG_RUNTIME_DIR, and is
// skipped without the variable. Below an agent session bashy names the caller
// an agent: then the person's answer is refused, and the test asserts exactly
// that an agent can raise the request and cannot answer it.
func TestNeedsYouLive(t *testing.T) {
	bashy := os.Getenv("CHALLENGE_GUIDE_TEST_BASHY")
	if bashy == "" {
		t.Skip("CHALLENGE_GUIDE_TEST_BASHY is not set")
	}
	askDir := os.Getenv("BASHY_ASK_DIR")
	if askDir == "" || os.Getenv("BASHY_HOME") == "" {
		t.Fatal("the live test needs its own BASHY_ASK_DIR and BASHY_HOME; it never uses a person's list")
	}
	if entries, _ := os.ReadDir(askDir); len(entries) != 0 {
		t.Fatalf("BASHY_ASK_DIR %s is not empty; the live test needs a fresh one", askDir)
	}
	t.Setenv("BASHY_PRINCIPAL", "tester")
	t.Setenv("BASHY_HINTS", "off")
	tmp := t.TempDir()
	statePath, entryDir, _ := setupEntryAtValidate(t, tmp)
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", bashy)
	val := filepath.Join(tmp, "full-validate.bsh")
	writeFullPassValidator(t, val)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", val)
	fx := &needsFixture{t: t, dir: tmp, statePath: statePath, entryDir: entryDir}
	fx.validate()
	id := fx.raise()
	approve := func(env []string, args ...string) (string, error) {
		cmd := exec.Command(bashy, append([]string{"approve"}, args...)...)
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if code, _, errStr := fx.confirm(); code != 1 || !strings.Contains(errStr, "not confirmed") {
		t.Fatalf("undecided live request: want exit 1 not confirmed, got %d: %s", code, errStr)
	}

	// A named agent cannot answer it.
	if out, err := approve([]string{"BASHY_AGENT=worker-agent"}, "allow", id, "--option", "confirm"); err == nil {
		t.Fatalf("an agent answered the request:\n%s", out)
	}
	if code, _, errStr := fx.confirm(); code != 1 || !strings.Contains(errStr, "not confirmed") {
		t.Fatalf("after the agent's refused answer: want exit 1 not confirmed, got %d: %s", code, errStr)
	}

	// The person answers (the test build's stand-in for a terminal).
	out, err := approve(nil, "allow", id, "--option", "confirm")
	if err != nil {
		if strings.Contains(out, "only the human this request is for") {
			t.Logf("LIVE: bashy names this caller an agent, so the answer was refused (run outside an agent session for the allowed case):\n%s", out)
			if code, _, _ := runCLI(t, "submit", "--state", statePath); code == 0 {
				t.Fatal("Submit unlocked without an answer")
			}
			return
		}
		t.Fatalf("person's answer failed: %v\n%s", err, out)
	}
	shown, _ := approve(nil, "show", id, "--json")
	t.Logf("LIVE view after the person's answer:\n%s", shown)
	if code, _, errStr := fx.confirm(); code != 0 {
		t.Fatalf("live allowed in person: want exit 0, got %d: %s", code, errStr)
	}
	if code, _, errStr := runCLI(t, "submit", "--state", statePath); code != 0 {
		t.Fatalf("live: Submit must be unlocked, got %d: %s", code, errStr)
	}

	// A new validation voids it; the person's deny on the new request stays locked.
	fx.validate()
	id2 := fx.raise()
	if id2 == id {
		t.Fatal("live: a new validation must raise a new request")
	}
	if out, err := approve(nil, "deny", id2, "--reason", "not yet"); err != nil {
		t.Fatalf("person's deny failed: %v\n%s", err, out)
	}
	if code, _, errStr := fx.confirm(); code != 1 || !strings.Contains(errStr, "refused") {
		t.Fatalf("live deny: want exit 1 refused, got %d: %s", code, errStr)
	}
	if code, _, _ := runCLI(t, "submit", "--state", statePath); code == 0 {
		t.Fatal("live: Submit unlocked after a deny")
	}
}

// question returns what the person reads for request id, and whether bashy
// had to clip it for its lists.
func (fx *needsFixture) question(id string) (text string, clipped bool) {
	fx.t.Helper()
	need := fx.view(id)["need"].(map[string]any)
	if q, _ := need["question"].(string); q != "" {
		return q, true
	}
	title, _ := need["title"].(string)
	return title, false
}

// mustFitThePage asserts the whole question: at most 500 characters, not
// clipped, with the no-publication sentence, the fingerprint and every point.
func (fx *needsFixture) mustFitThePage(id string, points int) string {
	fx.t.Helper()
	q, clipped := fx.question(id)
	if n := utf8.RuneCountInString(q); n > 500 || clipped {
		fx.t.Fatalf("the question has %d characters (clipped=%v); the person must see all of it in 500:\n%s", n, clipped, q)
	}
	st, _, err := LoadState(fx.statePath)
	if err != nil {
		fx.t.Fatal(err)
	}
	if len(st.Validation.PersonChecks) != points {
		fx.t.Fatalf("fixture must record %d person checks, got %d", points, len(st.Validation.PersonChecks))
	}
	fp := EntryFingerprint(st)
	for _, want := range []string{"Nothing is published by this answer", "[" + fp[:12] + "]"} {
		if !strings.Contains(q, want) {
			fx.t.Fatalf("question lacks %q:\n%s", want, q)
		}
	}
	for i, line := range st.Validation.PersonChecks {
		rule := ExtractValidatorRuleName(strings.TrimPrefix(line, "you must check"))
		if !strings.Contains(q, fmt.Sprintf("(%d) %s: ", i+1, rule)) {
			fx.t.Fatalf("question dropped point %d (%s):\n%s", i+1, rule, q)
		}
	}
	return q
}

// setChallengeName rewrites the entry's name in the state file.
func (fx *needsFixture) setChallengeName(name string) {
	fx.t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(mustRead(fx.t, fx.statePath), &doc); err != nil {
		fx.t.Fatal(err)
	}
	doc["challenge_name"] = name
	raw, _ := json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(fx.statePath, raw, 0o600); err != nil {
		fx.t.Fatal(err)
	}
}

// G-18: the five usual points, whole, inside 500 characters.
func TestNeedsYouQuestionFitsFivePoints(t *testing.T) {
	fx := newNeedsFixture(t)
	q := fx.mustFitThePage(fx.raise(), 5)
	// The meaning of each point stays: what the person says, in fewer words.
	for _, want := range []string{"18 or older", "one person's own", "your own work", "begun in the entry period", "prior work", "https://dev.to/page/official-hackathon-rules", "3 links not opened"} {
		if !strings.Contains(q, want) {
			t.Fatalf("question lost %q:\n%s", want, q)
		}
	}
}

// G-18: a very long name is cut at 60 characters and pushes no point out.
func TestNeedsYouLongNameFits(t *testing.T) {
	fx := newNeedsFixture(t)
	long := strings.Repeat("Ünïcode Challenge of the Very Long Name ", 12)
	fx.setChallengeName(long)
	fx.validate()
	q := fx.mustFitThePage(fx.raise(), 5)
	r := []rune(strings.TrimSpace(long))
	if !strings.Contains(q, string(r[:59])) || strings.Contains(q, string(r[:61])) {
		t.Fatalf("the name must be cut at 60 characters:\n%s", q)
	}
	fx.personAllow(fx.recordedID())
	if code, _, errStr := fx.confirm(); code != 0 {
		t.Fatalf("long name allowed in person: want exit 0, got %d: %s", code, errStr)
	}
}

// G-18: more points than the page shows: one line, and no request.
func TestNeedsYouTooManyPoints(t *testing.T) {
	fx := newNeedsFixture(t)
	val := filepath.Join(t.TempDir(), "many-points.bsh")
	writeFullPassValidator(t, val)
	body := string(mustRead(t, val))
	extra := ""
	for _, rule := range []string{"pdf content", "document rules", "country", "employer", "prize tax", "school"} {
		extra += "echo 'you must check " + rule + ": read the rules page about this and say that it holds for you and for this entry'\n"
	}
	body = strings.Replace(body, "exit 0\n", extra+"exit 0\n", 1)
	if err := os.WriteFile(val, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", val)
	fx.validate()
	fx.mustStayLocked("too many points", "too many points for the page", "confirm-person")
	if fx.raisedCount() != 0 || fx.recordedID() != "" || strings.Contains(fx.calls(), "approve request") {
		t.Fatalf("too many points: nothing may be raised, got count=%d id=%q calls:\n%s", fx.raisedCount(), fx.recordedID(), fx.calls())
	}
}

// G-20: a new validate leaves the earlier request on record, whatever its
// state, says in one line that it no longer counts, and removes nothing.
func TestNeedsYouNewValidateLeavesRequest(t *testing.T) {
	cases := map[string]func(t *testing.T, fx *needsFixture) string{
		"open": func(t *testing.T, fx *needsFixture) string { return fx.raise() },
		"answered": func(t *testing.T, fx *needsFixture) string {
			id := fx.raise()
			fx.personAllow(id)
			if code, _, errStr := fx.confirm(); code != 0 {
				t.Fatalf("allowed: want exit 0, got %d: %s", code, errStr)
			}
			return id
		},
		"unavailable": func(t *testing.T, fx *needsFixture) string {
			id := fx.raise()
			if err := os.Remove(filepath.Join(fx.dir, "req-"+id+".json")); err != nil {
				t.Fatal(err)
			}
			return id
		},
		// A stale id and fingerprint pair, copied together from another entry.
		"mismatched": func(t *testing.T, fx *needsFixture) string {
			other := newNeedsFixture(t)
			other.setChallengeName("Another Entry")
			other.validate()
			otherID := other.raise()
			fx.raise()
			fx.put(otherID, other.view(otherID))
			st, extra, err := LoadState(fx.statePath)
			if err != nil {
				t.Fatal(err)
			}
			otherSt, _, err := LoadState(other.statePath)
			if err != nil {
				t.Fatal(err)
			}
			st.Validation.NeedsYou = otherSt.Validation.NeedsYou
			if err := SaveState(fx.statePath, st, extra); err != nil {
				t.Fatal(err)
			}
			return otherID
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			fx := newNeedsFixture(t)
			id := setup(t, fx)
			before := fx.raisedCount()
			code, out, errStr := runCLI(t, "validate", "--state", fx.statePath)
			if code != 0 {
				t.Fatalf("validate failed: %s", errStr)
			}
			if strings.Contains(fx.calls(), "forget") || fx.raisedCount() != before {
				t.Fatalf("a new validate must remove no request; count %d, was %d; calls:\n%s", fx.raisedCount(), before, fx.calls())
			}
			var lines []string
			for _, l := range strings.Split(out+errStr, "\n") {
				if strings.Contains(l, "Needs-you request") {
					lines = append(lines, l)
				}
			}
			if len(lines) != 1 || !strings.Contains(lines[0], id[:8]) || !strings.Contains(lines[0], "no longer counts") {
				t.Fatalf("want one line that request %s no longer counts, got:\n%s%s", id[:8], out, errStr)
			}
			fx.mustSubmitLocked("request of an earlier run")
		})
	}
}
