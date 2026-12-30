package challengeguide

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type ToolSpec struct {
	Name        string
	RelPath     string
	Runner      string // "bashsharp", "bashy", or "doc"
	Stages      []string
	Modes       []string
	Description string
	LimitNote   string
}

type ToolStatus struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Available   bool     `json:"available"`
	Runner      string   `json:"runner"`
	Stages      []string `json:"stages"`
	Modes       []string `json:"modes"`
	Description string   `json:"description"`
	LimitNote   string   `json:"limit_note,omitempty"`
	HowToRun    string   `json:"how_to_run"`
}

var siblingCatalog = []ToolSpec{
	{
		Name:        "challenge-finder",
		RelPath:     "challenge-finder/challenge-finder.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"rules"},
		Modes:       []string{"alone", "team"},
		Description: "Find open challenges and read dated rules facts from source pages.",
	},
	{
		Name:        "viewer",
		RelPath:     "desk/viewer/viewer.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"rules", "write"},
		Modes:       []string{"alone", "team"},
		Description: "Review saved rules pages or export read-only HTML/PDF reports.",
	},
	{
		Name:        "form",
		RelPath:     "desk/form/form.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"rules", "look back"},
		Modes:       []string{"alone", "team"},
		Description: "Collect structured eligibility or retrospective answers locally.",
	},
	{
		Name:        "brainstorm",
		RelPath:     "brainstorm/brainstorm.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"idea"},
		Modes:       []string{"team"},
		Description: "Private idea writing, simultaneous reveal, and 3-vote sessions on a LAN.",
		LimitNote:   "Browser voting suits a cooperating group, not a formal election; run `brainstorm backup` after each session.",
	},
	{
		Name:        "whiteboard",
		RelPath:     "whiteboard/whiteboard.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"idea", "plan"},
		Modes:       []string{"team"},
		Description: "Draw architecture and storyboards together on one shared board.",
		LimitNote:   "Known limit: whiteboard currently has no read-only mode, and requires `whiteboard install` before first use.",
	},
	{
		Name:        "team-space",
		RelPath:     "team-space/team-space.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"idea", "plan"},
		Modes:       []string{"team"},
		Description: "Form a group on one host and share collaboration app links with teammates.",
	},
	{
		Name:        "klatch",
		RelPath:     "klatch/README.md",
		Runner:      "doc",
		Stages:      []string{"idea", "plan"},
		Modes:       []string{"team"},
		Description: "Group chat room for team coordination alongside Meet or Matrix.",
		LimitNote:   "Known limit: Klatch needs its own provisioned server.",
	},
	{
		Name:        "board",
		RelPath:     "board/board.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"plan"},
		Modes:       []string{"team"},
		Description: "Track team tasks and who owns each deliverable.",
	},
	{
		Name:        "calendar",
		RelPath:     "calendar/calendar.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"plan"},
		Modes:       []string{"alone", "team"},
		Description: "Import `.ics` milestone dates into a self-hosted calendar.",
	},
	{
		Name:        "remind",
		RelPath:     "challenge-guide/remind.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"plan", "validate", "look back"},
		Modes:       []string{"alone", "team"},
		Description: "Check schedule engine and notify route, send due-date reminders, or write `.ics`.",
	},
	{
		Name:        "film",
		RelPath:     "film/film.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"demo"},
		Modes:       []string{"alone", "team"},
		Description: "Render animatic drafts from a storyboard, lock timing, and render final video.",
	},
	{
		Name:        "video",
		RelPath:     "video/video.sh",
		Runner:      "bashy",
		Stages:      []string{"demo"},
		Modes:       []string{"alone", "team"},
		Description: "Assemble a local narrated MP4 demo from storyboard cards and terminal footage.",
	},
	{
		Name:        "demo-queue",
		RelPath:     "demo-queue/demo-queue.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"demo"},
		Modes:       []string{"team"},
		Description: "Manage timed presentation turns; rehearse with two devices before meeting.",
	},
	{
		Name:        "founder-bootcamp",
		RelPath:     "founder-bootcamp/bootcamp.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"demo", "write", "submit"},
		Modes:       []string{"alone", "team"},
		Description: "Reuse `deck`, `demo`, `preflight` (PDF check), `check-site`, and live-browser `takeover` (person logs in and clicks Submit).",
	},
	{
		Name:        "notepad",
		RelPath:     "desk/notepad/notepad.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"write", "look back"},
		Modes:       []string{"alone", "team"},
		Description: "Draft and edit Markdown submission prose or retrospective notes together.",
	},
	{
		Name:        "validate",
		RelPath:     "challenge-guide/validate.bsh",
		Runner:      "bashsharp",
		Stages:      []string{"validate"},
		Modes:       []string{"alone", "team"},
		Description: "Check every scriptable rule in `rules.json` before `Submit` can unlock.",
	},
}

