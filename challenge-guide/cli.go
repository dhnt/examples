package challengeguide

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const EmbeddedSkill = `---
name: challenge-guide
description: Guide an individual or a team through entering an online AI or coding challenge in nine fixed stages (rules, idea, plan, build, demo, write, validate, submit, look back) with one small resumable state file per challenge. Starts existing bashy collaboration and media examples in place without copying them, gates Submit on a passing entry validator, and stops before Submit so only the person signs in, accepts terms, and publishes.
metadata:
  requires: "has=bashy"
---
# challenge-guide — nine stages from challenge rules to a validated entry

` + "```sh" + `
bashy challenge-guide init --rules challenges/dev-new-year-2026/rules.json
bashy challenge-guide status
bashy challenge-guide next
` + "```" + `

- **Nine fixed stages (` + "`stages.md`" + `):**
  1. ` + "`rules`" + ` — read ` + "`rules.json`" + ` (` + "`challenge-rules-1`" + `), check 30-day freshness and deadline, auto-select ` + "`alone`" + ` when teams are barred, confirm person eligibility (` + "`rules confirm`" + `).
  2. ` + "`idea`" + ` — ` + "`alone`" + `: up to 3 scored pitches, person picks one (` + "`idea propose`" + `, ` + "`idea choose`" + `); ` + "`team`" + `: private ideas, simultaneous reveal, 3-vote rounds with automatic tie runoff (` + "`idea reveal`" + `, ` + "`idea vote`" + `, ` + "`idea close-vote`" + `, ` + "`idea confirm`" + `), backed by ` + "`brainstorm`" + ` and ` + "`whiteboard`" + `.
  3. ` + "`plan`" + ` — own ready date before the official close, fallback cuts, team roles, and ` + "`remind.bsh`" + ` / ` + "`.ics`" + ` calendar reminders (` + "`plan set`" + `).
  4. ` + "`build`" + ` — verify ` + "`LICENSE`" + `, ` + "`README.md`" + `, first commit inside ` + "`starts..ends`" + `, fresh-clone check, prior-work credits, and secret/privacy scan (` + "`build check`" + `).
  5. ` + "`demo`" + ` — person approves rough draft first (` + "`--rough-approved`" + `), uses ` + "`film`" + `, ` + "`video`" + `, ` + "`demo-queue`" + `, or ` + "`founder-bootcamp`" + ` ` + "`deck`" + `/` + "`demo`" + ` (` + "`demo set`" + `).
  6. ` + "`write`" + ` — scaffold ` + "`entry/post.md`" + ` from ` + "`rules.json`" + ` without HTML comment leftovers (` + "`write init`" + `); person edits prose in own voice (` + "`write done`" + `).
  7. ` + "`validate`" + ` — run ` + "`validate.bsh`" + ` against ` + "`rules.json`" + ` and ` + "`entry/`" + `, binding the result to ` + "`post.md`" + ` SHA-256 and git ` + "`HEAD`" + ` (` + "`validate`" + `, ` + "`confirm-person`" + `).
  8. ` + "`submit`" + ` — **never offered before validation passes and person checks are confirmed**; stops before Submit so only the person signs in, accepts terms, and publishes, then records the link (` + "`record-submitted`" + `).
  9. ` + "`look back`" + ` — record lessons, guide repairs, and a ` + "`kb`" + ` note while keeping the winners-day reminder (` + "`look-back`" + `).
- **Existing examples started, never copied:** ` + "`challenge-guide tools`" + `, ` + "`team-setup`" + `, ` + "`team-backup`" + `, and ` + "`launch TOOL [ARGS...]`" + ` run ` + "`challenge-finder`" + `, ` + "`brainstorm`" + `, ` + "`whiteboard`" + `, ` + "`film`" + `, ` + "`video`" + `, ` + "`demo-queue`" + `, ` + "`founder-bootcamp`" + `, ` + "`remind`" + `, and ` + "`validate`" + ` in place.
`

const usageText = `Usage:
  challenge-guide --skill | --help
  challenge-guide init --rules RULES.json [--state STATE.json] [--id ID] [--mode alone|team] [--participants A,B,...] [--now RFC3339] [--json]
  challenge-guide status [--state STATE.json] [--rules RULES.json] [--now RFC3339] [--json]
  challenge-guide next [--state STATE.json] [--rules RULES.json] [--now RFC3339] [--json]
  challenge-guide rules confirm [--by PERSON] [--note TEXT] [--state STATE.json] [--now RFC3339] [--json]
  challenge-guide idea propose --title T --summary S [--public-data P] [--days N] [--prompt ID] [--judging J] [--by PERSON] [--recommend] [--state STATE.json] [--json]
  challenge-guide idea choose --id IDEA_ID [--prize-category CAT] [--state STATE.json] [--json]
  challenge-guide idea reveal [--state STATE.json] [--json]
  challenge-guide idea vote --by PERSON --picks ID[,ID,ID] [--state STATE.json] [--json]
  challenge-guide idea close-vote [--state STATE.json] [--json]
  challenge-guide idea confirm [--prize-category CAT] [--state STATE.json] [--json]
  challenge-guide team-setup [--start-brainstorm] [--state STATE.json] [--json]
  challenge-guide team-backup [--state STATE.json] [--json]
  challenge-guide plan set --ready-on YYYY-MM-DD [--fallback TEXT] [--role PERSON=TASK ...] [--ics FILE] [--tz ZONE] [--state STATE.json] [--json]
  challenge-guide build check --repo-dir DIR [--repo-url HTTPS_URL] [--prior-work TEXT ...] [--fresh-clone-ok] [--state STATE.json] [--json]
  challenge-guide demo set (--url HTTPS_URL | --file PATH) --rough-approved [--kind KIND] [--rehearsed] [--backup PATH] [--state STATE.json] [--json]
  challenge-guide write init --entry-dir DIR [--title T] [--ai-note TEXT] [--state STATE.json] [--json]
  challenge-guide write done [--entry-dir DIR] [--state STATE.json] [--json]
  challenge-guide validate [--online] [--confirm-person] [--state STATE.json] [--now RFC3339] [--json]
  challenge-guide confirm-person [--state STATE.json] [--now RFC3339] [--json]
  challenge-guide submit [--state STATE.json] [--now RFC3339] [--json]
  challenge-guide record-submitted --url HTTPS_URL [--side-forms-done] [--state STATE.json] [--now RFC3339] [--json]
  challenge-guide look-back --lesson TEXT [--repair TEXT] [--kb-note FILE] [--state STATE.json] [--now RFC3339] [--json]
  challenge-guide tools [--stage STAGE] [--mode alone|team] [--json]
  challenge-guide launch TOOL [-- ARGS...]
`

type parsedFlags struct {
	pos            []string
	rules          string
	state          string
	id             string
	mode           string
	participants   string
	now            string
	tz             string
	by             string
	note           string
	title          string
	summary        string
	publicData     string
	days           int
	prompt         string
	judging        string
	picks          string
	ideaID         string
	prizeCategory  string
	readyOn        string
	fallback       string
	ics            string
	roles          []string
	repoDir        string
	repoURL        string
	priorWork      []string
	entryDir       string
	aiNote         string
	url            string
	file           string
	kind           string
	backup         string
	lesson         string
	repair         string
	kbNote         string
	stage          string
	jsonOut        bool
	skill          bool
	help           bool
	recommend      bool
	freshCloneOK   bool
	roughApproved  bool
	rehearsed      bool
	online         bool
	confirmPerson  bool
	sideFormsDone  bool
	startBrain     bool
	forbiddenSubm  string
}

func boolFlags(name string) bool {
	switch name {
	case "--json", "--skill", "--help", "-h", "--recommend", "--fresh-clone-ok",
		"--rough-approved", "--rehearsed", "--online", "--confirm-person",
		"--side-forms-done", "--start-brainstorm",
		"--publish", "--sign-in", "--accept-terms", "--auto":
		return true
	}
	return false
}

