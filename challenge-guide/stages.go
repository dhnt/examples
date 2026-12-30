package challengeguide

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// FileSHA256 returns the lowercase hex SHA-256 digest of path.
func FileSHA256(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func gitBinary() string {
	if g := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_GIT_BIN")); g != "" {
		return g
	}
	if _, err := exec.LookPath("/usr/bin/git"); err == nil {
		return "/usr/bin/git"
	}
	if p, err := exec.LookPath("git"); err == nil {
		return p
	}
	return ""
}

func resolveRepoDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}

// InspectGitRepo returns (earliestCommitRFC3339, headCommitHash, isGitRepo, error).
func InspectGitRepo(dir string) (string, string, bool, error) {
	resolved := resolveRepoDir(dir)
	if resolved == "" {
		return "", "", false, nil
	}
	if _, err := os.Stat(filepath.Join(resolved, ".git")); err != nil {
		return "", "", false, nil
	}
	gitBin := gitBinary()
	if gitBin == "" {
		return "", "", true, nil
	}
	headCmd := exec.Command(gitBin, "-C", resolved, "rev-parse", "HEAD")
	headOut, err := headCmd.Output()
	if err != nil {
		return "", "", true, fmt.Errorf("git repository %q has no commits yet; make the initial commit inside the entry period first", resolved)
	}
	head := strings.TrimSpace(string(headOut))

	firstCmd := exec.Command(gitBin, "-C", resolved, "log", "--reverse", "--format=%cI")
	firstOut, err := firstCmd.Output()
	if err != nil {
		return "", head, true, fmt.Errorf("cannot read commit dates in %q: %w", resolved, err)
	}
	lines := strings.Split(strings.TrimSpace(string(firstOut)), "\n")
	earliest := ""
	if len(lines) > 0 {
		earliest = strings.TrimSpace(lines[0])
	}
	return earliest, head, true, nil
}

// IsGitRepoDirty checks `git status --porcelain` on dir (following symlinks).
func IsGitRepoDirty(dir string) (isGit bool, dirty bool, err error) {
	resolved := resolveRepoDir(dir)
	if resolved == "" {
		return false, false, nil
	}
	if _, serr := os.Stat(filepath.Join(resolved, ".git")); serr != nil {
		return false, false, nil
	}
	gitBin := gitBinary()
	if gitBin == "" {
		return true, false, nil
	}
	out, gerr := exec.Command(gitBin, "-C", resolved, "status", "--porcelain").Output()
	if gerr != nil {
		return true, true, fmt.Errorf("cannot inspect git status in %q: %w", resolved, gerr)
	}
	return true, strings.TrimSpace(string(out)) != "", nil
}

var (
	reHomePath = regexp.MustCompile(`(?:/Users/[A-Za-z0-9._-]+|/home/[A-Za-z0-9._-]+|[A-Za-z]:\\Users\\[A-Za-z0-9._-]+)`)
	reEmail    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@([A-Za-z0-9.\-]+\.[A-Za-z]{2,})`)
	reToken    = regexp.MustCompile(`(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9_\-]{20,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_\-]{35}|xox[baprs]-[A-Za-z0-9\-]{10,}|eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)
	reSecretKV = regexp.MustCompile(`(?i)\b(?:secret|token|password|passwd|api[_ -]?key|access[_ -]?key)\b\s*[:=]\s*["']?([A-Za-z0-9/+_\-=]{16,})`)
)

func isSecretFileName(base string) bool {
	low := strings.ToLower(base)
	switch {
	case low == ".env" || strings.HasPrefix(low, ".env."):
		return low != ".env.example" && low != ".env.sample" && low != ".env.template"
	case low == ".netrc" || strings.HasPrefix(low, "id_rsa") || strings.HasPrefix(low, "id_ed25519"):
		return !strings.HasSuffix(low, ".pub")
	case strings.HasSuffix(low, ".pem") || strings.HasSuffix(low, ".key") || strings.HasSuffix(low, ".p12"):
		return true
	default:
		return false
	}
}

