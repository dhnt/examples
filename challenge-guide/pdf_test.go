package challengeguide

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pdfRules = `{"schema":"challenge-rules-1","name":"Synthetic Report Prize","site":"example.org","url":"https://example.org/report","rules_urls":["https://example.org/rules"],"read_on":"2027-01-09","starts":"2027-01-01T00:00:00Z","ends":"2027-01-20T23:59:00Z","team":"yes","min_age":18,"ai_allowed":"yes","language":"en","prompts":[{"id":"report","title":"One Report","entries_max":1,"tags":[],"required_sections":[],"needs":["pdf"]}]}`
const pdfFixture = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n4 0 obj\n<< /Length 48 >>\nstream\nBT /F1 12 Tf 72 720 Td (Synthetic report) Tj ET\nendstream\nendobj\n5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\nxref\n0 6\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \n0000000241 00000 n \n0000000338 00000 n \ntrailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n408\n%%EOF\n"

func TestRequiredOutputsNeverPassSilently(t *testing.T) {
	for _, tc := range []struct {
		name, rules, file, content, want string
		code                             int
	}{
		{"missing PDF", pdfRules, "", "", "missing pdf:", 1},
		{"invalid PDF", pdfRules, "entry.pdf", "not a PDF", "missing pdf:", 1},
		{"present PDF", pdfRules, "entry.pdf", pdfFixture, "you must check pdf content:", 0},
		{"unknown output", strings.Replace(goodRules, `"public_code", "demo"`, `"public_code", "demo", "unknown-format"`, 1), "", "", "unsupported required output unknown-format", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{}
			if strings.Contains(tc.rules, "unknown-format") {
				files = goodFiles()
			}
			if tc.file != "" {
				files[tc.file] = tc.content
			}
			f := newValFixture(t, tc.rules, files)
			out, code := f.run("2027-01-10T10:00:00Z")
			if code != tc.code || !strings.Contains(out, tc.want) {
				t.Fatalf("exit=%d want=%d: %s", code, tc.code, out)
			}
		})
	}
}

// Synthetic team replay: person decisions are fixture inputs, never real consent.
func TestPDFOnlyTeamNineStageReplay(t *testing.T) {
	f := newValFixture(t, pdfRules, map[string]string{})
	state := filepath.Join(f.root, "state.json")
	t.Setenv("CHALLENGE_GUIDE_NOW", "2027-01-10T10:00:00Z")
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", filepath.Join(valHere(t), "validate.bsh"))
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", f.bin)
	for _, pair := range []struct{ k, v string }{
		{"HOME", f.home}, {"BASHY_HOME", f.home}, {"GOMODCACHE", filepath.Join(f.work, "modcache")}, {"GOCACHE", filepath.Join(f.work, "gocache")}, {"GOPATH", filepath.Join(f.work, "gopath")},
	} {
		t.Setenv(pair.k, pair.v)
	}
	run := func(want int, args ...string) string {
		t.Helper()
		args = append(args, "--state", state)
		c, o, e := runCLI(t, args...)
		if c != want {
			t.Fatalf("%v exit=%d want=%d\n%s\n%s", args, c, want, o, e)
		}
		return o + e
	}
	run(0, "init", "--rules", f.rules, "--participants", "Ada Example,Bo Example")
	run(0, "rules", "confirm", "--by", "Ada Example")
	// The closed brainstorm session is a local stand-in for a completed team decision.
	exDir := filepath.Join(f.root, "examples")
	bs := filepath.Join(exDir, "brainstorm", "brainstorm.bsh")
	if err := os.MkdirAll(filepath.Dir(bs), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bs, []byte("#!/bin/sh\necho '{\"id\":\"report-ideas\",\"phase\":\"closed\",\"status\":\"done\",\"cards\":[{\"id\":\"r1\",\"text\":\"A synthetic report\",\"votes\":2}]}'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	fake, _ := makeFakeBashy(t, f.root)
	t.Setenv("CHALLENGE_GUIDE_EXAMPLES_DIR", exDir)
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", fake)
	run(0, "idea", "choose", "--session", "report-ideas", "--prompt", "report")
	t.Setenv("CHALLENGE_GUIDE_BASHY_BIN", f.bin)
	run(0, "plan", "set", "--ready-on", "2027-01-14")
	run(0, "build", "check", "--repo-dir", f.entry)
	run(0, "demo", "set")
	run(0, "write", "init", "--entry-dir", f.entry)
	if _, err := os.Stat(filepath.Join(f.entry, "post.md")); !os.IsNotExist(err) {
		t.Fatal("PDF-only entry must not scaffold a post")
	}
	run(2, "write", "done", "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "Fictional test participant: I approve the shown wording.")
	if err := os.WriteFile(filepath.Join(f.entry, "entry.pdf"), []byte(pdfFixture), 0600); err != nil {
		t.Fatal(err)
	}
	run(0, "write", "done", "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "Fictional test participant: I approve the shown wording.")
	run(0, "validate")
	run(1, "submit") // Person confirmation has not been given.
	// Any document change invalidates validation, including after person confirmation.
	before, _ := os.ReadFile(filepath.Join(f.entry, "entry.pdf"))
	changedState, changedExtra, _ := LoadState(state)
	changedState.Validation.PersonConfirmed = true
	if err := SaveState(state, changedState, changedExtra); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.entry, "entry.pdf"), append(before, []byte("changed")...), 0600); err != nil {
		t.Fatal(err)
	}
	run(1, "submit")
	if err := os.WriteFile(filepath.Join(f.entry, "entry.pdf"), before, 0600); err != nil {
		t.Fatal(err)
	}
	run(0, "validate")

	st, extra, err := LoadState(state)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Validation.Passed || st.Validation.PersonConfirmed {
		t.Fatal("validation must pass without inventing person consent")
	}
	// Model a person's later confirmation solely in this synthetic fixture.
	st.Validation.PersonConfirmed = true
	if err := SaveState(state, st, extra); err != nil {
		t.Fatal(err)
	}
	if out := run(0, "submit"); !strings.Contains(out, "STOP") {
		t.Fatal("must stop before publishing")
	}
	receipt := filepath.Join(f.root, "receipt.txt")
	if err := os.WriteFile(receipt, []byte("Synthetic offline receipt, nothing submitted\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run(0, "record-submitted", "--file", receipt)
	run(0, "look-back", "--lesson", "PDF-only entries require explicit artifact checks")
	st, _, err = LoadState(state)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Completed || st.Submission.ReceiptFile != receipt {
		b, _ := json.Marshal(st)
		t.Fatalf("replay incomplete: %s", b)
	}
}