func parseArgs(argv []string) (*parsedFlags, error) {
	f := &parsedFlags{}
	norm := make([]string, 0, len(argv))
	for _, a := range argv {
		if strings.HasPrefix(a, "--") && strings.Contains(a, "=") {
			k, v, _ := strings.Cut(a, "=")
			if boolFlags(k) {
				if v == "true" || v == "1" {
					norm = append(norm, k)
				} else if v == "false" || v == "0" {
					continue
				} else {
					return nil, fmt.Errorf("boolean flag %s accepts true or false, got %q", k, v)
				}
			} else {
				norm = append(norm, k, v)
			}
		} else {
			norm = append(norm, a)
		}
	}

	nextVal := func(i *int, flag string) (string, error) {
		if *i+1 >= len(norm) {
			return "", fmt.Errorf("flag %s requires a value; run `challenge-guide --help`", flag)
		}
		*i++
		return norm[*i], nil
	}

	for i := 0; i < len(norm); i++ {
		a := norm[i]
		if a == "--" {
			f.pos = append(f.pos, norm[i+1:]...)
			break
		}
		// Once `launch TOOL` is seen, pass remaining arguments untouched to TOOL.
		if len(f.pos) >= 2 && f.pos[0] == "launch" {
			f.pos = append(f.pos, a)
			continue
		}
		switch a {
		case "--skill":
			f.skill = true
		case "--help", "-h":
			f.help = true
		case "--json":
			f.jsonOut = true
		case "--recommend":
			f.recommend = true
		case "--fresh-clone-ok":
			f.freshCloneOK = true
		case "--rough-approved":
			f.roughApproved = true
		case "--rehearsed":
			f.rehearsed = true
		case "--online":
			f.online = true
		case "--confirm-person":
			f.confirmPerson = true
		case "--side-forms-done":
			f.sideFormsDone = true
		case "--start-brainstorm":
			f.startBrain = true
		case "--publish", "--sign-in", "--accept-terms", "--auto":
			f.forbiddenSubm = a
		case "--rules":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.rules = v
		case "--state":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.state = v
		case "--id":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.id = v
			f.ideaID = v
		case "--mode":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.mode = v
		case "--participants":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.participants = v
		case "--now":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.now = v
		case "--tz":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.tz = v
		case "--by":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.by = v
		case "--note":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.note = v
		case "--title":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.title = v
		case "--summary":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.summary = v
		case "--public-data":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.publicData = v
		case "--days":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("--days must be a non-negative integer, got %q", v)
			}
			f.days = n
		case "--prompt":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.prompt = v
		case "--judging":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.judging = v
		case "--picks":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.picks = v
		case "--prize-category":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.prizeCategory = v
		case "--ready-on":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.readyOn = v
		case "--fallback":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.fallback = v
		case "--ics":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.ics = v
		case "--role":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.roles = append(f.roles, v)
		case "--repo-dir":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.repoDir = v
		case "--repo-url":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.repoURL = v
		case "--prior-work":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.priorWork = append(f.priorWork, v)
		case "--entry-dir":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.entryDir = v
		case "--ai-note":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.aiNote = v
		case "--url":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.url = v
		case "--file":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.file = v
		case "--kind":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.kind = v
		case "--backup":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.backup = v
		case "--lesson":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.lesson = v
		case "--repair":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.repair = v
		case "--kb-note":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.kbNote = v
		case "--stage":
			v, err := nextVal(&i, a)
			if err != nil {
				return nil, err
			}
			f.stage = v
		default:
			if strings.HasPrefix(a, "-") {
				return nil, fmt.Errorf("unknown flag %q; run `challenge-guide --help`", a)
			}
			f.pos = append(f.pos, a)
		}
	}
	return f, nil
}

func resolveClock(flagNow string) (time.Time, error) {
	raw := strings.TrimSpace(flagNow)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_NOW"))
	}
	if raw == "" {
		return time.Now(), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("clock %q must be RFC 3339 with time zone (for example 2026-12-30T12:00:00-08:00)", raw)
	}
	return t, nil
}

func resolveStatePath(explicit, challengeID string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return explicit, nil
	}
	base := DefaultStateDir()
	if challengeID != "" {
		return filepath.Join(base, SlugifyID(challengeID), "state.json"), nil
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return "", fmt.Errorf("no state file found in %q; start one with `challenge-guide init --rules rules.json` or pass `--state FILE`", base)
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() {
			cand := filepath.Join(base, e.Name(), "state.json")
			if _, serr := os.Stat(cand); serr == nil {
				found = append(found, cand)
			}
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) == 0 {
		return "", fmt.Errorf("no challenge state found in %q; run `challenge-guide init --rules rules.json` first", base)
	}
	return "", fmt.Errorf("multiple challenges exist in %q; pass `--state FILE` or `--id CHALLENGE_ID`", base)
}

func loadContext(f *parsedFlags) (string, *StateDoc, map[string]any, *RulesDoc, error) {
	statePath, err := resolveStatePath(f.state, f.id)
	if err != nil {
		return "", nil, nil, nil, err
	}
	st, extra, err := LoadState(statePath)
	if err != nil {
		return "", nil, nil, nil, err
	}
	rulesPath := f.rules
	if rulesPath == "" {
		rulesPath = st.RulesPath
	}
	rules, err := LoadRules(rulesPath)
	if err != nil {
		return "", nil, nil, nil, err
	}
	return statePath, st, extra, rules, nil
}

func writeJSON(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return 0
}

func failMsg(stderr io.Writer, code int, msg string) int {
	fmt.Fprintf(stderr, "challenge-guide: %s\n", msg)
	return code
}

