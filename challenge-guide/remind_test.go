// Copyright (c) 2026 qiangli
// See LICENSE for licensing information

// Stand-in tests for the challenge-remind Bash# script (CONTRACT.md,
// R-01 to R-11). Every run uses a throwaway home, a fake bashy
// (REMIND_BASHY_BIN) that answers the schedule and notify probes from
// the environment and records every notify, and a fixed clock
// (--now). No real engine, route or notification is touched.
package challengeguide

import (
	"context"
	"encoding/json"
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
	testWork, err = os.MkdirTemp("", "challenge-remind-*")
	if err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(testWork)
	os.Exit(code)
}

func here(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

// bashyBin finds the bashy that runs the script: an explicit stand-in
// build first (REMIND_TEST_BASHY_BIN), then the bashy on the PATH.
func bashyBin(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake bashy is a POSIX shell fixture")
	}
	if bin := os.Getenv("REMIND_TEST_BASHY_BIN"); bin != "" {
		return bin
	}
	bin, err := exec.LookPath("bashy")
	if err != nil {
		t.Skip("no bashy on the PATH and REMIND_TEST_BASHY_BIN unset")
	}
	return bin
}

// fakeBashy answers with the real JSON shapes: schedule list carries
// the engine object (running, overdue); notify routes carries routes
// with available/selected plus preferences. FAKE_ENGINE is true/false,
// FAKE_ROUTE is ok/none, FAKE_NOTIFY_FAILS fails the send.
const fakeBashy = `#!/bin/sh
echo "$*" >> "$FAKE_LOG"
case "$*" in
  "schedule list --json") printf '%s\n' "{\"engine\":{\"running\":${FAKE_ENGINE:-false},\"overdue\":3},\"jobs\":[],\"kind\":\"list\",\"schema_version\":\"bashy-schedule-v1\"}" ;;
  "notify routes --json") if [ "${FAKE_ROUTE:-ok}" = ok ]; then printf '%s\n' '{"routes":[{"name":"web","available":true,"selected":true}],"preferences":{"routes":["web"]}}'; else printf '%s\n' '{"routes":[{"name":"web","available":true,"selected":false}],"preferences":{"routes":[]}}'; fi ;;
  notify\ *) if [ -n "$FAKE_NOTIFY_FAILS" ]; then exit 1; fi ;;
  *) echo "fake bashy: unexpected $*" >&2; exit 1 ;;
esac
`

type fixture struct {
	t     *testing.T
	bin   string
	dir   string
	rules string
	state string
	fake  string
	log   string
	home  string
	env   []string
}

func newFixture(t *testing.T, stateJSON string) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{
		t:     t,
		bin:   bashyBin(t),
		dir:   root,
		rules: filepath.Join(root, "rules.json"),
		state: filepath.Join(root, "state.json"),
		fake:  filepath.Join(root, "fakebashy"),
		log:   filepath.Join(root, "fake.log"),
		home:  filepath.Join(root, "bhome"),
	}
	rulesBytes, err := os.ReadFile(filepath.Join(here(t), "testdata", "rules-new-year.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.rules, rulesBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.state, []byte(stateJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.fake, []byte(fakeBashy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.home, 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

const freshState = `{"schema":"challenge-guide-state-1","ready_on":"2027-01-14","stage":"build","submitted":false,"sent":[]}` + "\n"

// tick runs one reminder tick at the given stand-in time.
func (f *fixture) tick(now string, extra ...string) (string, int) {
	return f.run(append([]string{"--now", now}, extra...)...)
}

func (f *fixture) run(args ...string) (string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	full := []string{"--bashsharp", filepath.Join(here(f.t), "remind.bsh"),
		"--rules", f.rules, "--state", f.state, "--tz", "Europe/Berlin"}
	cmd := exec.CommandContext(ctx, f.bin, append(full, args...)...)
	cmd.Env = append(os.Environ(),
		"HOME="+f.home, "BASHY_HOME="+f.home, "BASHY_HINTS=off",
		"BASHY_FLEET_DIR="+filepath.Join(f.home, "fleet"),
		"BASHY_APPS_DIR="+filepath.Join(f.home, "apps"), "BASHY_APPS_PATH=",
		"GOMODCACHE="+filepath.Join(testWork, "modcache"),
		"GOCACHE="+filepath.Join(testWork, "gocache"),
		"GOPATH="+filepath.Join(testWork, "gopath"),
		"REMIND_BASHY_BIN="+f.fake, "FAKE_LOG="+f.log)
	cmd.Env = append(cmd.Env, f.env...)
	cmd.Dir = f.dir
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		f.t.Fatalf("run %v: %v", args, err)
	}
	return string(out), code
}

// notifies returns the recorded notify subjects (one per send).
func (f *fixture) notifies() []string {
	f.t.Helper()
	b, err := os.ReadFile(f.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	var got []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "notify DEV") {
			got = append(got, strings.TrimPrefix(line, "notify "))
		}
	}
	return got
}

