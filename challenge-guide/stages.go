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

// InspectGitRepo returns (earliestCommitRFC3339, headCommitHash, isGitRepo, error).
func InspectGitRepo(dir string) (string, string, bool, error) {
	if strings.TrimSpace(dir) == "" {
		return "", "", false, nil
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return "", "", false, nil
	}
	gitBin := gitBinary()
	if gitBin == "" {
		return "", "", true, nil
	}
	headCmd := exec.Command(gitBin, "-C", dir, "rev-parse", "HEAD")
	headOut, err := headCmd.Output()
	if err != nil {
		return "", "", true, fmt.Errorf("git repository %q has no commits yet; make the initial commit inside the entry period first", dir)
	}
	head := strings.TrimSpace(string(headOut))

	firstCmd := exec.Command(gitBin, "-C", dir, "log", "--reverse", "--format=%cI")
	firstOut, err := firstCmd.Output()
	if err != nil {
		return "", head, true, fmt.Errorf("cannot read commit dates in %q: %w", dir, err)
	}
	lines := strings.Split(strings.TrimSpace(string(firstOut)), "\n")
	earliest := ""
	if len(lines) > 0 {
		earliest = strings.TrimSpace(lines[0])
	}
	return earliest, head, true, nil
}

var (
	reHomePath = regexp.MustCompile(`(?:/Users/[A-Za-z0-9._-]+|/home/[A-Za-z0-9._-]+|[A-Za-z]:\\Users\\[A-Za-z0-9._-]+)`)
	reEmail    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@([A-Za-z0-9.\-]+\.[A-Za-z]{2,})`)
	reToken    = regexp.MustCompile(`(?:ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9_\-]{20,}|AKIA[0-9A-Z]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)
	reSecretKV = regexp.MustCompile(`(?i)\b(?:secret|token|password|api[_-]?key)\b\s*[:=]\s*["']?([A-Za-z0-9/+_\-=]{16,})`)
)

func isSecretFileName(base string) bool {
	low := strings.ToLower(base)
	switch {
	case low == ".env" || strings.HasPrefix(low, ".env."):
		return low != ".env.example" && low != ".env.sample"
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
			return nil // skip binary files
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
	title := CleanText(titleOverride)
	if title == "" && idea != nil {
		title = idea.Title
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
			demoLine = fmt.Sprintf("Recorded demo file prepared locally (`%s`); upload and paste the public video link before running `validate --online`.", base)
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

// TallyRound computes vote totals across candidates in round and either selects a unique winner or returns the tied top candidates.
func TallyRound(r *VoteRound) (winner string, tied []string) {
	tally := make(map[string]int, len(r.Candidates))
	for _, c := range r.Candidates {
		tally[c] = 0
	}
	for _, picks := range r.Votes {
		seen := map[string]bool{}
		for _, id := range picks {
			if !seen[id] {
				if _, ok := tally[id]; ok {
					tally[id]++
				}
				seen[id] = true
			}
		}
	}
	r.Tally = tally
	maxVotes := -1
	for _, c := range r.Candidates {
		if tally[c] > maxVotes {
			maxVotes = tally[c]
		}
	}
	if maxVotes <= 0 {
		return "", append([]string(nil), r.Candidates...)
	}
	for _, c := range r.Candidates {
		if tally[c] == maxVotes {
			tied = append(tied, c)
		}
	}
	sort.Strings(tied)
	if len(tied) == 1 {
		r.WinnerID = tied[0]
		r.Tied = nil
		return tied[0], nil
	}
	r.WinnerID = ""
	r.Tied = tied
	return "", tied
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
	codeDir := filepath.Join(st.EntryDir, "code")
	if _, serr := os.Stat(codeDir); serr != nil && st.Build.RepoDir != "" {
		codeDir = st.Build.RepoDir
	}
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

// SubmitGateStatus evaluates whether Stage 8 (Submit) is unlocked right now.
// It returns (unlocked, reasonsWhyLocked).
func SubmitGateStatus(st *StateDoc) (bool, []string) {
	var reasons []string
	if !st.Validation.Passed {
		reasons = append(reasons, "validator has not passed (`challenge-guide validate` must exit 0 with zero `missing` checks)")
	} else {
		postHash, codeCommit, err := CurrentEntryHashes(st)
		if err != nil {
			reasons = append(reasons, err.Error())
		} else {
			if st.Validation.PostSHA256 == "" || postHash != st.Validation.PostSHA256 {
				reasons = append(reasons, "post.md changed after validation (`out of date`); re-run `challenge-guide validate`")
			}
			if st.Validation.CodeCommit != "" && codeCommit != "" && codeCommit != st.Validation.CodeCommit {
				reasons = append(reasons, "repository commit changed after validation (`out of date`); re-run `challenge-guide validate`")
			}
		}
	}
	if !st.Validation.PersonConfirmed {
		reasons = append(reasons, "person-only checks (`you must check`: age, team rule, own work inside entry window, and accepting official rules) are not yet confirmed; run `challenge-guide confirm-person` after reviewing them")
	}
	return len(reasons) == 0, reasons
}