// Main runs the challenge-guide CLI and returns the process exit status.
func Main(argv []string, stdout, stderr io.Writer) int {
	f, err := parseArgs(argv)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if f.skill {
		fmt.Fprint(stdout, EmbeddedSkill)
		return 0
	}
	if f.help || len(f.pos) == 0 || f.pos[0] == "help" {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	if f.forbiddenSubm != "" {
		return failMsg(stderr, 2, fmt.Sprintf("refused %s: challenge-guide stops before Submit — only the person signs in, accepts terms, and publishes. Run `challenge-guide submit` to view the person-only checklist.", f.forbiddenSubm))
	}

	now, err := resolveClock(f.now)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	guideDir, examplesDir := ResolveDirs("")

	verb := f.pos[0]
	sub := ""
	if len(f.pos) > 1 {
		sub = f.pos[1]
	}

	switch verb {
	case "tools":
		stageFilter := ""
		if f.stage != "" {
			canon, ok := NormalizeStage(f.stage)
			if !ok {
				return failMsg(stderr, 2, fmt.Sprintf("unknown stage %q; choose one of: %s", f.stage, strings.Join(Stages, ", ")))
			}
			stageFilter = canon
		}
		modeFilter := strings.ToLower(strings.TrimSpace(f.mode))
		if modeFilter != "" && modeFilter != "alone" && modeFilter != "team" {
			return failMsg(stderr, 2, fmt.Sprintf("--mode must be `alone` or `team`, got %q", f.mode))
		}
		tools := CheckTools(examplesDir, guideDir, stageFilter, modeFilter)
		if f.jsonOut {
			return writeJSON(stdout, map[string]any{"examples_dir": examplesDir, "tools": tools})
		}
		for _, t := range tools {
			mark := "ready"
			if !t.Available {
				mark = "missing"
			}
			fmt.Fprintf(stdout, "[%s] %-17s stages=%s modes=%s — %s\n", mark, t.Name, strings.Join(t.Stages, ","), strings.Join(t.Modes, ","), t.Description)
			if t.LimitNote != "" {
				fmt.Fprintf(stdout, "        note: %s\n", t.LimitNote)
			}
			if !t.Available {
				fmt.Fprintf(stdout, "        fix:  check %s (or set CHALLENGE_GUIDE_EXAMPLES_DIR)\n", t.Path)
			}
		}
		return 0

	case "launch":
		if sub == "" {
			return failMsg(stderr, 2, "missing tool name; run `challenge-guide tools` and pass `challenge-guide launch TOOL [ARGS...]`")
		}
		if err := LaunchTool(examplesDir, guideDir, sub, f.pos[2:], nil, stdout, stderr); err != nil {
			return failMsg(stderr, 1, err.Error())
		}
		return 0

	case "init":
		return cmdInit(f, now, stdout, stderr)

	case "status", "next":
		return cmdStatus(f, verb == "next", now, guideDir, examplesDir, stdout, stderr)

	case "rules":
		if sub != "confirm" {
			return failMsg(stderr, 2, "expected `challenge-guide rules confirm [--by PERSON] [--note TEXT]`")
		}
		return cmdRulesConfirm(f, now, stdout, stderr)

	case "idea":
		switch sub {
		case "propose":
			return cmdIdeaPropose(f, now, stdout, stderr)
		case "choose":
			return cmdIdeaChoose(f, now, stdout, stderr)
		case "reveal":
			return cmdIdeaReveal(f, now, stdout, stderr)
		case "vote":
			return cmdIdeaVote(f, now, stdout, stderr)
		case "close-vote":
			return cmdIdeaCloseVote(f, now, stdout, stderr)
		case "confirm":
			return cmdIdeaConfirm(f, now, stdout, stderr)
		default:
			return failMsg(stderr, 2, "expected `challenge-guide idea propose|choose|reveal|vote|close-vote|confirm`")
		}

	case "team-setup":
		return cmdTeamSetup(f, now, guideDir, examplesDir, stdout, stderr)

	case "team-backup":
		return cmdTeamBackup(f, now, guideDir, examplesDir, stdout, stderr)

	case "plan":
		if sub != "set" {
			return failMsg(stderr, 2, "expected `challenge-guide plan set --ready-on YYYY-MM-DD [--fallback TEXT] [--ics FILE]`")
		}
		return cmdPlanSet(f, now, guideDir, examplesDir, stdout, stderr)

	case "build":
		if sub != "check" {
			return failMsg(stderr, 2, "expected `challenge-guide build check --repo-dir DIR [--repo-url HTTPS_URL] [--prior-work TEXT] --fresh-clone-ok`")
		}
		return cmdBuildCheck(f, now, stdout, stderr)

	case "demo":
		if sub != "set" {
			return failMsg(stderr, 2, "expected `challenge-guide demo set (--url HTTPS_URL | --file PATH) --rough-approved`")
		}
		return cmdDemoSet(f, now, stdout, stderr)

	case "write":
		switch sub {
		case "init":
			return cmdWriteInit(f, now, stdout, stderr)
		case "done":
			return cmdWriteDone(f, now, stdout, stderr)
		default:
			return failMsg(stderr, 2, "expected `challenge-guide write init --entry-dir DIR` or `challenge-guide write done`")
		}

	case "validate", "check":
		return cmdValidate(f, now, guideDir, stdout, stderr)

	case "confirm-person":
		return cmdConfirmPerson(f, now, stdout, stderr)

	case "submit":
		return cmdSubmit(f, now, stdout, stderr)

	case "record-submitted":
		return cmdRecordSubmitted(f, now, stdout, stderr)

	case "look-back", "look_back":
		return cmdLookBack(f, now, stdout, stderr)

	default:
		return failMsg(stderr, 2, fmt.Sprintf("unknown command %q; run `challenge-guide --help`", verb))
	}
}

func cmdInit(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	rules, err := LoadRules(f.rules)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	absRules, err := filepath.Abs(f.rules)
	if err == nil {
		f.rules = absRules
	}
	if rules.Ends != "" && rules.Ends != "not found" {
		endsAt, _ := time.Parse(time.RFC3339, rules.Ends)
		if !now.Before(endsAt) {
			return failMsg(stderr, 1, fmt.Sprintf("challenge %q already closed on %s; run `bashy challenge-finder` to pick an open challenge", rules.Name, rules.Ends))
		}
	}

	var participants []string
	if strings.TrimSpace(f.participants) != "" {
		for _, p := range strings.Split(f.participants, ",") {
			if c := CleanText(p); c != "" {
				participants = append(participants, c)
			}
		}
	}

	reqMode := strings.ToLower(strings.TrimSpace(f.mode))
	if reqMode != "" && reqMode != "alone" && reqMode != "team" {
		return failMsg(stderr, 2, fmt.Sprintf("--mode must be `alone` or `team`, got %q", f.mode))
	}
	mode := "alone"
	modeReason := ""
	switch rules.Team {
	case "no":
		if reqMode == "team" {
			return failMsg(stderr, 2, fmt.Sprintf("%s allows only one individual (`team: \"no\"` in rules.json); re-run with `--mode alone`", rules.Name))
		}
		if len(participants) > 1 {
			return failMsg(stderr, 2, fmt.Sprintf("%s allows no teams (`team: \"no\"`); list at most one participant", rules.Name))
		}
		mode = "alone"
		modeReason = "teams are not allowed by the rules; selected mode `alone` automatically"
	case "yes":
		if reqMode != "" {
			mode = reqMode
		} else if len(participants) >= 2 {
			mode = "team"
		}
		modeReason = fmt.Sprintf("teams are allowed; selected mode `%s`", mode)
	default:
		if reqMode != "" {
			mode = reqMode
		}
		modeReason = fmt.Sprintf("team policy is `not found` in rules.json (you must check the official page); selected mode `%s`", mode)
	}

	chalID := f.id
	if chalID == "" {
		base := filepath.Base(filepath.Dir(f.rules))
		if base != "" && base != "." && base != "data" && base != "testdata" && base != "challenges" {
			chalID = SlugifyID(base)
		} else {
			chalID = SlugifyID(rules.Name)
		}
	} else {
		chalID = SlugifyID(chalID)
	}

	statePath, err := resolveStatePath(f.state, chalID)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	fresh := Freshness(rules.ReadOn, now)
	promptID := ""
	if len(rules.Prompts) == 1 {
		promptID = rules.Prompts[0].ID
	}

	st := &StateDoc{
		Schema:         StateSchema,
		ChallengeID:    chalID,
		ChallengeName:  rules.Name,
		RulesPath:      f.rules,
		RulesReadOn:    rules.ReadOn,
		RulesFreshness: fresh,
		Mode:           mode,
		Stage:          "rules",
		Submitted:      false,
		Sent:           []string{},
		Participants:   participants,
		PromptID:       promptID,
		Validation:     ValidationState{MissingCount: -1},
	}
	st.AddEvent(now, fmt.Sprintf("stage 1 (rules) initialized from %s (%s)", filepath.Base(f.rules), modeReason))
	if err := SaveState(statePath, st, nil); err != nil {
		return failMsg(stderr, 1, err.Error())
	}

	if f.jsonOut {
		return writeJSON(stdout, map[string]any{
			"state_path":  statePath,
			"mode_reason": modeReason,
			"state":       st,
			"rules":       rules,
		})
	}

	fmt.Fprintf(stdout, "Stage 1/9 [rules] — %s (%s)\n", rules.Name, rules.Site)
	fmt.Fprintf(stdout, "  state file: %s\n", statePath)
	fmt.Fprintf(stdout, "  rules read: %s (%s)\n", rules.ReadOn, fresh)
	if fresh != "read" {
		fmt.Fprintf(stdout, "  warning:    rules_read_on is %s (>30 days or missing); re-read %s before entering\n", fresh, rules.URL)
	}
	fmt.Fprintf(stdout, "  window:     starts %s · ends %s · winners %s\n", valueOrNotFound(rules.Starts), valueOrNotFound(rules.Ends), valueOrNotFound(rules.WinnersOn))
	fmt.Fprintf(stdout, "  mode:       %s (%s)\n", mode, modeReason)
	fmt.Fprintf(stdout, "  eligibility: min_age=%s · ai_allowed=%s · language=%s · credit_prior_work=%t\n",
		valueOrNotFound(string(rules.MinAge)), valueOrNotFound(rules.AIAllowed), valueOrNotFound(rules.Language), rules.CreditPriorWork)
	fmt.Fprintf(stdout, "  prompts (%d):\n", len(rules.Prompts))
	for _, p := range rules.Prompts {
		fmt.Fprintf(stdout, "    - %s (%s) · needs=%s · judging=%s\n", p.Title, p.ID, strings.Join(p.Needs, ","), strings.Join(p.Judging, "; "))
	}
	if len(rules.Notes) > 0 {
		fmt.Fprintln(stdout, "  key rules notes:")
		for _, n := range rules.Notes {
			fmt.Fprintf(stdout, "    * %s\n", n)
		}
	}
	fmt.Fprintf(stdout, "  person decides next: check age, residence, employer policy, and licence on %s, then run:\n", strings.Join(append([]string{rules.URL}, rules.RulesURLs...), " "))
	fmt.Fprintf(stdout, "    challenge-guide rules confirm --state %s\n", statePath)
	return 0
}

func valueOrNotFound(s string) string {
	if strings.TrimSpace(s) == "" {
		return "not found"
	}
	return s
}

func timeRemainingWords(rules *RulesDoc, now time.Time) string {
	if rules.Ends == "" || rules.Ends == "not found" {
		return "deadline not found (person must check the challenge page)"
	}
	ends, err := time.Parse(time.RFC3339, rules.Ends)
	if err != nil {
		return "deadline unreadable"
	}
	diff := ends.Sub(now)
	if diff <= 0 {
		return fmt.Sprintf("closed (%s)", rules.Ends)
	}
	days := int(diff.Hours()) / 24
	hours := int(diff.Hours()) % 24
	if days > 0 {
		return fmt.Sprintf("%dd %dh left until %s", days, hours, rules.Ends)
	}
	return fmt.Sprintf("%dh left until %s", int(diff.Hours()), rules.Ends)
}

func nextActionSummary(st *StateDoc, rules *RulesDoc, statePath string) (who string, step string, submitOffered bool) {
	unlocked, lockReasons := SubmitGateStatus(st)
	submitOffered = unlocked && !st.Submitted && StageIndex(st.Stage) >= StageIndex("validate")
	switch st.Stage {
	case "rules":
		return "person", fmt.Sprintf("Review eligibility, age, residence, employer policy, and IP licence, then run `challenge-guide rules confirm --state %s`.", statePath), false
	case "idea":
		if st.Mode == "alone" {
			if len(st.Ideas) == 0 {
				return "agent", fmt.Sprintf("Propose up to 3 scored ideas with `challenge-guide idea propose --state %s ...` (no build starts before the person chooses).", statePath), false
			}
			return "person", fmt.Sprintf("Choose one of the %d proposed ideas with `challenge-guide idea choose --id ID --state %s` (no build starts before this choice).", len(st.Ideas), statePath), false
		}
		if !st.IdeasRevealed {
			return "team", fmt.Sprintf("Start `brainstorm` (`challenge-guide team-setup --state %s`), collect private ideas (`idea propose --by PERSON`), then run `challenge-guide idea reveal --state %s`.", statePath, statePath), false
		}
		if st.PendingWinnerID == "" {
			return "team", fmt.Sprintf("Each participant casts up to 3 votes (`idea vote --by PERSON --picks ...`), then run `challenge-guide idea close-vote --state %s`.", statePath), false
		}
		return "team", fmt.Sprintf("Confirm the winning idea (%s) with `challenge-guide idea confirm --state %s`.", st.PendingWinnerID, statePath), false
	case "plan":
		return "person+agent", fmt.Sprintf("Set your target ready date before %s and generate reminders (`.ics` or `remind.bsh`) with `challenge-guide plan set --ready-on YYYY-MM-DD --ics reminders.ics --state %s`.", rules.Ends, statePath), false
	case "build":
		return "agent+person", fmt.Sprintf("Build in a fresh repository started on/after %s, run the README from a clean clone, and verify with `challenge-guide build check --repo-dir DIR --fresh-clone-ok --state %s`.", valueOrNotFound(rules.Starts), statePath), false
	case "demo":
		return "person+agent", fmt.Sprintf("Approve the rough demo draft first (`film`, `video`, or `demo-queue`), then record the final demo with `challenge-guide demo set --rough-approved ... --state %s`.", statePath), false
	case "write":
		if st.EntryDir == "" {
			return "agent", fmt.Sprintf("Scaffold `post.md` from `rules.json` with `challenge-guide write init --entry-dir DIR --state %s`.", statePath), false
		}
		return "person", fmt.Sprintf("Edit `%s` in your own voice, verify claims and disclosures, then run `challenge-guide write done --state %s`.", filepath.Join(st.EntryDir, "post.md"), statePath), false
	case "validate":
		if !st.Validation.Passed {
			return "agent", fmt.Sprintf("Run `challenge-guide validate --state %s` and fix every `missing` item (Submit stays locked until validation passes).", statePath), false
		}
		if !unlocked {
			return "person", fmt.Sprintf("Submit is locked: %s", strings.Join(lockReasons, "; ")), false
		}
		return "person", fmt.Sprintf("Validation passed and person checks are confirmed. Run `challenge-guide submit --state %s` for the person-only submission checklist.", statePath), true
	case "submit":
		if !unlocked {
			return "person+agent", fmt.Sprintf("Submit is LOCKED (%s).", strings.Join(lockReasons, "; ")), false
		}
		return "person", fmt.Sprintf("STOP: sign in to %s in your own browser, accept official terms, and publish yourself; afterward record the link with `challenge-guide record-submitted --url HTTPS_URL --state %s`.", rules.Site, statePath), true
	case "look back":
		if st.Completed {
			return "person", fmt.Sprintf("All 9 stages complete (published: %s). Winners date: %s.", st.Submission.PublishedURL, valueOrNotFound(rules.WinnersOn)), false
		}
		return "person+agent", fmt.Sprintf("Record lessons and any guide repair with `challenge-guide look-back --lesson TEXT --repair TEXT --state %s`.", statePath), false
	default:
		return "person", "Inspect `state.json`.", false
	}
}

func cmdStatus(f *parsedFlags, shortNext bool, now time.Time, guideDir, examplesDir string, stdout, stderr io.Writer) int {
	statePath, st, _, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	who, nextStep, submitOffered := nextActionSummary(st, rules, statePath)
	unlocked, lockReasons := SubmitGateStatus(st)
	tools := CheckTools(examplesDir, guideDir, st.Stage, st.Mode)
	stageNum := StageIndex(st.Stage) + 1

	if f.jsonOut {
		return writeJSON(stdout, map[string]any{
			"state_path":        statePath,
			"stage":             st.Stage,
			"stage_number":      stageNum,
			"stages_total":      len(Stages),
			"mode":              st.Mode,
			"time_left":         timeRemainingWords(rules, now),
			"who_next":          who,
			"next_step":         nextStep,
			"submit_offered":    submitOffered,
			"submit_unlocked":   unlocked,
			"submit_lock_notes": lockReasons,
			"stage_tools":       tools,
			"state":             st,
		})
	}

	fmt.Fprintf(stdout, "%s — stage %d/9 [%s] · mode: %s · %s\n", rules.Name, stageNum, st.Stage, st.Mode, timeRemainingWords(rules, now))
	if !shortNext {
		fmt.Fprintf(stdout, "  state:  %s\n", statePath)
		if st.PromptID != "" {
			fmt.Fprintf(stdout, "  prompt: %s", st.PromptID)
			if st.ChosenIdeaID != "" {
				fmt.Fprintf(stdout, " · chosen idea: %s", st.ChosenIdeaID)
			} else if len(st.Ideas) > 0 {
				fmt.Fprintf(stdout, " · ideas proposed: %d (waiting on choice)", len(st.Ideas))
			}
			fmt.Fprintln(stdout)
		}
		if st.ReadyOn != "" {
			fmt.Fprintf(stdout, "  ready:  %s\n", st.ReadyOn)
		}
		var toolNames []string
		for _, t := range tools {
			if t.Available {
				toolNames = append(toolNames, t.Name)
			} else {
				toolNames = append(toolNames, t.Name+" (missing)")
			}
		}
		if len(toolNames) > 0 {
			fmt.Fprintf(stdout, "  tools:  %s\n", strings.Join(toolNames, ", "))
		}
		if submitOffered {
			fmt.Fprintln(stdout, "  submit: READY FOR PERSON (agent stops here; only the person signs in, accepts terms, and publishes)")
		} else if st.Submitted {
			fmt.Fprintf(stdout, "  submit: published by person (%s)\n", st.Submission.PublishedURL)
		} else {
			fmt.Fprintf(stdout, "  submit: NOT OFFERED (%s)\n", strings.Join(lockReasons, "; "))
		}
	}
	fmt.Fprintf(stdout, "  next [%s]: %s\n", who, nextStep)
	return 0
}

func cmdRulesConfirm(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	st.EligibilityConfirmed = true
	st.EligibilityBy = CleanText(f.by)
	st.EligibilityNote = CleanText(f.note)
	if StageIndex(st.Stage) < StageIndex("idea") {
		st.Stage = "idea"
	}
	st.AddEvent(now, "person confirmed rules and eligibility; advanced to stage 2 (idea)")
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 2/9 [idea] — eligibility confirmed for %s (mode: %s).\n", rules.Name, st.Mode)
	return 0
}

func requireMinStage(st *StateDoc, want string, fix string) error {
	if StageIndex(st.Stage) < StageIndex(want) {
		return fmt.Errorf("current stage is %q, before %q; %s", st.Stage, want, fix)
	}
	return nil
}

func cmdIdeaPropose(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if !st.EligibilityConfirmed {
		return failMsg(stderr, 2, fmt.Sprintf("stage 1 (`rules`) is not confirmed yet; run `challenge-guide rules confirm --state %s` first", statePath))
	}
	if st.Mode == "team" && st.IdeasRevealed {
		return failMsg(stderr, 2, "team ideas have already been revealed; writing is closed for this session")
	}
	if st.Mode == "alone" && len(st.Ideas) >= 3 {
		return failMsg(stderr, 2, "alone mode already holds 3 ideas; choose one with `challenge-guide idea choose --id ID`")
	}
	title := CleanText(f.title)
	summary := CleanText(f.summary)
	if title == "" || summary == "" {
		return failMsg(stderr, 2, "`idea propose` requires `--title TEXT` and `--summary TEXT`")
	}
	promptID := CleanText(f.prompt)
	if promptID == "" {
		promptID = st.PromptID
	}
	if promptID == "" && len(rules.Prompts) == 1 {
		promptID = rules.Prompts[0].ID
	}
	if promptID == "" {
		var ids []string
		for _, p := range rules.Prompts {
			ids = append(ids, p.ID)
		}
		return failMsg(stderr, 2, fmt.Sprintf("challenge has multiple prompts; pass `--prompt ID` (one of: %s)", strings.Join(ids, ", ")))
	}
	if _, ok := rules.FindPrompt(promptID); !ok {
		var ids []string
		for _, p := range rules.Prompts {
			ids = append(ids, p.ID)
		}
		return failMsg(stderr, 2, fmt.Sprintf("prompt %q is not in rules.json; choose one of: %s", promptID, strings.Join(ids, ", ")))
	}
	by := CleanText(f.by)
	if st.Mode == "team" {
		if by == "" {
			return failMsg(stderr, 2, "team mode requires `--by PARTICIPANT` on `idea propose`")
		}
		if len(st.Participants) > 0 && !sliceContains(st.Participants, by) {
			return failMsg(stderr, 2, fmt.Sprintf("participant %q is not in the team list (%s)", by, strings.Join(st.Participants, ", ")))
		}
	}
	pub := CleanText(f.publicData)
	if pub == "" {
		pub = "none without the entrant's explicit approval"
	}
	id := CleanText(f.id)
	if id == "" {
		id = strconv.Itoa(len(st.Ideas) + 1)
	}
	for _, existing := range st.Ideas {
		if existing.ID == id {
			return failMsg(stderr, 2, fmt.Sprintf("idea id %q already exists; pick a distinct `--id`", id))
		}
	}
	if f.recommend {
		for i := range st.Ideas {
			st.Ideas[i].Recommended = false
		}
	}
	st.PromptID = promptID
	item := IdeaItem{
		ID:          id,
		PromptID:    promptID,
		By:          by,
		Title:       title,
		Summary:     summary,
		PublicData:  pub,
		Days:        f.days,
		JudgingNote: CleanText(f.judging),
		Recommended: f.recommend,
	}
	st.Ideas = append(st.Ideas, item)
	st.AddEvent(now, fmt.Sprintf("recorded idea %s (%s) for prompt %s", item.ID, item.Title, promptID))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, item)
	}
	fmt.Fprintf(stdout, "Recorded idea %s for prompt %s: %s (public data: %s)\n", item.ID, promptID, item.Title, item.PublicData)
	return 0
}