func (f *fixture) sentIDs() []string {
	f.t.Helper()
	b, err := os.ReadFile(f.state)
	if err != nil {
		f.t.Fatal(err)
	}
	var st struct {
		Sent []string `json:"sent"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		f.t.Fatal(err)
	}
	return st.Sent
}

func wantContains(t *testing.T, out, sub string) {
	t.Helper()
	if !strings.Contains(out, sub) {
		t.Fatalf("output missing %q:\n%s", sub, out)
	}
}

// R-04: a due date gives exactly one message across two ticks.
func TestDueReminderSentOnceAcrossTwoTicks(t *testing.T) {
	f := newFixture(t, freshState)
	out, code := f.tick("2027-01-14T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("tick 1: exit %d\n%s", code, out)
	}
	wantContains(t, out, "your ready date is today (Thu 14 Jan 2027, 09:00 CET)")
	wantContains(t, out, "The challenge closes in 4 days (Mon 18 Jan 2027, 08:59 CET)")
	wantContains(t, out, "Next step: build and test the entry.")
	out, code = f.tick("2027-01-14T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("tick 2: exit %d\n%s", code, out)
	}
	if got := f.notifies(); len(got) != 1 {
		t.Fatalf("want exactly 1 notify across two ticks, got %d: %v", len(got), got)
	}
	if got := f.sentIDs(); len(got) != 1 || got[0] != "ready" {
		t.Fatalf("want sent [ready], got %v", got)
	}
}

// R-01/R-02: engine off is checked first and warned about in plain
// words; a tick run by hand still sends what is due now.
func TestEngineOffWarnsButHandTickSends(t *testing.T) {
	f := newFixture(t, freshState)
	out, code := f.tick("2027-01-14T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantContains(t, out, "engine: not running (overdue 3)")
	wantContains(t, out, "bashy service enable schedule")
	wantContains(t, out, "route: web")
	if got := f.notifies(); len(got) != 1 {
		t.Fatalf("want 1 notify, got %v", got)
	}
}

// R-01: with the engine running, the preflight says so.
func TestEngineRunningReported(t *testing.T) {
	f := newFixture(t, freshState)
	f.env = []string{"FAKE_ENGINE=true"}
	out, code := f.tick("2027-01-01T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantContains(t, out, "engine: running")
	wantContains(t, out, "nothing due now.")
	if got := f.notifies(); len(got) != 0 {
		t.Fatalf("want no notify, got %v", got)
	}
}

// R-03: no usable route sends and marks nothing, offers --ics, exit 1.
func TestNoRouteSendsNothing(t *testing.T) {
	f := newFixture(t, freshState)
	f.env = []string{"FAKE_ROUTE=none"}
	out, code := f.tick("2027-01-17T10:00:00+01:00")
	if code != 1 {
		t.Fatalf("want exit 1, got %d\n%s", code, out)
	}
	wantContains(t, out, "a notification cannot arrive")
	wantContains(t, out, "--ics FILE")
	wantContains(t, out, "nothing was marked")
	if got := f.notifies(); len(got) != 0 {
		t.Fatalf("want no notify, got %v", got)
	}
	if got := f.sentIDs(); len(got) != 0 {
		t.Fatalf("want nothing marked, got %v", got)
	}
}

// R-04: a failed notify is not marked; the next tick delivers it once.
func TestNotifyFailureRetriesNextTick(t *testing.T) {
	f := newFixture(t, freshState)
	f.env = []string{"FAKE_NOTIFY_FAILS=1"}
	out, code := f.tick("2027-01-14T10:00:00+01:00")
	if code != 1 {
		t.Fatalf("want exit 1, got %d\n%s", code, out)
	}
	if got := f.sentIDs(); len(got) != 0 {
		t.Fatalf("want nothing marked after failure, got %v", got)
	}
	f.env = nil
	out, code = f.tick("2027-01-14T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("retry: exit %d\n%s", code, out)
	}
	if got := f.sentIDs(); len(got) != 1 || got[0] != "ready" {
		t.Fatalf("want sent [ready] after retry, got %v", got)
	}
}

// R-06: once submitted, only the result day still fires.
func TestSubmittedStopsExceptWinners(t *testing.T) {
	state := `{"schema":"challenge-guide-state-1","ready_on":"2027-01-14","stage":"submit","submitted":true,"sent":[]}` + "\n"
	f := newFixture(t, state)
	out, code := f.tick("2027-01-28T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantContains(t, out, "[ends-1d] stopped: submitted")
	got := f.notifies()
	if len(got) != 1 || !strings.Contains(got[0], "winners are announced today") {
		t.Fatalf("want only the winners notify, got %v", got)
	}
}

// R-08: the calendar file carries every dated reminder and sends
// and marks nothing.
func TestICSSecondWay(t *testing.T) {
	f := newFixture(t, freshState)
	icsPath := filepath.Join(f.dir, "dates.ics")
	out, code := f.tick("2027-01-10T10:00:00+01:00", "--ics", icsPath)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	b, err := os.ReadFile(icsPath)
	if err != nil {
		t.Fatal(err)
	}
	ics := string(b)
	for _, sub := range []string{
		"BEGIN:VCALENDAR", "END:VCALENDAR",
		"UID:ready@challenge-guide", "UID:ends-3d@challenge-guide",
		"UID:ends-1d@challenge-guide", "UID:winners@challenge-guide",
		"DTSTART:20270114T080000Z", // ready 09:00 CET
		"DTSTART:20270128T080000Z", // winners 09:00 CET
		"BEGIN:VALARM", "https://dev.to/challenges/new-year-2026-12-30",
	} {
		wantContains(t, ics, sub)
	}
	if n := strings.Count(ics, "BEGIN:VEVENT"); n != 4 {
		t.Fatalf("want 4 events, got %d:\n%s", n, ics)
	}
	if got := f.notifies(); len(got) != 0 {
		t.Fatalf("ics must send nothing, got %v", got)
	}
	if got := f.sentIDs(); len(got) != 0 {
		t.Fatalf("ics must mark nothing, got %v", got)
	}
}

// R-09: --dry-run previews without sending; --json reports once.
func TestDryRunAndJSON(t *testing.T) {
	f := newFixture(t, freshState)
	out, code := f.tick("2027-01-14T10:00:00+01:00", "--dry-run")
	if code != 0 {
		t.Fatalf("dry-run: exit %d\n%s", code, out)
	}
	wantContains(t, out, "would send [ready]:")
	if got := f.notifies(); len(got) != 0 {
		t.Fatalf("dry-run must send nothing, got %v", got)
	}
	if got := f.sentIDs(); len(got) != 0 {
		t.Fatalf("dry-run must mark nothing, got %v", got)
	}

	out, code = f.tick("2027-01-14T10:00:00+01:00", "--json")
	if code != 0 {
		t.Fatalf("json: exit %d\n%s", code, out)
	}
	var doc struct {
		Schema    string `json:"schema"`
		Preflight struct {
			EngineRunning bool `json:"engine_running"`
			RouteOK       bool `json:"route_ok"`
		} `json:"preflight"`
		Reminders []struct {
			ID     string `json:"id"`
			Action string `json:"action"`
		} `json:"reminders"`
		SentNow []string `json:"sent_now"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out)
	}
	if doc.Schema != "challenge-remind-1" || doc.Preflight.EngineRunning || !doc.Preflight.RouteOK {
		t.Fatalf("unexpected report: %+v", doc)
	}
	if len(doc.Reminders) != 4 || len(doc.SentNow) != 1 || doc.SentNow[0] != "ready" {
		t.Fatalf("want 4 reminders and sent_now [ready], got %+v", doc)
	}
}

// R-07: a missing date is named, never guessed; bad input exits 2.
func TestMissingDateAndBadInput(t *testing.T) {
	f := newFixture(t, freshState)
	noEnds := `{"schema":"challenge-rules-1","name":"DEV New Year Challenge","url":"","winners_on":"2027-01-28"}` + "\n"
	if err := os.WriteFile(f.rules, []byte(noEnds), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := f.tick("2027-01-14T10:00:00+01:00")
	if code != 0 {
		t.Fatalf("missing ends: exit %d\n%s", code, out)
	}
	wantContains(t, out, "ends: not found")
	if got := f.notifies(); len(got) != 1 {
		t.Fatalf("ready reminder should still fire, got %v", got)
	}

	if err := os.WriteFile(f.rules, []byte(`{"schema":"nope"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, code = f.tick("2027-01-14T10:00:00+01:00")
	if code != 2 {
		t.Fatalf("wrong schema: want exit 2, got %d", code)
	}
}