func isPlaceholderValue(v string) bool {
	low := strings.ToLower(v)
	for _, p := range []string{"your", "example", "xxxx", "placeholder", "changeme", "dummy", "redacted", "test"} {
		if strings.Contains(low, p) {
			return true
		}
	}
	return false
}

// ScanPrivateFindings checks a directory or file for secret files, tokens, home paths, and non-example emails.
// Findings report relative file, line, and kind — never the secret value itself.
func ScanPrivateFindings(root string) ([]string, error) {
	var findings []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := d.Name()
		if d.IsDir() {
			switch name {
			case ".git", "node_modules", "vendor", "build", ".cache":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = name
		}
		rel = filepath.ToSlash(rel)
		if isSecretFileName(name) {
			findings = append(findings, fmt.Sprintf("%s:1: secret file (%s)", rel, name))
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 2*1024*1024 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		lines := strings.Split(string(data), "\n")
		for idx, line := range lines {
			lineNo := idx + 1
			if reToken.MatchString(line) {
				findings = append(findings, fmt.Sprintf("%s:%d: secret key or token", rel, lineNo))
			} else if m := reSecretKV.FindStringSubmatch(line); len(m) == 2 && !isPlaceholderValue(m[1]) {
				findings = append(findings, fmt.Sprintf("%s:%d: secret assignment", rel, lineNo))
			}
			if hm := reHomePath.FindString(line); hm != "" {
				low := strings.ToLower(hm)
				if !strings.HasPrefix(low, "/home/runner") && !strings.HasPrefix(low, "/home/app") {
					findings = append(findings, fmt.Sprintf("%s:%d: home directory path", rel, lineNo))
				}
			}
			for _, em := range reEmail.FindAllStringSubmatch(line, -1) {
				dom := strings.ToLower(em[1])
				if dom == "example.com" || dom == "example.org" || dom == "example.net" || strings.HasSuffix(dom, ".invalid") || dom == "invalid" {
					continue
				}
				findings = append(findings, fmt.Sprintf("%s:%d: e-mail address", rel, lineNo))
			}
			if len(findings) >= 10 {
				return nil
			}
		}
		return nil
	})
	return findings, err
}

// ScanEntryPrivateFindings scans entryDir (including post.md) and also scans entry/code
// when entry/code is a symlink or when repoDir is separate.
func ScanEntryPrivateFindings(entryDir, repoDir string) ([]string, error) {
	findings, err := ScanPrivateFindings(entryDir)
	if err != nil {
		return findings, err
	}
	codePath := filepath.Join(entryDir, "code")
	extraCodeDir := ""
	if fi, lerr := os.Lstat(codePath); lerr == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			extraCodeDir = resolveRepoDir(codePath)
		}
	} else if strings.TrimSpace(repoDir) != "" {
		extraCodeDir = resolveRepoDir(repoDir)
	}
	if extraCodeDir != "" {
		if info, serr := os.Stat(extraCodeDir); serr == nil && info.IsDir() {
			sub, subErr := ScanPrivateFindings(extraCodeDir)
			if subErr != nil {
				return findings, subErr
			}
			for _, f := range sub {
				findings = append(findings, "code/"+f)
			}
		}
	}
	return findings, nil
}