func cmdIdeaChoose(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.Mode == "team" {
		return failMsg(stderr, 2, "team mode chooses ideas by vote (`idea reveal` -> `idea vote` -> `idea close-vote` -> `idea confirm`), not single-person `idea choose`")
	}
	target := CleanText(f.ideaID)
	if target == "" {
		return failMsg(stderr, 2, "pass `--id IDEA_ID` to choose one of the proposed ideas")
	}
	var chosen *IdeaItem
	for i := range st.Ideas {
		if st.Ideas[i].ID == target {
			chosen = &st.Ideas[i]
			break
		}
	}
	if chosen == nil {
		return failMsg(stderr, 2, fmt.Sprintf("no proposed idea has id %q; check `challenge-guide status --state %s`", target, statePath))
	}
	st.ChosenIdeaID = chosen.ID
	st.PromptID = chosen.PromptID
	if f.prizeCategory != "" {
		st.PrizeCategory = CleanText(f.prizeCategory)
	}
	if StageIndex(st.Stage) < StageIndex("plan") {
		st.Stage = "plan"
	}
	st.AddEvent(now, fmt.Sprintf("person chose idea %s (%s); advanced to stage 3 (plan)", chosen.ID, chosen.Title))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 3/9 [plan] — locked idea %s (%s).\n", chosen.ID, chosen.Title)
	return 0
}

