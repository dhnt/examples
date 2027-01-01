package challengeguide

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func approveFictionalWording(t *testing.T, state string) {
	t.Helper()
	code, _, err := runCLI(t, "write", "done", "--state", state, "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "Fictional participant: I approve the full wording shown.")
	if code != 0 {
		t.Fatalf("fictional approval failed: %s", err)
	}
}

func TestWordingApprovalMissingChangedAndReapproved(t *testing.T) {
	tmp := t.TempDir()
	state, entry, _ := setupEntryAtValidate(t, tmp)
	validator := filepath.Join(tmp, "validator.bsh")
	writeFullPassValidator(t, validator)
	t.Setenv("CHALLENGE_GUIDE_VALIDATOR", validator)
	st, extra, err := LoadState(state)
	if err != nil {
		t.Fatal(err)
	}
	st.WordingApproval = WordingApproval{}
	st.Validation.Passed = true
	st.Validation.PersonConfirmed = true
	if err := SaveState(state, st, extra); err != nil {
		t.Fatal(err)
	}
	if code, _, e := runCLI(t, "validate", "--state", state); code == 0 || !strings.Contains(e, "wording approval is missing") {
		t.Fatalf("missing approval: %d %s", code, e)
	}
	st, _, _ = LoadState(state)
	if st.Validation.Passed || st.Validation.PersonConfirmed {
		t.Fatal("old validation survived failure")
	}
	if code, _, _ := runCLI(t, "write", "done", "--state", state); code == 0 {
		t.Fatal("implicit write done accepted")
	}
	approveFictionalWording(t, state)
	if code, _, e := runCLI(t, "validate", "--state", state); code != 0 {
		t.Fatal(e)
	}
	st, extra, _ = LoadState(state)
	st.Validation.PersonConfirmed = true
	if err := SaveState(state, st, extra); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(entry, "post.md"))
	os.WriteFile(filepath.Join(entry, "post.md"), append(b, []byte("\nChanged fictional wording.\n")...), 0600)
	if ok, _ := SubmitGateStatus(st); ok {
		t.Fatal("changed wording left Submit unlocked")
	}
	if code, _, e := runCLI(t, "validate", "--state", state); code == 0 || !strings.Contains(e, "draft changed") {
		t.Fatalf("changed approval: %d %s", code, e)
	}
	approveFictionalWording(t, state)
	st, _, _ = LoadState(state)
	if st.Validation.Passed || st.Validation.PersonConfirmed {
		t.Fatal("reapproval preserved old validation")
	}
	if code, _, e := runCLI(t, "validate", "--state", state); code != 0 {
		t.Fatal(e)
	}
	st, _, _ = LoadState(state)
	if ok, _ := SubmitGateStatus(st); ok {
		t.Fatal("wording approval replaced terminal confirmation")
	}
}

func TestScaffoldUnknownFactsAndGapsBlockApproval(t *testing.T) {
	tmp := t.TempDir()
	state, entry, _ := setupEntryAtValidate(t, tmp)
	st, extra, _ := LoadState(state)
	rules, err := LoadRules(st.RulesPath)
	if err != nil {
		t.Fatal(err)
	}
	st.Build.RepoURL = ""
	st.Build.PriorWork = nil
	st.Demo = DemoState{}
	for i := range st.Ideas {
		st.Ideas[i].Summary = "An unbuilt Watered button"
	}
	body, err := ScaffoldPost(rules, st, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"example-org/example-repo", "unbuilt Watered", "Built and verified", "Prior work: none", "Created without AI", "architecture decisions", "demo.png"} {
		if strings.Contains(body, bad) {
			t.Fatalf("invented claim %q", bad)
		}
	}
	if !strings.Contains(body, "[DRAFT GAP:") {
		t.Fatal("unknowns lack markers")
	}
	os.WriteFile(filepath.Join(entry, "post.md"), []byte(body), 0600)
	if code, _, e := runCLI(t, "write", "done", "--state", state, "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "Fictional yes"); code == 0 || !strings.Contains(e, "unresolved") {
		t.Fatalf("gaps allowed: %d %s", code, e)
	}
	// Even a manually forged testimony matching the draft cannot clear gaps.
	st.WordingApproval.PostSHA256, _ = FileSHA256(filepath.Join(entry, "post.md"))
	st.WordingApproval.FullDraftShown = true
	st.WordingApproval.OwnWordsAsked = true
	st.WordingApproval.Approved = true
	st.WordingApproval.Note = "Fictional yes"
	SaveState(state, st, extra)
	if code, _, e := runCLI(t, "validate", "--state", state); code == 0 || !strings.Contains(e, "unresolved") {
		t.Fatalf("validate gaps: %d %s", code, e)
	}
}

