package challengeguide

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The final personal confirmation given in Needs you (CONTRACT.md G-18 to
// G-26). The guide raises one needs request with `bashy approve request` and
// reads the answer with `bashy approve show ID --json`. It has no way to
// answer one, and the state file is never evidence of an answer: every check
// asks bashy again.
const (
	needsYouVia         = "needs-you"
	needsYouRefPrefix   = "challenge-guide-entry:"
	needsYouDue         = "24h"
	needsYouConfirm     = "confirm"
	needsYouRefuse      = "refuse"
	needsYouConfirmText = "I checked every point myself"
	needsYouRefuseText  = "Not confirmed"
)

// NeedsYouRequest is the request raised for one validation run of one entry.
type NeedsYouRequest struct {
	RequestID   string `json:"request_id"`
	Fingerprint string `json:"fingerprint"`
	RaisedAt    string `json:"raised_at,omitempty"`
}

var needsYouIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// newValidationRunID names one validation run, so that an answer given for an
// earlier run of the same bytes is not this run's.
func newValidationRunID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(b[:])
}

// EntryFingerprint is the SHA-256 over what the person confirms: the
// challenge, the validated bytes, the person-only points and the validation
// run. Any change to one of them gives another fingerprint.
func EntryFingerprint(st *StateDoc) string {
	raw, _ := json.Marshal(struct {
		ChallengeID, ChallengeName, PromptID    string
		PostSHA256, EntryTreeSHA256, CodeCommit string
		PersonChecks                            []string
		RanAt, RunID                            string
	}{st.ChallengeID, st.ChallengeName, st.PromptID,
		st.Validation.PostSHA256, st.Validation.EntryTreeSHA256, st.Validation.CodeCommit,
		st.Validation.PersonChecks, st.Validation.RanAt, st.Validation.RunID})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// The person must see all they confirm: the page and the lists show the
// first 500 characters of a question, and the entry's name gets 60 of them.
const (
	needsYouQuestionMax = 500
	needsYouNameMax     = 60
)

// needsYouShorter lists the validator's fixed wordings that the question says
// in fewer words. "You checked it yourself" is said once, before the points.
var needsYouShorter = strings.NewReplacer(
	"only you can say that ", "",
	"only you can say ", "",
	"only you accept ", "you accept ",
	"teams are not allowed", "no teams",
	"the entry is your own work", "your own work",
	", and the prior work is credited", ", prior work credited",
)

// needsYouPoint is one `you must check` line as the question carries it: the
// rule's name and its text, without the words every line begins with.
func needsYouPoint(line string) string {
	p := CleanText(line)
	if len(p) >= len("you must check") && strings.EqualFold(p[:len("you must check")], "you must check") {
		p = strings.TrimSpace(p[len("you must check"):])
	}
	return needsYouShorter.Replace(p)
}

// needsYouName is the entry's name, cut at 60 characters.
func needsYouName(name string) string {
	r := []rune(CleanText(name))
	if len(r) > needsYouNameMax {
		return string(r[:needsYouNameMax-1]) + "…"
	}
	return string(r)
}

// needsYouQuestion is the one line the person reads: the entry's name, the
// short fingerprint, that nothing is published, and every point
// `confirm-person` prints, in shorter words.
func needsYouQuestion(st *StateDoc, fingerprint string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Entry %q [%s]. Nothing is published by this answer. Confirm only if you checked every point yourself:", needsYouName(st.ChallengeName), shortHash(fingerprint))
	for i, line := range st.Validation.PersonChecks {
		sep := ";"
		if i == len(st.Validation.PersonChecks)-1 {
			sep = "."
		}
		fmt.Fprintf(&b, " (%d) %s%s", i+1, needsYouPoint(line), sep)
	}
	return b.String()
}

// withdrawVoidNeedsYou withdraws the request of the validation run that a new
// validate replaces, if it is still open. An answered request is the person's
// record and stays; it counts for nothing (G-20). note is one line for the
// person, empty when there was nothing to withdraw.
func withdrawVoidNeedsYou(st *StateDoc) (note string) {
	rec := st.Validation.NeedsYou
	if rec == nil || !needsYouIDPattern.MatchString(rec.RequestID) {
		return ""
	}
	short := rec.RequestID[:8]
	raw, err := runBashyApprove("show", rec.RequestID, "--json")
	if err != nil {
		return ""
	}
	var v needsYouView
	if json.Unmarshal(raw, &v) != nil || v.ID != rec.RequestID || v.Source != "needs" || v.Need == nil ||
		len(v.Need.Refs) != 1 || v.Need.Refs[0] != needsYouRefPrefix+rec.Fingerprint {
		return fmt.Sprintf("Needs-you request %s is not the one this guide raised; it was left as it is.", short)
	}
	if v.Decision != nil && v.Decision.Verdict != "" {
		return fmt.Sprintf("Needs-you request %s of the earlier validation run was answered; it stays on record and counts for nothing.", short)
	}
	if _, err := runBashyApprove("forget", rec.RequestID); err != nil {
		return fmt.Sprintf("Needs-you request %s of the earlier validation run could not be withdrawn (%v); it stays in Needs you and counts for nothing.", short, err)
	}
	return fmt.Sprintf("Needs-you request %s of the earlier validation run was withdrawn.", short)
}

type needsYouView struct {
	SchemaVersion string    `json:"schema_version"`
	ID            string    `json:"id"`
	Source        string    `json:"source"`
	Created       time.Time `json:"created"`
	Expires       time.Time `json:"expires"`
	Need          *struct {
		Kind     string    `json:"kind"`
		Title    string    `json:"title"`
		Question string    `json:"question"`
		Refs     []string  `json:"refs"`
		Deadline time.Time `json:"deadline"`
		Human    string    `json:"human"`
	} `json:"need"`
	Options []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"options"`
	NeedState string `json:"need_state"`
	InPerson  bool   `json:"answered_in_person"`
	Decision  *struct {
		Verdict     string    `json:"verdict"`
		By          string    `json:"by"`
		Via         string    `json:"via"`
		OptionID    string    `json:"option_id"`
		At          time.Time `json:"at"`
		OnBehalfOf  string    `json:"on_behalf_of"`
		Instruction string    `json:"instruction"`
		Precedent   string    `json:"precedent"`
		Person      *struct {
			Name string `json:"name"`
			Way  string `json:"way"`
		} `json:"person"`
	} `json:"decision"`
}

func runBashyApprove(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, BashyBin(), append([]string{"approve"}, args...)...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, CleanText(firstLine(errBuf.String())))
	}
	if out.Len() > 1<<20 {
		return nil, fmt.Errorf("bashy approve printed more than 1 MiB")
	}
	return out.Bytes(), nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if len(line) > 300 {
		line = line[:300]
	}
	return line
}

// raiseNeedsYou raises the request for the entry as validated. The key is the
// fingerprint, so raising again while it is undecided returns the same one.
func raiseNeedsYou(st *StateDoc, now time.Time) (*NeedsYouRequest, error) {
	fp := EntryFingerprint(st)
	ref := needsYouRefPrefix + fp
	raw, err := runBashyApprove("request", "--kind", "approval",
		"--title", needsYouQuestion(st, fp),
		"--option", needsYouConfirm+":"+needsYouConfirmText,
		"--option", needsYouRefuse+":"+needsYouRefuseText,
		"--ref", ref, "--key", ref, "--deadline", needsYouDue, "--json")
	if err != nil {
		return nil, fmt.Errorf("`bashy approve request` failed (%v)", err)
	}
	var v needsYouView
	if err := json.Unmarshal(raw, &v); err != nil || !needsYouIDPattern.MatchString(v.ID) {
		return nil, fmt.Errorf("`bashy approve request` printed no request id")
	}
	return &NeedsYouRequest{RequestID: v.ID, Fingerprint: fp, RaisedAt: now.UTC().Format(time.RFC3339)}, nil
}

// needsYouAnswer reports whether the recorded request holds the person's own
// confirm for the entry as it is validated now. pending is true while nobody
// has decided a request that is still due. why is empty only when ok.
func needsYouAnswer(st *StateDoc) (ok, pending bool, why string) {
	rec := st.Validation.NeedsYou
	if rec == nil || !needsYouIDPattern.MatchString(rec.RequestID) {
		return false, false, "no Needs-you request is recorded for this validation"
	}
	fp := EntryFingerprint(st)
	if st.Validation.RunID == "" || rec.Fingerprint != fp {
		return false, false, "the recorded request is not for this entry and this validation run"
	}
	raw, err := runBashyApprove("show", rec.RequestID, "--json")
	if err != nil {
		return false, false, fmt.Sprintf("`bashy approve` does not know request %s (expired or withdrawn)", rec.RequestID[:8])
	}
	var v needsYouView
	if err := json.Unmarshal(raw, &v); err != nil {
		return false, false, "`bashy approve show` printed no request"
	}
	notThis := fmt.Sprintf("request %s is not the one raised for this entry and this validation run", rec.RequestID[:8])
	if v.SchemaVersion != "bashy-approve-v1" || v.ID != rec.RequestID || v.Source != "needs" || v.Need == nil || v.Need.Kind != "approval" {
		return false, false, notThis
	}
	question := v.Need.Question
	if question == "" {
		question = v.Need.Title
	}
	if len(v.Need.Refs) != 1 || v.Need.Refs[0] != needsYouRefPrefix+fp || question != needsYouQuestion(st, fp) ||
		len(v.Options) != 2 || v.Options[0].ID != needsYouConfirm || v.Options[0].Name != needsYouConfirmText ||
		v.Options[1].ID != needsYouRefuse || v.Options[1].Name != needsYouRefuseText {
		return false, false, notThis
	}
	due := v.Need.Deadline
	d := v.Decision
	if d == nil || d.Verdict == "" {
		if due.IsZero() || !time.Now().Before(due) || v.NeedState == "overdue" {
			return false, false, fmt.Sprintf("request %s expired unanswered", rec.RequestID[:8])
		}
		return false, true, fmt.Sprintf("request %s is not answered yet", rec.RequestID[:8])
	}
	// The person's own answer: bashy's answered_in_person and its record of
	// the person and the way. by, via and need_state also describe answers
	// given for the person and are never read as proof.
	if !v.InPerson || d.Person == nil || strings.TrimSpace(d.Person.Name) == "" || !strings.EqualFold(d.Person.Name, v.Need.Human) ||
		d.OnBehalfOf != "" || d.Instruction != "" || d.Precedent != "" {
		return false, false, fmt.Sprintf("request %s was answered by %q via %q, not by the person themselves", rec.RequestID[:8], CleanText(d.By), CleanText(d.Via))
	}
	if d.Person.Way != "page" && d.Person.Way != "terminal" {
		return false, false, fmt.Sprintf("request %s was answered on the way %q; only the page (Needs you) or the person's own terminal counts", rec.RequestID[:8], CleanText(d.Person.Way))
	}
	if d.Verdict != "allow" || d.OptionID != needsYouConfirm {
		return false, false, fmt.Sprintf("request %s was refused", rec.RequestID[:8])
	}
	if due.IsZero() || d.At.IsZero() || d.At.Before(v.Created) || d.At.After(due) || !d.At.Before(v.Expires) {
		return false, false, fmt.Sprintf("request %s expired: it was answered after it was due", rec.RequestID[:8])
	}
	return true, false, ""
}

func cmdConfirmRequest(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if !st.Validation.Passed {
		return failMsg(stderr, 1, fmt.Sprintf("cannot ask for the person's confirmation before `challenge-guide validate --state %s` passes with zero `missing` items", statePath))
	}
	if stale := ValidationStaleReasons(st); len(stale) > 0 {
		return failMsg(stderr, 1, fmt.Sprintf("entry changed since validation (%s); re-run `challenge-guide validate --state %s` first", strings.Join(stale, "; "), statePath))
	}
	again := fmt.Sprintf("run `challenge-guide validate --state %s`, then `challenge-guide confirm-request --state %s` for a new request", statePath, statePath)
	if st.Validation.RunID == "" {
		return failMsg(stderr, 1, "not confirmed: this validation was recorded before Needs-you confirmation existed; "+again)
	}

	if st.Validation.NeedsYou == nil {
		if n := utf8.RuneCountInString(needsYouQuestion(st, EntryFingerprint(st))); n > needsYouQuestionMax {
			return failMsg(stderr, 1, fmt.Sprintf("not confirmed: this entry has too many points for the page (%d characters, %d fit), so no request was raised; the person runs `challenge-guide confirm-person --state %s` in their own terminal", n, needsYouQuestionMax, statePath))
		}
		rec, rerr := raiseNeedsYou(st, now)
		if rerr != nil {
			return failMsg(stderr, 1, fmt.Sprintf("not confirmed: %v; the person can still run `challenge-guide confirm-person --state %s` in their own terminal", rerr, statePath))
		}
		st.Validation.NeedsYou = rec
		st.Validation.PersonConfirmed = false
		st.Validation.PersonConfirmedVia = ""
		st.AddEvent(now, fmt.Sprintf("raised Needs-you request %s for entry fingerprint %s; Submit stays locked until the person answers it", rec.RequestID, shortHash(rec.Fingerprint)))
		if err := SaveState(statePath, st, extra); err != nil {
			return failMsg(stderr, 1, err.Error())
		}
		next := fmt.Sprintf("The person answers request %s in Needs you on the page (`bashy app`); an agent cannot answer it. Then run `challenge-guide confirm-request --state %s` again.", rec.RequestID, statePath)
		if f.jsonOut {
			return writeJSON(stdout, map[string]any{
				"raised": true, "request_id": rec.RequestID, "fingerprint": rec.Fingerprint,
				"question": needsYouQuestion(st, rec.Fingerprint), "submit_unlocked": false, "next": next,
			})
		}
		fmt.Fprintf(stdout, "Raised one Needs-you request for entry %q [%s]. Submit stays locked.\n%s\n", CleanText(st.ChallengeName), shortHash(rec.Fingerprint), next)
		return 0
	}

	ok, pending, why := needsYouAnswer(st)
	if !ok {
		if st.Validation.PersonConfirmedVia == needsYouVia {
			st.Validation.PersonConfirmed = false
			st.Validation.PersonConfirmedVia = ""
			_ = SaveState(statePath, st, extra)
		}
		if pending {
			return failMsg(stderr, 1, fmt.Sprintf("not confirmed: %s; the person answers it in Needs you on the page (`bashy app`), then run `challenge-guide confirm-request --state %s` again", why, statePath))
		}
		return failMsg(stderr, 1, fmt.Sprintf("not confirmed: %s; %s", why, again))
	}
	st.Validation.PersonConfirmed = true
	st.Validation.PersonConfirmedVia = needsYouVia
	if StageIndex(st.Stage) < StageIndex("submit") {
		st.Stage = "submit"
	}
	st.AddEvent(now, fmt.Sprintf("person answered Needs-you request %s themselves, confirming all person-only checks for entry fingerprint %s; Stage 8 (submit) unlocked", st.Validation.NeedsYou.RequestID, shortHash(st.Validation.NeedsYou.Fingerprint)))
	return finishState(f, statePath, st, extra, stdout, stderr,
		fmt.Sprintf("Stage 8/9 [submit] unlocked by the person's own answer in Needs you. Run `challenge-guide submit --state %s` for the person-only handoff.", statePath))
}