func cmdIdeaReveal(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.Mode != "team" {
		return failMsg(stderr, 2, "`idea reveal` is for `team` mode; in `alone` mode run `challenge-guide idea choose --id ID`")
	}
	if len(st.Ideas) < 2 {
		return failMsg(stderr, 2, "add at least 2 team ideas with `challenge-guide idea propose --by PERSON ...` before revealing")
	}
	st.IdeasRevealed = true
	if len(st.VoteRounds) == 0 {
		cands := make([]string, 0, len(st.Ideas))
		for _, it := range st.Ideas {
			cands = append(cands, it.ID)
		}
		st.VoteRounds = append(st.VoteRounds, VoteRound{
			Round:      1,
			Candidates: cands,
			Votes:      map[string][]string{},
		})
	}
	st.AddEvent(now, fmt.Sprintf("revealed %d team ideas simultaneously; round 1 voting open (up to 3 votes per person)", len(st.Ideas)))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Revealed %d ideas; writing is locked and round 1 voting is open.\n", len(st.Ideas))
	for _, it := range st.Ideas {
		fmt.Fprintf(stdout, "  [%s] %s — %s\n", it.ID, it.Title, it.Summary)
	}
	return 0
}

func cmdIdeaVote(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.Mode != "team" || !st.IdeasRevealed || len(st.VoteRounds) == 0 {
		return failMsg(stderr, 2, "run `challenge-guide idea reveal` in team mode before casting votes")
	}
	cur := &st.VoteRounds[len(st.VoteRounds)-1]
	if cur.Closed {
		return failMsg(stderr, 2, fmt.Sprintf("vote round %d is already closed; run `challenge-guide idea confirm`", cur.Round))
	}
	by := CleanText(f.by)
	if by == "" {
		return failMsg(stderr, 2, "pass `--by PARTICIPANT` when voting")
	}
	if len(st.Participants) > 0 && !sliceContains(st.Participants, by) {
		return failMsg(stderr, 2, fmt.Sprintf("voter %q is not in participants (%s)", by, strings.Join(st.Participants, ", ")))
	}
	var picks []string
	seen := map[string]bool{}
	for _, raw := range strings.Split(f.picks, ",") {
		id := CleanText(raw)
		if id == "" {
			continue
		}
		if seen[id] {
			return failMsg(stderr, 2, fmt.Sprintf("duplicate vote for idea %q; each participant may give at most 1 vote per idea", id))
		}
		if !sliceContains(cur.Candidates, id) {
			return failMsg(stderr, 2, fmt.Sprintf("idea %q is not eligible in round %d (eligible: %s)", id, cur.Round, strings.Join(cur.Candidates, ", ")))
		}
		seen[id] = true
		picks = append(picks, id)
	}
	if len(picks) == 0 || len(picks) > 3 {
		return failMsg(stderr, 2, fmt.Sprintf("each participant casts 1 to 3 votes per round (got %d); pass `--picks ID[,ID,ID]`", len(picks)))
	}
	if cur.Votes == nil {
		cur.Votes = map[string][]string{}
	}
	cur.Votes[by] = picks
	st.AddEvent(now, fmt.Sprintf("round %d vote recorded from %s", cur.Round, by))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, cur)
	}
	fmt.Fprintf(stdout, "Recorded %d vote(s) from %s in round %d.\n", len(picks), by, cur.Round)
	return 0
}

func cmdIdeaCloseVote(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.Mode != "team" || len(st.VoteRounds) == 0 {
		return failMsg(stderr, 2, "no open team vote round; run `challenge-guide idea reveal` and `idea vote` first")
	}
	cur := &st.VoteRounds[len(st.VoteRounds)-1]
	if cur.Closed {
		return failMsg(stderr, 2, fmt.Sprintf("round %d is already closed", cur.Round))
	}
	if len(cur.Votes) == 0 {
		return failMsg(stderr, 2, fmt.Sprintf("no votes cast in round %d; cast votes with `challenge-guide idea vote --by PERSON --picks ...`", cur.Round))
	}
	winner, tied := TallyRound(cur)
	cur.Closed = true
	closedRoundNum := cur.Round
	if winner != "" {
		st.PendingWinnerID = winner
		st.AddEvent(now, fmt.Sprintf("round %d closed: idea %s won vote; awaiting team confirmation", closedRoundNum, winner))
	} else {
		nextRound := VoteRound{
			Round:      closedRoundNum + 1,
			Candidates: tied,
			Votes:      map[string][]string{},
		}
		st.VoteRounds = append(st.VoteRounds, nextRound)
		st.AddEvent(now, fmt.Sprintf("round %d tied between %s; opened runoff round %d with tied ideas only", closedRoundNum, strings.Join(tied, ", "), nextRound.Round))
	}
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	if winner != "" {
		fmt.Fprintf(stdout, "Round %d closed: idea %s won. Confirm with `challenge-guide idea confirm --state %s`.\n", closedRoundNum, winner, statePath)
	} else {
		fmt.Fprintf(stdout, "Round %d tied (%s). Opened runoff round %d for those ideas only — vote again with `challenge-guide idea vote`.\n", closedRoundNum, strings.Join(tied, ", "), closedRoundNum+1)
	}
	return 0
}

func cmdIdeaConfirm(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.Mode != "team" {
		return failMsg(stderr, 2, "`idea confirm` is for `team` mode; in `alone` mode run `challenge-guide idea choose --id ID`")
	}
	if st.PendingWinnerID == "" {
		return failMsg(stderr, 2, "no resolved vote winner yet; finish voting and run `challenge-guide idea close-vote` first")
	}
	st.ChosenIdeaID = st.PendingWinnerID
	for _, it := range st.Ideas {
		if it.ID == st.ChosenIdeaID {
			st.PromptID = it.PromptID
			break
		}
	}
	if f.prizeCategory != "" {
		st.PrizeCategory = CleanText(f.prizeCategory)
	}
	if StageIndex(st.Stage) < StageIndex("plan") {
		st.Stage = "plan"
	}
	st.AddEvent(now, fmt.Sprintf("team confirmed winning idea %s; advanced to stage 3 (plan)", st.ChosenIdeaID))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 3/9 [plan] — team confirmed winning idea %s.\n", st.ChosenIdeaID)
	return 0
}

func cmdTeamSetup(f *parsedFlags, now time.Time, guideDir, examplesDir string, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.Mode != "team" {
		return failMsg(stderr, 2, fmt.Sprintf("%s is running in `alone` mode; `team-setup` applies only when mode is `team`", rules.Name))
	}
	tools := CheckTools(examplesDir, guideDir, "", "team")
	if f.startBrain {
		sessID := st.BrainstormSession
		if sessID == "" {
			sessID = SlugifyID(st.ChallengeID + "-ideas")
		}
		var out bytes.Buffer
		err := LaunchTool(examplesDir, guideDir, "brainstorm", []string{"add", "--id", sessID, "--title", rules.Name}, nil, &out, stderr)
		if err != nil {
			return failMsg(stderr, 1, err.Error())
		}
		st.BrainstormSession = sessID
		st.AddEvent(now, fmt.Sprintf("started brainstorm session %s via existing brainstorm example", sessID))
		if err := SaveState(statePath, st, extra); err != nil {
			return failMsg(stderr, 1, err.Error())
		}
	}
	if f.jsonOut {
		return writeJSON(stdout, map[string]any{
			"brainstorm_session": st.BrainstormSession,
			"team_tools":         tools,
		})
	}
	fmt.Fprintf(stdout, "Team collaboration setup for %s (one host runs the apps; teammates join by link):\n", rules.Name)
	for _, t := range tools {
		stateWord := "available"
		if !t.Available {
			stateWord = "MISSING"
		}
		fmt.Fprintf(stdout, "  - %-12s [%s] %s\n", t.Name, stateWord, t.Description)
		if t.LimitNote != "" {
			fmt.Fprintf(stdout, "      limit: %s\n", t.LimitNote)
		}
	}
	if st.BrainstormSession != "" {
		fmt.Fprintf(stdout, "  active brainstorm session: %s\n", st.BrainstormSession)
	}
	fmt.Fprintln(stdout, "  before meeting: rehearse on two devices with fictitious people, and run `challenge-guide team-backup` after each session.")
	return 0
}