// ComputeEntryTreeSHA256 computes a deterministic SHA-256 over all files in entryDir and code/repoDir.
func ComputeEntryTreeSHA256(entryDir, repoDir string) (string, error) {
	type item struct {
		rel string
		sum string
	}
	var items []item
	collect := func(root, prefix string) error {
		return filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				switch d.Name() {
				case ".git", "node_modules", "vendor", "build", ".cache":
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				rel = d.Name()
			}
			sum, err := FileSHA256(path)
			if err != nil {
				return err
			}
			items = append(items, item{rel: prefix + filepath.ToSlash(rel), sum: sum})
			return nil
		})
	}
	if err := collect(entryDir, ""); err != nil {
		return "", err
	}
	codePath := filepath.Join(entryDir, "code")
	extraCodeDir := ""
	if fi, lerr := os.Lstat(codePath); lerr == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			extraCodeDir = resolveRepoDir(codePath)
		}
	} else if strings.TrimSpace(repoDir) != "" {
		extraCodeDir = resolveRepoDir(repoDir)
	}
	if extraCodeDir != "" {
		if info, serr := os.Stat(extraCodeDir); serr == nil && info.IsDir() {
			if err := collect(extraCodeDir, "code/"); err != nil {
				return "", err
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].rel < items[j].rel })
	h := sha256.New()
	for _, it := range items {
		h.Write([]byte(it.rel + "=" + it.sum + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var (
	rePostHeading = regexp.MustCompile(`^(#{2,6})\s+(.*?)\s*#*\s*$`)
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?(-->|\z)`)
	rePostImage   = regexp.MustCompile(`!\[[^\]]*\]\([^)]+\)|<img\b`)
)

func foldHeading(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CheckRequiredPostSections verifies that post.md contains every required `##` heading
// for the chosen prompt with non-empty non-comment content, and no leftover HTML comments.
func CheckRequiredPostSections(rules *RulesDoc, promptID string, postPath string) ([]string, error) {
	raw, err := os.ReadFile(postPath)
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	body := text
	frontPrompt := ""
	if strings.HasPrefix(text, "---\n") {
		rest := text[4:]
		if end := strings.Index(rest, "\n---"); end >= 0 {
			for _, fl := range strings.Split(rest[:end], "\n") {
				k, v, ok := strings.Cut(fl, ":")
				if ok && strings.TrimSpace(k) == "prompt" {
					frontPrompt = strings.Trim(strings.TrimSpace(v), `"'`)
				}
			}
			body = strings.TrimSpace(rest[end+4:])
		}
	}
	pid := strings.TrimSpace(promptID)
	if pid == "" {
		pid = frontPrompt
	}
	prompt, ok := rules.FindPrompt(pid)
	if !ok && len(rules.Prompts) == 1 {
		prompt = &rules.Prompts[0]
		ok = true
	}
	if !ok {
		return []string{"post.md does not name a valid prompt from rules.json"}, nil
	}

	type sec struct {
		name string
		body string
	}
	var secs []sec
	cur := sec{}
	fenced := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
		}
		if m := rePostHeading.FindStringSubmatch(line); m != nil && !fenced {
			secs = append(secs, cur)
			cur = sec{name: m[2]}
			continue
		}
		cur.body += line + "\n"
	}
	secs = append(secs, cur)

	findSec := func(want string) *sec {
		fw := foldHeading(want)
		for i := range secs {
			if foldHeading(secs[i].name) == fw {
				return &secs[i]
			}
		}
		return nil
	}
	hasBody := func(s string) bool {
		clean := reHTMLComment.ReplaceAllString(s, "")
		return rePostImage.MatchString(clean) || strings.TrimSpace(clean) != ""
	}

	var problems []string
	for _, req := range prompt.RequiredSections {
		s := findSec(req)
		if s == nil {
			problems = append(problems, "add ## "+req)
		} else if !hasBody(s.body) {
			problems = append(problems, "write under ## "+req)
		}
	}
	for _, opt := range prompt.OptionalSections {
		if s := findSec(opt); s != nil && !hasBody(s.body) {
			problems = append(problems, "write under ## "+opt+" or remove it")
		}
	}
	if strings.Contains(body, "<!--") {
		problems = append(problems, "remove HTML template comment from post.md")
	}
	return problems, nil
}

// ExtractValidatorRuleName parses the check name after "ok", "missing", or "you must check".
func ExtractValidatorRuleName(afterPrefix string) string {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(afterPrefix), ":"))
	if head, _, ok := strings.Cut(s, ":"); ok {
		if sep := strings.Index(head, " — "); sep >= 0 {
			head = head[:sep]
		}
		return strings.ToLower(strings.TrimSpace(head))
	}
	if head, _, ok := strings.Cut(s, " — "); ok {
		return strings.ToLower(strings.TrimSpace(head))
	}
	return strings.ToLower(s)
}

