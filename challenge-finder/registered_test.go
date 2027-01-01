package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Opt-in integration uses a caller-supplied staged Bashy, never a global
// registration. HOME is preserved; all generated command/skill/cache state is
// isolated under the test temporary directory.
func TestRegisteredFinderFromEmptyDirectory(t *testing.T) {
	runner := os.Getenv("CHALLENGE_FINDER_TEST_BASHY")
	if runner == "" {
		t.Skip("set CHALLENGE_FINDER_TEST_BASHY for registered-command regression")
	}
	runner, err := filepath.Abs(runner)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cwd := filepath.Join(root, "empty")
	if err = os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "CHALLENGE_FINDER_") {
			env = append(env, v)
		}
	}
	for key, dir := range map[string]string{
		"BASHY_HOME": "home", "BASHY_ASK_DIR": "ask", "BASHY_COMMANDS_DIR": "commands", "BASHY_SKILLS_DIR": "skills", "BASHY_COORD_DIR": "coord",
		"BASHY_ADAPTER_CACHE": "adapters", "XDG_CACHE_HOME": "cache", "XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_RUNTIME_DIR": "runtime", "TMPDIR": "tmp",
	} {
		path := filepath.Join(root, dir)
		if err = os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		env = append(env, key+"="+path)
	}
	env = append(env, "BASHY_BIN="+runner, "BASHY_COMMANDS_PATH=", "BASHY_SKILLS_PATH=", "BASHY_UPDATE_CHECK=off", "BASHY_HINTS=off", "CHALLENGE_FINDER_TODAY=2027-01-01", "GOPROXY=off", "GOSUMDB=off", "BASHY_OTEL_SPOOL="+filepath.Join(root, "spool.jsonl"))
	run := func(extra []string, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = cwd
		cmd.Env = append(append([]string{}, env...), extra...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return out
	}
	run(nil, "bash", filepath.Join(source, "register.sh"))
	raw := run([]string{"CHALLENGE_FINDER_DIR=" + filepath.Join(root, "default-state")}, runner, "challenge-finder", "--json", "--all")
	var list ListOutput
	if err = json.Unmarshal(raw, &list); err != nil || len(list.Challenges) == 0 {
		t.Fatalf("default list: %v %s", err, raw)
	}
	rules := run(nil, runner, "challenge-finder", "rules", "dev-new-year-2026-12-30", "--json")
	var rec RulesRecord
	if err = json.Unmarshal(rules, &rec); err != nil {
		t.Fatalf("default rules: %v %s", err, rules)
	}
	// Relative caller data overrides contain distinctive synthetic content.
	custom := filepath.Join(cwd, "custom")
	if err = os.Mkdir(custom, 0700); err != nil {
		t.Fatal(err)
	}
	row := []Challenge{{Name: "Caller-relative synthetic record", Site: "dev.to", Link: "https://example.org/synthetic", End: "not found", DateRead: "2027-01-01", Status: "open"}}
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	writePinnedFixture(t, custom, data, false)
	rb, err := os.ReadFile(filepath.Join(source, "data", "dev-new-year-2026-12-30.rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var customRules RulesRecord
	if err = json.Unmarshal(rb, &customRules); err != nil {
		t.Fatal(err)
	}
	customRules.Name = "Caller-relative synthetic rules"
	rb, err = json.Marshal(customRules)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(custom, "dev-new-year-2026-12-30.rules.json"), rb, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{"directory", []string{"CHALLENGE_FINDER_DATA_DIR=custom"}},
		{"individual", []string{"CHALLENGE_FINDER_LIST_PIN=custom/challenges.json", "CHALLENGE_FINDER_LIST_META=custom/challenges.meta.json", "CHALLENGE_FINDER_RULES_DIR=custom"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := append(append([]string{}, tc.env...), "CHALLENGE_FINDER_DIR="+filepath.Join(root, tc.name+"-state"))
			raw := run(e, runner, "challenge-finder", "--json", "--all")
			var got ListOutput
			if err := json.Unmarshal(raw, &got); err != nil || len(got.Challenges) != 1 || got.Challenges[0].Name != row[0].Name {
				t.Fatalf("override list: %v %s", err, raw)
			}
			raw = run(e, runner, "challenge-finder", "rules", "dev-new-year-2026-12-30", "--json")
			var gotRules RulesRecord
			if err := json.Unmarshal(raw, &gotRules); err != nil || gotRules.Name != customRules.Name {
				t.Fatalf("override rules: %v %s", err, raw)
			}
		})
	}
}