// ResolveDirs finds the challenge-guide folder and the parent examples root.
func ResolveDirs(guideDir string) (resolvedGuideDir string, examplesDir string) {
	if strings.TrimSpace(guideDir) == "" {
		if env := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_HOME")); env != "" {
			guideDir = env
		} else if wd, err := os.Getwd(); err == nil {
			guideDir = wd
		} else {
			guideDir = "."
		}
	}
	resolvedGuideDir, _ = filepath.Abs(guideDir)
	if envEx := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_EXAMPLES_DIR")); envEx != "" {
		examplesDir, _ = filepath.Abs(envEx)
		return resolvedGuideDir, examplesDir
	}
	examplesDir = filepath.Dir(resolvedGuideDir)
	return resolvedGuideDir, examplesDir
}

func resolveToolPath(spec ToolSpec, examplesDir, guideDir string) string {
	if spec.Name == "validate" {
		if v := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_VALIDATOR")); v != "" {
			return v
		}
		p := filepath.Join(guideDir, "validate.bsh")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if spec.Name == "remind" {
		if r := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_REMIND")); r != "" {
			return r
		}
		p := filepath.Join(guideDir, "remind.bsh")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(examplesDir, filepath.FromSlash(spec.RelPath))
}

func sliceContains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// CheckTools inspects which existing examples exist in place without copying any of them.
func CheckTools(examplesDir, guideDir, stageFilter, modeFilter string) []ToolStatus {
	var out []ToolStatus
	for _, spec := range siblingCatalog {
		if stageFilter != "" && !sliceContains(spec.Stages, stageFilter) {
			continue
		}
		if modeFilter != "" && !sliceContains(spec.Modes, modeFilter) {
			continue
		}
		full := resolveToolPath(spec, examplesDir, guideDir)
		info, err := os.Stat(full)
		avail := err == nil && !info.IsDir()
		how := fmt.Sprintf("challenge-guide launch %s --help", spec.Name)
		if spec.Runner == "doc" {
			how = fmt.Sprintf("read %s", full)
		}
		out = append(out, ToolStatus{
			Name:        spec.Name,
			Path:        full,
			Available:   avail,
			Runner:      spec.Runner,
			Stages:      spec.Stages,
			Modes:       spec.Modes,
			Description: spec.Description,
			LimitNote:   spec.LimitNote,
			HowToRun:    how,
		})
	}
	return out
}

func BashyBin() string {
	if b := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_BASHY_BIN")); b != "" {
		return b
	}
	if b := strings.TrimSpace(os.Getenv("BASHY_BIN")); b != "" {
		return b
	}
	return "bashy"
}

// LaunchTool runs an existing sibling example directly in place via bashy, never copying it.
func LaunchTool(examplesDir, guideDir, name string, args []string, extraEnv []string, stdout, stderr io.Writer) error {
	name = strings.TrimSpace(name)
	var chosen *ToolSpec
	for i := range siblingCatalog {
		if siblingCatalog[i].Name == name {
			chosen = &siblingCatalog[i]
			break
		}
	}
	if chosen == nil {
		var known []string
		for _, s := range siblingCatalog {
			known = append(known, s.Name)
		}
		return fmt.Errorf("unknown example tool %q; choose one of: %s (run `challenge-guide tools`)", name, strings.Join(known, ", "))
	}
	full := resolveToolPath(*chosen, examplesDir, guideDir)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return fmt.Errorf("example %q is not present at %q; check out dhnt/examples or set CHALLENGE_GUIDE_EXAMPLES_DIR=/path/to/examples", name, full)
	}
	if chosen.Runner == "doc" {
		fmt.Fprintf(stdout, "%s: see setup guide at %s (%s)\n", chosen.Name, full, chosen.LimitNote)
		return nil
	}
	bin := BashyBin()
	var cmdArgs []string
	if chosen.Runner == "bashsharp" {
		cmdArgs = append([]string{"--bashsharp", full}, args...)
	} else {
		cmdArgs = append([]string{full}, args...)
	}
	cmd := exec.Command(bin, cmdArgs...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("example %q exited with error (%v); inspect `%s %s --help`", name, err, bin, strings.Join(cmdArgs[:minInt(len(cmdArgs), 2)], " "))
	}
	return nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