type BrainstormCardView struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Name string `json:"name"`
	Vote any    `json:"votes"`
}

func CardVoteCount(v any) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case int:
		return val
	case map[string]any:
		n := 0
		for _, ok := range val {
			if b, isBool := ok.(bool); isBool && b {
				n++
			}
		}
		return n
	default:
		return 0
	}
}

func SplitBrainstormIdeaText(raw string) (title, summary string) {
	clean := CleanText(raw)
	summary = clean
	for _, sep := range []string{" — ", " - ", ": "} {
		if head, _, ok := strings.Cut(clean, sep); ok && strings.TrimSpace(head) != "" {
			title = StripMarkupChars(head)
			break
		}
	}
	if title == "" {
		title = StripMarkupChars(clean)
		if len(title) > 72 {
			title = strings.TrimSpace(title[:72])
		}
	}
	if title == "" {
		title = "Team Brainstorm Choice"
	}
	return title, summary
}

// MissingValidatorContractChecks verifies that every check name listed in the validator
// contract ran and produced an `ok` line (or `you must check` where the contract specifies person review).
func MissingValidatorContractChecks(rules *RulesDoc, promptID string, okNames, checkNames, missingNames map[string]bool) []string {
	prompt, ok := rules.FindPrompt(promptID)
	if !ok && len(rules.Prompts) == 1 {
		prompt = &rules.Prompts[0]
	}

	var missing []string
	requireOK := func(name string) {
		if missingNames[name] || okNames[name] {
			return
		}
		missing = append(missing, fmt.Sprintf("missing %s: validator did not report ok for check %q", name, name))
	}
	requireOKOrCheck := func(name string) {
		if missingNames[name] || okNames[name] || checkNames[name] {
			return
		}
		missing = append(missing, fmt.Sprintf("missing %s: validator did not report check %q", name, name))
	}

	if rules.Ends != "" && rules.Ends != "not found" {
		requireOK("date")
	} else {
		requireOKOrCheck("date")
	}
	requireOK("prompt")
	requireOK("tags")
	requireOK("sections")
	requireOK("template")
	requireOK("one entry per prompt")
	requireOKOrCheck("links")
	if prompt != nil {
		if sliceContains(prompt.Needs, "public_code") {
			requireOK("code")
		}
		if sliceContains(prompt.Needs, "demo") {
			requireOK("demo")
		}
	}
	if rules.CreditPriorWork {
		requireOK("prior work")
	}
	lang := strings.ToLower(strings.TrimSpace(rules.Language))
	if lang == "en" || lang == "english" {
		requireOK("language")
	} else if lang != "" && lang != "not found" {
		requireOKOrCheck("language")
	}
	requireOK("private")
	requireOK("images")
	if rules.AIAllowed == "yes" {
		requireOK("ai")
	} else {
		requireOKOrCheck("ai")
	}
	requireOKOrCheck("age")
	if rules.Team == "yes" {
		requireOK("team")
	} else {
		requireOKOrCheck("team")
	}
	requireOKOrCheck("own work")
	requireOKOrCheck("terms")
	return missing
}

// CheckPublicHTTPS validates a public https:// URL (not localhost or loopback/LAN).
func CheckPublicHTTPS(raw string) error {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("URL %q must start with https:// and include a public host", raw)
	}
	if u.User != nil {
		return fmt.Errorf("URL %q must not contain user credentials", raw)
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || host == "localhost" || strings.HasPrefix(host, "127.") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home") {
		return fmt.Errorf("URL %q points to a local address that judges cannot open; provide a public https:// link", raw)
	}
	return nil
}