func cmdTeamBackup(f *parsedFlags, now time.Time, guideDir, examplesDir string, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	var out bytes.Buffer
	if err := LaunchTool(examplesDir, guideDir, "brainstorm", []string{"backup"}, nil, &out, stderr); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	snap := CleanText(out.String())
	st.Demo.BackupPath = snap
	st.AddEvent(now, fmt.Sprintf("backed up brainstorm session (%s)", snap))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, map[string]any{"backup_path": snap})
	}
	fmt.Fprintf(stdout, "Brainstorm backup saved: %s\n", snap)
	return 0
}

func cmdPlanSet(f *parsedFlags, now time.Time, guideDir, examplesDir string, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.ChosenIdeaID == "" {
		return failMsg(stderr, 2, "no idea is chosen yet; complete stage 2 (`idea choose` or team `idea confirm`) before setting the plan or starting any build")
	}
	ready := strings.TrimSpace(f.readyOn)
	readyDate, err := time.Parse("2006-01-02", ready)
	if err != nil {
		return failMsg(stderr, 2, "pass `--ready-on YYYY-MM-DD` (for example `--ready-on 2027-01-14`)")
	}
	loc := time.Local
	if f.tz != "" {
		l, lerr := time.LoadLocation(f.tz)
		if lerr != nil {
			return failMsg(stderr, 2, fmt.Sprintf("unknown time zone %q", f.tz))
		}
		loc = l
	}
	readyAt := time.Date(readyDate.Year(), readyDate.Month(), readyDate.Day(), 9, 0, 0, 0, loc)
	warnEarly := ""
	if rules.Ends != "" && rules.Ends != "not found" {
		endsAt, _ := time.Parse(time.RFC3339, rules.Ends)
		if !readyAt.Before(endsAt) {
			return failMsg(stderr, 2, fmt.Sprintf("ready date %s must be strictly before official deadline %s", ready, rules.Ends))
		}
		if endsAt.Sub(readyAt) < 72*time.Hour {
			warnEarly = fmt.Sprintf("warning: ready date %s is less than 3 days before %s; OpenClaw shipped safely by finishing >=3 days early", ready, rules.Ends)
		}
	}

	roles := map[string]string{}
	for k, v := range st.Plan.Roles {
		roles[k] = v
	}
	for _, r := range f.roles {
		who, task, ok := strings.Cut(r, "=")
		who, task = CleanText(who), CleanText(task)
		if !ok || who == "" || task == "" {
			return failMsg(stderr, 2, fmt.Sprintf("--role %q must have form PERSON=TASK", r))
		}
		roles[who] = task
	}

	st.ReadyOn = ready
	st.Plan.ReadyOn = ready
	if f.fallback != "" {
		st.Plan.FallbackCut = CleanText(f.fallback)
	}
	if len(roles) > 0 {
		st.Plan.Roles = roles
	}
	if f.ics != "" {
		absICS, aerr := filepath.Abs(f.ics)
		if aerr == nil {
			f.ics = absICS
		}
		if err := os.MkdirAll(filepath.Dir(f.ics), 0o700); err != nil {
			return failMsg(stderr, 1, fmt.Sprintf("cannot create folder for --ics %q: %v", f.ics, err))
		}
		// Save state first so remind.bsh (if present) sees ready_on.
		if err := SaveState(statePath, st, extra); err != nil {
			return failMsg(stderr, 1, err.Error())
		}
		wroteViaRemind := false
		remindPath := resolveToolPath(ToolSpec{Name: "remind", RelPath: "challenge-guide/remind.bsh"}, examplesDir, guideDir)
		if _, rerr := os.Stat(remindPath); rerr == nil {
			var out, errBuf bytes.Buffer
			remArgs := []string{"--rules", st.RulesPath, "--state", statePath, "--ics", f.ics, "--now", now.Format(time.RFC3339)}
			if f.tz != "" {
				remArgs = append(remArgs, "--tz", f.tz)
			}
			if lerr := LaunchTool(examplesDir, guideDir, "remind", remArgs, nil, &out, &errBuf); lerr == nil {
				wroteViaRemind = true
			}
		}
		if !wroteViaRemind {
			icsBody := RenderICS(rules, st, loc)
			if err := os.WriteFile(f.ics, []byte(icsBody), 0o600); err != nil {
				return failMsg(stderr, 1, fmt.Sprintf("cannot write calendar file %q: %v", f.ics, err))
			}
		}
		st.Plan.ICSPath = f.ics
	}
	if StageIndex(st.Stage) < StageIndex("build") {
		st.Stage = "build"
	}
	st.AddEvent(now, fmt.Sprintf("plan locked (ready_on=%s); advanced to stage 4 (build)", ready))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	if warnEarly != "" {
		fmt.Fprintln(stdout, warnEarly)
	}
	fmt.Fprintf(stdout, "Stage 4/9 [build] — target ready date set to %s.\n", ready)
	if st.Plan.ICSPath != "" {
		fmt.Fprintf(stdout, "  calendar fallback written: %s\n", st.Plan.ICSPath)
	}
	return 0
}

func cmdBuildCheck(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if err := requireMinStage(st, "build", fmt.Sprintf("set dates first with `challenge-guide plan set --ready-on YYYY-MM-DD --state %s`", statePath)); err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	dir := strings.TrimSpace(f.repoDir)
	if dir == "" {
		dir = st.Build.RepoDir
	}
	if dir == "" {
		return failMsg(stderr, 2, "pass `--repo-dir DIR` pointing to the entry repository")
	}
	absDir, err := filepath.Abs(dir)
	if err == nil {
		dir = absDir
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return failMsg(stderr, 2, fmt.Sprintf("repository folder %q does not exist; create a fresh repository inside the entry period first", dir))
	}

	var problems []string
	for _, reqFile := range []string{"LICENSE", "README.md"} {
		fi, ferr := os.Stat(filepath.Join(dir, reqFile))
		if ferr != nil || fi.Size() == 0 {
			problems = append(problems, fmt.Sprintf("missing or empty %s in %s", reqFile, dir))
		}
	}

	earliest, head, isGit, gerr := InspectGitRepo(dir)
	if gerr != nil {
		problems = append(problems, gerr.Error())
	} else if isGit && earliest != "" && rules.Starts != "" && rules.Starts != "not found" {
		startsAt, serr := time.Parse(time.RFC3339, rules.Starts)
		firstAt, ferr := time.Parse(time.RFC3339, earliest)
		if serr == nil && ferr == nil && firstAt.Before(startsAt) {
			problems = append(problems, fmt.Sprintf("earliest commit (%s) predates official start (%s); create a fresh repository started inside the entry period and credit prior work explicitly", earliest, rules.Starts))
		}
	}

	if f.repoURL != "" {
		if uerr := CheckPublicHTTPS(f.repoURL); uerr != nil {
			problems = append(problems, uerr.Error())
		}
	}

	prior := st.Build.PriorWork
	for _, pw := range f.priorWork {
		if c := CleanText(pw); c != "" {
			prior = append(prior, c)
		}
	}
	if rules.CreditPriorWork && len(prior) == 0 {
		problems = append(problems, "rules require crediting prior work; pass `--prior-work \"tool or library (or none)\"`")
	}

	freshOK := f.freshCloneOK || st.Build.FreshCloneOK
	if !freshOK {
		problems = append(problems, "fresh-clone README run not confirmed; run the README steps in a clean temporary clone, then pass `--fresh-clone-ok`")
	}

	findings, serr := ScanPrivateFindings(dir)
	if serr != nil {
		problems = append(problems, fmt.Sprintf("privacy scan error: %v", serr))
	} else if len(findings) > 0 {
		limit := minInt(len(findings), 3)
		problems = append(problems, fmt.Sprintf("private data or secret found (%d total): %s — remove before pushing publicly", len(findings), strings.Join(findings[:limit], "; ")))
	}

	if len(problems) > 0 {
		return failMsg(stderr, 1, "build check failed:\n  - "+strings.Join(problems, "\n  - "))
	}

	st.Build = BuildState{
		RepoDir:       dir,
		RepoURL:       CleanText(f.repoURL),
		FirstCommitAt: earliest,
		CodeCommit:    head,
		FreshCloneOK:  true,
		PriorWork:     prior,
		CheckedAt:     now.UTC().Format(time.RFC3339),
	}
	if StageIndex(st.Stage) < StageIndex("demo") {
		st.Stage = "demo"
	}
	st.AddEvent(now, fmt.Sprintf("build verified (%s); advanced to stage 5 (demo)", filepath.Base(dir)))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 5/9 [demo] — build verified (%s).\n", dir)
	return 0
}