func TestWriteInitInvalidatesWordingAndTerminalForPostAndPDF(t *testing.T) {
	tmp := t.TempDir()
	state, entry, _ := setupEntryAtValidate(t, tmp)
	for _, pdf := range []bool{false, true} {
		st, extra, _ := LoadState(state)
		st.Stage = "write"
		st.WordingApproval = WordingApproval{PostSHA256: "old-fixture-digest", FullDraftShown: true, OwnWordsAsked: true, Approved: true, Note: "Fictional old approval"}
		st.Validation.Passed = true
		st.Validation.PersonConfirmed = true
		if pdf {
			rules, err := LoadRules(st.RulesPath)
			if err != nil {
				t.Fatal(err)
			}
			for i := range rules.Prompts {
				if rules.Prompts[i].ID == st.PromptID {
					rules.Prompts[i].Needs = []string{"pdf"}
					rules.Prompts[i].Tags = nil
					rules.Prompts[i].RequiredSections = nil
				}
			}
			// Preserve the normal rule file; this private fixture gets its own rules copy.
			if !PDFOnly(rules, st.PromptID) {
				t.Fatal("fixture must select PDF-only path")
			}
			rp := filepath.Join(tmp, "pdf-rules.json")
			writeJSONFileForWording(t, rp, rules)
			st.RulesPath = rp
		}
		SaveState(state, st, extra)
		if code, _, e := runCLI(t, "write", "init", "--state", state, "--entry-dir", entry); code != 0 {
			t.Fatal(e)
		}
		st, _, _ = LoadState(state)
		if st.WordingApproval.PostSHA256 != "" || st.Validation.Passed || st.Validation.PersonConfirmed {
			t.Fatalf("init retained approvals pdf=%v", pdf)
		}
	}
}

func writeJSONFileForWording(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestWordingRequiresAllExplicitTestimonyAndReadyDate(t *testing.T) {
	tmp := t.TempDir()
	state, _, _ := setupEntryAtValidate(t, tmp)
	for _, args := range [][]string{
		{"--own-words-asked", "--wording-approved", "--approval-note", "Fictional yes"},
		{"--full-draft-shown", "--wording-approved", "--approval-note", "Fictional yes"},
		{"--full-draft-shown", "--own-words-asked", "--approval-note", "Fictional yes"},
		{"--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "  "},
	} {
		if code, _, _ := runCLI(t, append([]string{"write", "done", "--state", state}, args...)...); code == 0 {
			t.Fatal("incomplete testimony accepted")
		}
	}
	before, _ := os.ReadFile(state)
	if code, _, e := runCLI(t, "plan", "set", "--state", state); code == 0 || !strings.Contains(e, "ask the person") {
		t.Fatalf("missing agreed ready date: %d %s", code, e)
	}
	after, _ := os.ReadFile(state)
	if string(before) != string(after) {
		t.Fatal("missing date changed state")
	}
}

func TestInstalledSkillContainsRouteWithoutWalkthrough(t *testing.T) {
	if strings.Contains(EmbeddedSkill, "WALKTHROUGH.md") {
		t.Fatal("installed skill requires an absent companion")
	}
	for _, required := range []string{"ready date", "COMPLETE final draft", "own why and learning words", "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note", "confirm-person", "DRAFT GAP", "Do not build before the rules are confirmed and the idea is chosen", "Ask before choosing a licence"} {
		if !strings.Contains(EmbeddedSkill, required) {
			t.Fatalf("installed skill missing %q", required)
		}
	}
}

func TestNextAfterWriteInitRequiresWordingReviewForActualDraft(t *testing.T) {
	for _, pdf := range []bool{false, true} {
		name := "post"
		if pdf {
			name = "pdf"
		}
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			state, entry, _ := setupEntryAtValidate(t, tmp)
			st, extra, err := LoadState(state)
			if err != nil {
				t.Fatal(err)
			}
			st.Stage = "write"
			if pdf {
				rules, err := LoadRules(st.RulesPath)
				if err != nil {
					t.Fatal(err)
				}
				for i := range rules.Prompts {
					if rules.Prompts[i].ID == st.PromptID {
						rules.Prompts[i].Needs = []string{"pdf"}
						rules.Prompts[i].Tags = nil
						rules.Prompts[i].RequiredSections = nil
					}
				}
				if !PDFOnly(rules, st.PromptID) {
					t.Fatal("fixture must select PDF-only path")
				}
				rp := filepath.Join(tmp, "pdf-rules.json")
				writeJSONFileForWording(t, rp, rules)
				st.RulesPath = rp
			}
			if err := SaveState(state, st, extra); err != nil {
				t.Fatal(err)
			}
			if code, _, e := runCLI(t, "write", "init", "--state", state, "--entry-dir", entry); code != 0 {
				t.Fatal(e)
			}
			before, err := os.ReadFile(state)
			if err != nil {
				t.Fatal(err)
			}
			code, out, e := runCLI(t, "next", "--state", state, "--json")
			if code != 0 {
				t.Fatal(e)
			}
			var next struct {
				Who     string `json:"who_next"`
				Step    string `json:"next_step"`
				Offered bool   `json:"submit_offered"`
			}
			if err := json.Unmarshal([]byte(out), &next); err != nil {
				t.Fatal(err)
			}
			file := "post.md"
			if pdf {
				file = "entry.pdf"
			}
			for _, want := range []string{filepath.Join(entry, file), "complete actual draft", "own why/learning words", "exact wording", "--full-draft-shown", "--own-words-asked", "--wording-approved", "--approval-note TEXT", "supplied answer only", "--json"} {
				if !strings.Contains(next.Step, want) {
					t.Fatalf("missing %q in next: %s", want, next.Step)
				}
			}
			if next.Who != "agent" || next.Offered {
				t.Fatalf("wrong next actor or Submit offer: %+v", next)
			}
			if strings.Contains(next.Step, "write done --state") || (pdf && strings.Contains(next.Step, "post.md")) {
				t.Fatalf("obsolete route: %s", next.Step)
			}
			after, err := os.ReadFile(state)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatal("next mutated approval state")
			}
		})
	}
}