// RenderICS writes an RFC 5545 calendar fallback for ready_on, ends-3d, ends-1d, and winners_on.
func RenderICS(rules *RulesDoc, st *StateDoc, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	type ev struct {
		id      string
		summary string
		when    time.Time
		desc    string
	}
	var events []ev
	if st.ReadyOn != "" {
		if d, err := time.ParseInLocation("2006-01-02", st.ReadyOn, loc); err == nil {
			at := time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, loc)
			events = append(events, ev{
				id:      "ready",
				summary: fmt.Sprintf("%s: own ready date", rules.Name),
				when:    at,
				desc:    fmt.Sprintf("Target ready date for %s (%s). Next step: run validate before submitting.", rules.Name, rules.URL),
			})
		}
	}
	if ends, err := time.Parse(time.RFC3339, rules.Ends); err == nil && !st.Submitted {
		events = append(events,
			ev{
				id:      "ends-3d",
				summary: fmt.Sprintf("%s: 3 days before deadline", rules.Name),
				when:    ends.Add(-72 * time.Hour),
				desc:    fmt.Sprintf("3 days until %s closes (%s). Run challenge-guide validate.", rules.Name, rules.URL),
			},
			ev{
				id:      "ends-1d",
				summary: fmt.Sprintf("%s: 1 day before deadline", rules.Name),
				when:    ends.Add(-24 * time.Hour),
				desc:    fmt.Sprintf("24 hours until %s closes (%s). Sign in and submit your validated entry.", rules.Name, rules.URL),
			},
		)
	}
	if rules.WinnersOn != "" && rules.WinnersOn != "not found" {
		if d, err := time.ParseInLocation("2006-01-02", rules.WinnersOn, loc); err == nil {
			at := time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, loc)
			events = append(events, ev{
				id:      "winners",
				summary: fmt.Sprintf("%s: winners announced", rules.Name),
				when:    at,
				desc:    fmt.Sprintf("Check results for %s (%s) and record your look-back note.", rules.Name, rules.URL),
			})
		} else if t, err := time.Parse(time.RFC3339, rules.WinnersOn); err == nil {
			events = append(events, ev{
				id:      "winners",
				summary: fmt.Sprintf("%s: winners announced", rules.Name),
				when:    t,
				desc:    fmt.Sprintf("Check results for %s (%s) and record your look-back note.", rules.Name, rules.URL),
			})
		}
	}
	esc := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, "\n", `\n`, "\r", "")
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//dhnt//challenge-guide//EN\r\nCALSCALE:GREGORIAN\r\n")
	stamp := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC).Format("20060102T150405Z")
	for _, e := range events {
		startUTC := e.when.UTC().Format("20060102T150405Z")
		endUTC := e.when.UTC().Add(30 * time.Minute).Format("20060102T150405Z")
		uid := fmt.Sprintf("%s-%s@challenge-guide.dhnt", SlugifyID(st.ChallengeID), e.id)
		b.WriteString("BEGIN:VEVENT\r\n")
		b.WriteString("UID:" + esc.Replace(uid) + "\r\n")
		b.WriteString("DTSTAMP:" + stamp + "\r\n")
		b.WriteString("DTSTART:" + startUTC + "\r\n")
		b.WriteString("DTEND:" + endUTC + "\r\n")
		b.WriteString("SUMMARY:" + esc.Replace(e.summary) + "\r\n")
		b.WriteString("DESCRIPTION:" + esc.Replace(e.desc) + "\r\n")
		b.WriteString("BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:PT0S\r\nDESCRIPTION:" + esc.Replace(e.summary) + "\r\nEND:VALARM\r\n")
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

// ScaffoldPost generates entry/post.md from rules.json and state.json with no HTML comments.
func ScaffoldPost(rules *RulesDoc, st *StateDoc, titleOverride, aiNote string) (string, error) {
	prompt, ok := rules.FindPrompt(st.PromptID)
	if !ok {
		return "", fmt.Errorf("prompt %q not found in rules.json; select a valid prompt in stage 2 (idea) first", st.PromptID)
	}
	var idea *IdeaItem
	for i := range st.Ideas {
		if st.Ideas[i].ID == st.ChosenIdeaID {
			idea = &st.Ideas[i]
			break
		}
	}
	title := StripMarkupChars(titleOverride)
	if title == "" && idea != nil {
		title = StripMarkupChars(idea.Title)
	}
	if title == "" {
		title = fmt.Sprintf("%s — %s", rules.Name, prompt.Title)
	}
	tags := prompt.Tags
	if len(tags) == 0 {
		tags = []string{"challenge"}
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(fmt.Sprintf("title: %q\n", title))
	b.WriteString("published: false\n")
	b.WriteString(fmt.Sprintf("prompt: %s\n", prompt.ID))
	b.WriteString(fmt.Sprintf("tags: %s\n", strings.Join(tags, ", ")))
	b.WriteString("---\n\n")
	b.WriteString(fmt.Sprintf("*This is a submission for the [%s: %s](%s)*\n\n", rules.Name, prompt.Title, rules.URL))

	summary := "Describe what you built and the problem it solves in your own words."
	if idea != nil && idea.Summary != "" {
		summary = idea.Summary
	}
	demoLine := "Add your live https:// demo link, public video link, or screenshot (`![Demo screenshot](demo.png)`)."
	if st.Demo.URL != "" {
		demoLine = fmt.Sprintf("Live demo / video: [Open the demo](%s)", st.Demo.URL)
	} else if st.Demo.File != "" {
		base := filepath.Base(st.Demo.File)
		ext := strings.ToLower(filepath.Ext(base))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" || ext == ".gif" {
			demoLine = fmt.Sprintf("![Screenshot showing %s in action](%s)", title, base)
		} else {
			demoLine = fmt.Sprintf("Recorded demo file prepared locally (`%s`); upload and paste the public video link before running `challenge-guide validate`.", base)
		}
	}
	codeLine := "Public repository: https://github.com/example-org/example-repo"
	if st.Build.RepoURL != "" {
		codeLine = fmt.Sprintf("Public repository: [%s](%s)", st.Build.RepoURL, st.Build.RepoURL)
	}
	priorLine := "Prior work: none."
	if len(st.Build.PriorWork) > 0 {
		priorLine = "Prior work: " + strings.Join(st.Build.PriorWork, "; ") + "."
	}
	aiText := CleanText(aiNote)
	if aiText == "" {
		if rules.AIAllowed == "no" {
			aiText = "Created without AI code generation tools, in accordance with the challenge rules."
		} else {
			aiText = "AI assistance disclosure: AI coding tools assisted with development and testing; all architecture decisions, review, and final prose are the entrant's own."
		}
	}

	if len(prompt.RequiredSections) == 0 {
		b.WriteString(summary + "\n\n")
		if rules.CreditPriorWork {
			b.WriteString(priorLine + "\n\n")
		}
		b.WriteString(aiText + "\n")
		return b.String(), nil
	}

	wrotePrior := false
	for _, sec := range prompt.RequiredSections {
		b.WriteString("## " + sec + "\n\n")
		low := strings.ToLower(sec)
		switch {
		case strings.Contains(low, "what i built"):
			b.WriteString(summary + "\n\n")
		case strings.Contains(low, "demo"):
			b.WriteString(demoLine + "\n\n")
		case strings.Contains(low, "code"):
			b.WriteString(codeLine + "\n\n")
		case strings.Contains(low, "how i built"):
			b.WriteString("Built and verified from a clean fresh-clone checkout during the official entry window.\n\n")
			if st.PrizeCategory != "" {
				b.WriteString(fmt.Sprintf("Prize category focus: %s.\n\n", st.PrizeCategory))
			}
			b.WriteString(priorLine + "\n\n")
			b.WriteString(aiText + "\n\n")
			wrotePrior = true
		default:
			b.WriteString("Fill in this required section in your own words.\n\n")
		}
	}
	if st.PrizeCategory != "" {
		for _, opt := range prompt.OptionalSections {
			if strings.Contains(strings.ToLower(opt), "prize") {
				b.WriteString("## " + opt + "\n\n")
				b.WriteString(st.PrizeCategory + "\n\n")
			}
		}
	}
	if rules.CreditPriorWork && !wrotePrior {
		b.WriteString("## Credits and Prior Work\n\n")
		b.WriteString(priorLine + "\n\n")
		b.WriteString(aiText + "\n")
	}
	return b.String(), nil
}

func entryCodeDir(st *StateDoc) string {
	if st.EntryDir != "" {
		codeDir := filepath.Join(st.EntryDir, "code")
		if _, serr := os.Lstat(codeDir); serr == nil {
			return codeDir
		}
	}
	return st.Build.RepoDir
}

// CurrentEntryHashes computes the live post.md SHA-256 and code git HEAD commit for version-bound validation checks.
func CurrentEntryHashes(st *StateDoc) (postHash string, codeCommit string, err error) {
	if st.EntryDir == "" {
		return "", "", errors.New("entry folder is not set; run `challenge-guide write init --entry-dir DIR` first")
	}
	postPath := filepath.Join(st.EntryDir, "post.md")
	postHash, err = FileSHA256(postPath)
	if err != nil {
		return "", "", fmt.Errorf("cannot read %q (%v); run `challenge-guide write init --entry-dir %s`", postPath, err, st.EntryDir)
	}
	codeDir := entryCodeDir(st)
	if _, head, isGit, gerr := InspectGitRepo(codeDir); isGit {
		if gerr != nil {
			return postHash, "", gerr
		}
		codeCommit = head
	} else {
		codeCommit = st.Build.CodeCommit
	}
	return postHash, codeCommit, nil
}

// ValidationStaleReasons returns every reason the recorded validation is out of date against disk/git state.
func ValidationStaleReasons(st *StateDoc) []string {
	var reasons []string
	postHash, codeCommit, err := CurrentEntryHashes(st)
	if err != nil {
		return []string{err.Error()}
	}
	if st.Validation.PostSHA256 == "" || postHash != st.Validation.PostSHA256 {
		reasons = append(reasons, "post.md changed after validation (`out of date`); re-run `challenge-guide validate`")
	}
	if st.Validation.CodeCommit != "" && codeCommit != "" && codeCommit != st.Validation.CodeCommit {
		reasons = append(reasons, "repository commit changed after validation (`out of date`); re-run `challenge-guide validate`")
	}
	codeDir := entryCodeDir(st)
	if isGit, dirty, derr := IsGitRepoDirty(codeDir); isGit && (derr != nil || dirty) {
		reasons = append(reasons, "repository working tree has uncommitted changes (`git status --porcelain`, `out of date`); clean or commit them and re-run `challenge-guide validate`")
	}
	if st.Validation.EntryTreeSHA256 != "" {
		if treeHash, terr := ComputeEntryTreeSHA256(st.EntryDir, st.Build.RepoDir); terr == nil && treeHash != st.Validation.EntryTreeSHA256 {
			reasons = append(reasons, "entry folder changed after validation (`out of date`); re-run `challenge-guide validate`")
		}
	}
	return reasons
}

// SubmitGateStatus evaluates whether Stage 8 (Submit) is unlocked right now.
func SubmitGateStatus(st *StateDoc) (bool, []string) {
	var reasons []string
	if !st.Validation.Passed {
		reasons = append(reasons, "validator has not passed (`challenge-guide validate` must exit 0 with zero `missing` checks)")
	} else {
		reasons = append(reasons, ValidationStaleReasons(st)...)
	}
	if !st.Validation.PersonConfirmed {
		reasons = append(reasons, "person-only checks (`you must check`: age, team rule, own work inside entry window, and accepting official rules) are not yet confirmed; run `challenge-guide confirm-person` on a TTY after reviewing them")
	}
	return len(reasons) == 0, reasons
}