func cmdDemoSet(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if err := requireMinStage(st, "demo", fmt.Sprintf("pass `challenge-guide build check --state %s` first", statePath)); err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if !f.roughApproved && !st.Demo.RoughDraftApproved {
		return failMsg(stderr, 2, "person must approve the storyboard/rough draft before final demo (`--rough-approved`); use `challenge-guide launch film` or `launch video` for a rough draft first")
	}
	if st.Mode == "team" && !f.rehearsed && !st.Demo.RehearsedTwoDevice {
		return failMsg(stderr, 2, "team mode requires a two-device rehearsal with fictitious participants first; pass `--rehearsed` once verified")
	}
	if strings.TrimSpace(f.url) == "" && strings.TrimSpace(f.file) == "" {
		return failMsg(stderr, 2, "pass `--url HTTPS_URL` (live deployment or public video) or `--file PATH` (local screenshot/video)")
	}
	demoURL := ""
	demoFile := ""
	if strings.TrimSpace(f.url) != "" {
		if err := CheckPublicHTTPS(f.url); err != nil {
			return failMsg(stderr, 2, err.Error())
		}
		demoURL = strings.TrimSpace(f.url)
	}
	if strings.TrimSpace(f.file) != "" {
		absFile, aerr := filepath.Abs(f.file)
		if aerr == nil {
			f.file = absFile
		}
		fi, ferr := os.Stat(f.file)
		if ferr != nil || fi.IsDir() || fi.Size() == 0 {
			return failMsg(stderr, 2, fmt.Sprintf("demo file %q is missing or empty", f.file))
		}
		demoFile = f.file
	}
	kind := CleanText(f.kind)
	if kind == "" {
		if demoURL != "" {
			kind = "deployed_url"
		} else {
			kind = "media_file"
		}
	}
	st.Demo.Kind = kind
	st.Demo.URL = demoURL
	st.Demo.File = demoFile
	st.Demo.RoughDraftApproved = true
	if st.Mode == "team" {
		st.Demo.RehearsedTwoDevice = true
	}
	if f.backup != "" {
		st.Demo.BackupPath = CleanText(f.backup)
	}
	if StageIndex(st.Stage) < StageIndex("write") {
		st.Stage = "write"
	}
	st.AddEvent(now, "demo approved and verified; advanced to stage 6 (write)")
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintln(stdout, "Stage 6/9 [write] — demo recorded.")
	return 0
}

func cmdWriteInit(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if err := requireMinStage(st, "write", fmt.Sprintf("complete stage 5 (`challenge-guide demo set --state %s`) first", statePath)); err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	dir := strings.TrimSpace(f.entryDir)
	if dir == "" {
		dir = st.EntryDir
	}
	if dir == "" {
		return failMsg(stderr, 2, "pass `--entry-dir DIR` where `post.md` will be written")
	}
	absDir, err := filepath.Abs(dir)
	if err == nil {
		dir = absDir
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return failMsg(stderr, 1, fmt.Sprintf("cannot create entry folder %q: %v", dir, err))
	}
	// Copy local screenshot into entryDir if demo was a local image so post.md image check resolves beside post.md.
	if st.Demo.File != "" {
		ext := strings.ToLower(filepath.Ext(st.Demo.File))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" || ext == ".gif" {
			dst := filepath.Join(dir, filepath.Base(st.Demo.File))
			if dst != st.Demo.File {
				if raw, rerr := os.ReadFile(st.Demo.File); rerr == nil {
					_ = os.WriteFile(dst, raw, 0o600)
				}
			}
		}
	}
	// Link entryDir/code to st.Build.RepoDir when RepoDir exists and entryDir/code does not yet exist.
	codeLink := filepath.Join(dir, "code")
	if st.Build.RepoDir != "" {
		if _, lerr := os.Lstat(codeLink); lerr != nil {
			_ = os.Symlink(st.Build.RepoDir, codeLink)
		}
	}

	body, err := ScaffoldPost(rules, st, f.title, f.aiNote)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	postPath := filepath.Join(dir, "post.md")
	if err := os.WriteFile(postPath, []byte(body), 0o600); err != nil {
		return failMsg(stderr, 1, fmt.Sprintf("cannot write %q: %v", postPath, err))
	}
	st.EntryDir = dir
	st.WriteEditedByPerson = false
	st.Validation.Passed = false
	st.AddEvent(now, fmt.Sprintf("scaffolded %s from rules.json template", postPath))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, map[string]any{"post_path": postPath, "state": st})
	}
	fmt.Fprintf(stdout, "Wrote draft post: %s\nEdit it in your own voice, then run `challenge-guide write done --state %s`.\n", postPath, statePath)
	return 0
}

func cmdWriteDone(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if f.entryDir != "" {
		if abs, aerr := filepath.Abs(f.entryDir); aerr == nil {
			st.EntryDir = abs
		} else {
			st.EntryDir = f.entryDir
		}
	}
	if st.EntryDir == "" {
		return failMsg(stderr, 2, "entry folder is not set; run `challenge-guide write init --entry-dir DIR` or pass `--entry-dir DIR`")
	}
	postPath := filepath.Join(st.EntryDir, "post.md")
	fi, ferr := os.Stat(postPath)
	if ferr != nil || fi.Size() == 0 {
		return failMsg(stderr, 2, fmt.Sprintf("missing or empty %q; write the post draft first", postPath))
	}
	findings, serr := ScanPrivateFindings(st.EntryDir)
	if serr == nil && len(findings) > 0 {
		limit := minInt(len(findings), 3)
		return failMsg(stderr, 1, fmt.Sprintf("private data or secret found in entry folder (%s); remove before validation", strings.Join(findings[:limit], "; ")))
	}
	st.WriteEditedByPerson = true
	if StageIndex(st.Stage) < StageIndex("validate") {
		st.Stage = "validate"
	}
	st.AddEvent(now, "person reviewed and finalized post.md prose; advanced to stage 7 (validate)")
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 7/9 [validate] — post ready for validation (`challenge-guide validate --state %s`).\n", statePath)
	return 0
}

func cmdValidate(f *parsedFlags, now time.Time, guideDir string, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if st.EntryDir == "" {
		return failMsg(stderr, 2, "no entry folder recorded; run `challenge-guide write init --entry-dir DIR` and `write done` first")
	}
	postHash, codeCommit, herr := CurrentEntryHashes(st)
	if herr != nil {
		return failMsg(stderr, 2, herr.Error())
	}

	valScript := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_VALIDATOR"))
	if valScript == "" {
		valScript = filepath.Join(guideDir, "validate.bsh")
	}
	if fi, serr := os.Stat(valScript); serr != nil || fi.IsDir() {
		st.Validation = ValidationState{
			Passed:       false,
			RanAt:        now.UTC().Format(time.RFC3339),
			MissingCount: 1,
			MissingLines: []string{"validate.bsh not found"},
		}
		_ = SaveState(statePath, st, extra)
		return failMsg(stderr, 1, fmt.Sprintf("validator script not found at %q; merge `validate.bsh` into challenge-guide/ or set CHALLENGE_GUIDE_VALIDATOR=/path/to/validate.bsh (Submit stays locked)", valScript))
	}

	cmdArgs := []string{"--bashsharp", valScript, "validate"}
	if f.online {
		cmdArgs = append(cmdArgs, "--online")
	}
	cmdArgs = append(cmdArgs, st.RulesPath, st.EntryDir)
	if st.PromptID != "" {
		cmdArgs = append(cmdArgs, st.PromptID)
	}

	cmd := exec.Command(BashyBin(), cmdArgs...)
	cmd.Env = append(os.Environ(), "CHALLENGE_GUIDE_NOW="+now.Format(time.RFC3339))
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()

	rawOut := outBuf.String()
	var okCount, missingCount, checkCount int
	var missingLines, checkLines []string
	for _, rawLine := range strings.Split(rawOut, "\n") {
		line := CleanText(rawLine)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		switch {
		case strings.HasPrefix(low, "ok ") || strings.HasPrefix(low, "ok:") || low == "ok":
			okCount++
		case strings.HasPrefix(low, "missing ") || strings.HasPrefix(low, "missing:") || low == "missing":
			missingCount++
			missingLines = append(missingLines, line)
		case strings.HasPrefix(low, "you must check"):
			checkCount++
			checkLines = append(checkLines, line)
		}
	}

	passed := runErr == nil && missingCount == 0
	personConf := false
	if passed && f.confirmPerson {
		personConf = true
	}

	st.Validation = ValidationState{
		Passed:          passed,
		RanAt:           now.UTC().Format(time.RFC3339),
		MissingCount:    missingCount,
		CheckCount:      checkCount,
		OKCount:         okCount,
		PersonChecks:    checkLines,
		MissingLines:    missingLines,
		PostSHA256:      postHash,
		CodeCommit:      codeCommit,
		PersonConfirmed: personConf,
	}
	if passed && personConf && StageIndex(st.Stage) < StageIndex("submit") {
		st.Stage = "submit"
	} else if StageIndex(st.Stage) < StageIndex("validate") {
		st.Stage = "validate"
	}
	if passed {
		st.AddEvent(now, fmt.Sprintf("validator passed (ok=%d, you_must_check=%d, post_sha256=%s)", okCount, checkCount, shortHash(postHash)))
	} else {
		st.AddEvent(now, fmt.Sprintf("validator failed (missing=%d); Submit stays locked", missingCount))
	}
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}

	if f.jsonOut {
		_ = writeJSON(stdout, map[string]any{
			"passed":            passed,
			"validator_output":  strings.TrimSpace(rawOut),
			"validator_stderr":  strings.TrimSpace(errBuf.String()),
			"validation":        st.Validation,
			"submit_unlocked":   passed && personConf,
		})
		if !passed {
			return 1
		}
		return 0
	}

	if rawOut != "" {
		fmt.Fprint(stdout, rawOut)
		if !strings.HasSuffix(rawOut, "\n") {
			fmt.Fprintln(stdout)
		}
	}
	if errBuf.Len() > 0 {
		fmt.Fprint(stderr, errBuf.String())
	}
	if !passed {
		return failMsg(stderr, 1, fmt.Sprintf("validation did not pass (%d missing); fix the items above and re-run `challenge-guide validate --state %s` (Submit is not offered)", missingCount, statePath))
	}
	if !personConf {
		fmt.Fprintf(stdout, "Validator script checks passed (post_sha256=%s). Review every `you must check` item above, then confirm as the entrant:\n  challenge-guide confirm-person --state %s\n", shortHash(postHash), statePath)
	} else {
		fmt.Fprintf(stdout, "Stage 8/9 [submit] unlocked (post_sha256=%s). Run `challenge-guide submit --state %s` for the person-only browser steps.\n", shortHash(postHash), statePath)
	}
	return 0
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func cmdConfirmPerson(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, _, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if !st.Validation.Passed {
		return failMsg(stderr, 1, fmt.Sprintf("cannot confirm person checks before `challenge-guide validate --state %s` passes with zero `missing` items", statePath))
	}
	postHash, codeCommit, herr := CurrentEntryHashes(st)
	if herr != nil {
		return failMsg(stderr, 1, herr.Error())
	}
	if postHash != st.Validation.PostSHA256 || (st.Validation.CodeCommit != "" && codeCommit != "" && codeCommit != st.Validation.CodeCommit) {
		return failMsg(stderr, 1, fmt.Sprintf("entry changed since validation; re-run `challenge-guide validate --state %s` first", statePath))
	}
	st.Validation.PersonConfirmed = true
	if StageIndex(st.Stage) < StageIndex("submit") {
		st.Stage = "submit"
	}
	st.AddEvent(now, "person confirmed all person-only eligibility, originality, and terms checks; Stage 8 (submit) unlocked")
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 8/9 [submit] unlocked. Run `challenge-guide submit --state %s` for the person-only handoff.\n", statePath)
	return 0
}

func cmdSubmit(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, _, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	unlocked, reasons := SubmitGateStatus(st)
	if !unlocked {
		return failMsg(stderr, 1, "Submit is NOT offered:\n  - "+strings.Join(reasons, "\n  - "))
	}
	postPath := filepath.Join(st.EntryDir, "post.md")
	if f.jsonOut {
		return writeJSON(stdout, map[string]any{
			"agent_stops_here": true,
			"submit_offered":   true,
			"challenge_url":    rules.URL,
			"rules_urls":       rules.RulesURLs,
			"post_path":        postPath,
			"post_sha256":      st.Validation.PostSHA256,
			"code_commit":      st.Validation.CodeCommit,
			"time_left":        timeRemainingWords(rules, now),
			"after_publish":    fmt.Sprintf("challenge-guide record-submitted --url HTTPS_URL --state %s", statePath),
		})
	}
	fmt.Fprintf(stdout, "Stage 8/9 [submit] — STOP: person-only step for %s (%s)\n", rules.Name, timeRemainingWords(rules, now))
	fmt.Fprintln(stdout, "  The agent never signs in, accepts terms, votes, comments, or publishes.")
	fmt.Fprintf(stdout, "  1. Open %s in your own browser and sign in to your own account.\n", rules.URL)
	fmt.Fprintf(stdout, "  2. Paste your validated post (%s, sha256=%s) and upload any media.\n", postPath, shortHash(st.Validation.PostSHA256))
	if len(rules.RulesURLs) > 0 {
		fmt.Fprintf(stdout, "  3. Read and accept the official rules (%s) and complete any sponsor side form.\n", strings.Join(rules.RulesURLs, ", "))
	} else {
		fmt.Fprintln(stdout, "  3. Read and accept the challenge terms and complete any side form.")
	}
	fmt.Fprintln(stdout, "     (Optional: `challenge-guide launch founder-bootcamp takeover` can assist with field filling after you sign in, while uploads, consents, and final Submit remain yours.)")
	fmt.Fprintln(stdout, "  4. Click Publish yourself, then record the live URL:")
	fmt.Fprintf(stdout, "     challenge-guide record-submitted --url https://... --state %s\n", statePath)
	return 0
}

func cmdRecordSubmitted(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	unlocked, reasons := SubmitGateStatus(st)
	if !unlocked {
		return failMsg(stderr, 1, "cannot record submission while Submit gate is locked:\n  - "+strings.Join(reasons, "\n  - "))
	}
	if err := CheckPublicHTTPS(f.url); err != nil {
		return failMsg(stderr, 2, fmt.Sprintf("--url is required: %v", err))
	}
	st.Submitted = true
	st.Submission = SubmissionState{
		PublishedURL:  strings.TrimSpace(f.url),
		SideFormsDone: f.sideFormsDone,
		SubmittedAt:   now.UTC().Format(time.RFC3339),
	}
	st.Stage = "look back"
	st.AddEvent(now, fmt.Sprintf("person published entry at %s; pre-submit reminders stopped, winners reminder kept; advanced to stage 9 (look back)", st.Submission.PublishedURL))
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Stage 9/9 [look back] — recorded published entry %s.\nPre-deadline reminders stop; winners-day reminder (%s) stays active.\n", st.Submission.PublishedURL, valueOrNotFound(rules.WinnersOn))
	return 0
}

func cmdLookBack(f *parsedFlags, now time.Time, stdout, stderr io.Writer) int {
	statePath, st, extra, rules, err := loadContext(f)
	if err != nil {
		return failMsg(stderr, 2, err.Error())
	}
	if !st.Submitted {
		return failMsg(stderr, 2, fmt.Sprintf("entry is not recorded as submitted yet; after you publish, run `challenge-guide record-submitted --url HTTPS_URL --state %s` first", statePath))
	}
	lesson := CleanText(f.lesson)
	if lesson == "" && len(st.LookBack.Lessons) == 0 {
		return failMsg(stderr, 2, "pass `--lesson TEXT` recording at least one lesson from this challenge")
	}
	if lesson != "" {
		st.LookBack.Lessons = append(st.LookBack.Lessons, lesson)
	}
	if f.repair != "" {
		st.LookBack.GuideRepair = CleanText(f.repair)
	}
	if f.kbNote != "" {
		absKB, aerr := filepath.Abs(f.kbNote)
		if aerr == nil {
			f.kbNote = absKB
		}
		if err := os.MkdirAll(filepath.Dir(f.kbNote), 0o700); err != nil {
			return failMsg(stderr, 1, fmt.Sprintf("cannot create folder for --kb-note %q: %v", f.kbNote, err))
		}
		var kb strings.Builder
		kb.WriteString(fmt.Sprintf("# Look back: %s\n\n", rules.Name))
		kb.WriteString(fmt.Sprintf("- Published entry: %s\n", st.Submission.PublishedURL))
		kb.WriteString(fmt.Sprintf("- Winners announced: %s\n", valueOrNotFound(rules.WinnersOn)))
		for _, l := range st.LookBack.Lessons {
			kb.WriteString(fmt.Sprintf("- Lesson: %s\n", l))
		}
		if st.LookBack.GuideRepair != "" {
			kb.WriteString(fmt.Sprintf("- Guide repair: %s\n", st.LookBack.GuideRepair))
		}
		if err := os.WriteFile(f.kbNote, []byte(kb.String()), 0o600); err != nil {
			return failMsg(stderr, 1, fmt.Sprintf("cannot write --kb-note %q: %v", f.kbNote, err))
		}
		st.LookBack.KBNotePath = f.kbNote
	}
	st.LookBack.CompletedAt = now.UTC().Format(time.RFC3339)
	st.Completed = true
	st.AddEvent(now, "stage 9 (look back) completed")
	if err := SaveState(statePath, st, extra); err != nil {
		return failMsg(stderr, 1, err.Error())
	}
	if f.jsonOut {
		return writeJSON(stdout, st)
	}
	fmt.Fprintf(stdout, "Completed all 9 stages for %s (%d lesson(s) saved; winners on %s).\n", rules.Name, len(st.LookBack.Lessons), valueOrNotFound(rules.WinnersOn))
	return 0
}
