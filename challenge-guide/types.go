package challengeguide

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	RulesSchema = "challenge-rules-1"
	StateSchema = "challenge-guide-state-1"

	forbiddenRuleTitleChars   = "[]()<>!`*"
	forbiddenRuleSectionChars = "[]()<>!`*#"
)

var (
	reValidPromptID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	reValidTag      = regexp.MustCompile(`^[a-z0-9]+$`)
)

// Stages lists the nine fixed stages of stages.md in execution order.
var Stages = []string{
	"rules",
	"idea",
	"plan",
	"build",
	"demo",
	"write",
	"validate",
	"submit",
	"look back",
}

// StageIndex returns the 0-based index of a canonical stage, or -1.
func StageIndex(stage string) int {
	for i, s := range Stages {
		if s == stage {
			return i
		}
	}
	return -1
}

// NormalizeStage maps canonical names, common aliases, and 1..9 numbers to a canonical stage name.
func NormalizeStage(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "1", "rules":
		return "rules", true
	case "2", "idea", "ideas":
		return "idea", true
	case "3", "plan":
		return "plan", true
	case "4", "build":
		return "build", true
	case "5", "demo", "show":
		return "demo", true
	case "6", "write", "writing":
		return "write", true
	case "7", "validate", "check":
		return "validate", true
	case "8", "submit":
		return "submit", true
	case "9", "look back", "look-back", "look_back", "after":
		return "look back", true
	default:
		return "", false
	}
}

// FlexString accepts either a JSON string or number and stores its cleaned text.
type FlexString string

func (f *FlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexString(CleanText(s))
		return nil
	}
	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&num); err == nil {
		*f = FlexString(CleanText(num.String()))
		return nil
	}
	return fmt.Errorf("expected string or number, got %s", string(b))
}

type PromptSpec struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	EntriesMax       int      `json:"entries_max"`
	Tags             []string `json:"tags"`
	RequiredSections []string `json:"required_sections"`
	OptionalSections []string `json:"optional_sections"`
	Needs            []string `json:"needs"`
	Judging          []string `json:"judging"`
}

type PrizeSpec struct {
	What     string     `json:"what"`
	Amount   FlexString `json:"amount"`
	Currency string     `json:"currency"`
	Count    int        `json:"count"`
}

type RulesDoc struct {
	Schema          string       `json:"schema"`
	Name            string       `json:"name"`
	Site            string       `json:"site"`
	URL             string       `json:"url"`
	RulesURLs       []string     `json:"rules_urls"`
	ReadOn          string       `json:"read_on"`
	Starts          string       `json:"starts"`
	Ends            string       `json:"ends"`
	WinnersOn       string       `json:"winners_on"`
	Team            string       `json:"team"`
	MinAge          FlexString   `json:"min_age"`
	AIAllowed       string       `json:"ai_allowed"`
	Language        string       `json:"language"`
	Prompts         []PromptSpec `json:"prompts"`
	Prizes          []PrizeSpec  `json:"prizes"`
	CreditPriorWork bool         `json:"credit_prior_work"`
	Notes           []string     `json:"notes"`
}

type IdeaItem struct {
	ID          string `json:"id"`
	PromptID    string `json:"prompt_id"`
	By          string `json:"by,omitempty"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	PublicData  string `json:"public_data"`
	Days        int    `json:"days"`
	JudgingNote string `json:"judging_note,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

type PlanState struct {
	ReadyOn     string            `json:"ready_on"`
	FallbackCut string            `json:"fallback_cut,omitempty"`
	Roles       map[string]string `json:"roles,omitempty"`
	ICSPath     string            `json:"ics_path,omitempty"`
}

type BuildState struct {
	RepoDir       string   `json:"repo_dir,omitempty"`
	RepoURL       string   `json:"repo_url,omitempty"`
	FirstCommitAt string   `json:"first_commit_at,omitempty"`
	CodeCommit    string   `json:"code_commit,omitempty"`
	FreshCloneOK  bool     `json:"fresh_clone_ok"`
	PriorWork     []string `json:"prior_work,omitempty"`
	CheckedAt     string   `json:"checked_at,omitempty"`
}

type DemoState struct {
	Kind               string `json:"kind,omitempty"`
	URL                string `json:"url,omitempty"`
	File               string `json:"file,omitempty"`
	RoughDraftApproved bool   `json:"rough_draft_approved"`
	RehearsedTwoDevice bool   `json:"rehearsed_two_devices,omitempty"`
	BackupPath         string `json:"backup_path,omitempty"`
}

type ValidationState struct {
	Passed          bool     `json:"passed"`
	RanAt           string   `json:"ran_at,omitempty"`
	MissingCount    int      `json:"missing_count"`
	CheckCount      int      `json:"check_count"`
	OKCount         int      `json:"ok_count"`
	PersonChecks    []string `json:"person_checks,omitempty"`
	MissingLines    []string `json:"missing_lines,omitempty"`
	PostSHA256      string   `json:"post_sha256,omitempty"`
	EntryTreeSHA256 string   `json:"entry_tree_sha256,omitempty"`
	CodeCommit      string   `json:"code_commit,omitempty"`
	PersonConfirmed bool     `json:"person_confirmed"`
	// PersonConfirmedVia is "needs-you" when the confirmation is the person's
	// answer to NeedsYou (checked again at the Submit gate), empty for the
	// typed yes of confirm-person. RunID names this validation run.
	PersonConfirmedVia string           `json:"person_confirmed_via,omitempty"`
	RunID              string           `json:"run_id,omitempty"`
	NeedsYou           *NeedsYouRequest `json:"needs_you,omitempty"`
}

type SubmissionState struct {
	ReceiptFile   string `json:"receipt_file,omitempty"`
	PublishedURL  string `json:"published_url,omitempty"`
	SideFormsDone bool   `json:"side_forms_done,omitempty"`
	SubmittedAt   string `json:"submitted_at,omitempty"`
}

type LookBackState struct {
	Lessons     []string `json:"lessons,omitempty"`
	GuideRepair string   `json:"guide_repair,omitempty"`
	KBNotePath  string   `json:"kb_note_path,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
}

type HistoryEvent struct {
	At    string `json:"at"`
	Stage string `json:"stage"`
	Event string `json:"event"`
}

// WordingApproval is agent-recorded testimony, not authenticated person identity.
type WordingApproval struct {
	PostSHA256     string `json:"post_sha256"`
	FullDraftShown bool   `json:"full_draft_shown"`
	OwnWordsAsked  bool   `json:"own_words_asked"`
	Approved       bool   `json:"approved"`
	Note           string `json:"note"`
	RecordedAt     string `json:"recorded_at"`
}

type StateDoc struct {
	Schema               string          `json:"schema"`
	ChallengeID          string          `json:"challenge_id"`
	ChallengeName        string          `json:"challenge_name"`
	ChallengeURL         string          `json:"challenge_url,omitempty"`
	RulesPath            string          `json:"rules_path"`
	RulesReadOn          string          `json:"rules_read_on"`
	RulesFreshness       string          `json:"rules_freshness"`
	Mode                 string          `json:"mode"`
	Stage                string          `json:"stage"`
	ReadyOn              string          `json:"ready_on"`
	Submitted            bool            `json:"submitted"`
	Sent                 []string        `json:"sent"`
	Participants         []string        `json:"participants,omitempty"`
	EligibilityConfirmed bool            `json:"eligibility_confirmed"`
	EligibilityBy        string          `json:"eligibility_by,omitempty"`
	EligibilityNote      string          `json:"eligibility_note,omitempty"`
	PromptID             string          `json:"prompt_id,omitempty"`
	PrizeCategory        string          `json:"prize_category,omitempty"`
	Ideas                []IdeaItem      `json:"ideas,omitempty"`
	ChosenIdeaID         string          `json:"chosen_idea_id,omitempty"`
	BrainstormSession    string          `json:"brainstorm_session,omitempty"`
	Plan                 PlanState       `json:"plan,omitempty"`
	Build                BuildState      `json:"build,omitempty"`
	Demo                 DemoState       `json:"demo,omitempty"`
	EntryDir             string          `json:"entry_dir,omitempty"`
	WordingApproval      WordingApproval `json:"wording_approval,omitempty"`
	WriteEditedByPerson  bool            `json:"write_edited_by_person,omitempty"`
	Validation           ValidationState `json:"validation,omitempty"`
	Submission           SubmissionState `json:"submission,omitempty"`
	LookBack             LookBackState   `json:"look_back,omitempty"`
	Completed            bool            `json:"completed,omitempty"`
	History              []HistoryEvent  `json:"history,omitempty"`
}

// CleanText strips ASCII control characters (including ANSI escapes, newlines, and tabs)
// and collapses runs of whitespace so untrusted text is safe display data.
func CleanText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0x1b {
			if i+1 < len(s) && s[i+1] == '[' {
				i += 2
				for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
					i++
				}
				continue
			}
			continue
		}
		if c < 0x20 || c == 0x7f {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		if c == ' ' {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteByte(c)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

// StripMarkupChars removes markdown/HTML special characters from untrusted brainstorm card titles.
func StripMarkupChars(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(forbiddenRuleSectionChars, s[i]) >= 0 {
			continue
		}
		b.WriteByte(s[i])
	}
	return CleanText(b.String())
}

func sanitizeSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, v := range in {
		c := CleanText(v)
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

func validateRuleText(path, field, raw, forbidden string) (string, error) {
	if strings.ContainsAny(raw, "\r\n") {
		return "", fmt.Errorf("rules file %q %s must not contain newlines", path, field)
	}
	clean := CleanText(raw)
	if clean == "" {
		return "", fmt.Errorf("rules file %q %s must not be empty", path, field)
	}
	if strings.ContainsAny(clean, forbidden) {
		return "", fmt.Errorf("rules file %q %s (%q) contains disallowed markup characters (%s)", path, field, clean, forbidden)
	}
	return clean, nil
}

func validateSectionSlice(path, field string, rawList []string) ([]string, error) {
	if len(rawList) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(rawList))
	for idx, raw := range rawList {
		clean, err := validateRuleText(path, fmt.Sprintf("%s[%d]", field, idx), raw, forbiddenRuleSectionChars)
		if err != nil {
			return nil, err
		}
		out = append(out, clean)
	}
	return out, nil
}

type finderRulesDoc struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Site             string `json:"site"`
	ChallengeURL     string `json:"challenge_url"`
	ContestRulesURL  string `json:"contest_rules_url"`
	OfficialRulesURL string `json:"official_rules_url"`
	DateRead         string `json:"date_read"`
	GoverningOrder   string `json:"governing_order"`
	Dates            struct {
		OpensAt          string `json:"opens_at"`
		ClosesAt         string `json:"closes_at"`
		WinnersAnnounced string `json:"winners_announced"`
	} `json:"dates"`
	Eligibility struct {
		TeamAllowed         bool   `json:"team_allowed"`
		MinAgeYears         int    `json:"min_age_years"`
		LanguageForPrizes   string `json:"language_for_prizes"`
		AIHelpAllowed       bool   `json:"ai_help_allowed"`
		MaxEntriesPerPrompt int    `json:"max_entries_per_prompt"`
		PriorWorkRule       string `json:"prior_work_rule"`
	} `json:"eligibility"`
	Prompts []struct {
		ID                 string   `json:"id"`
		Title              string   `json:"title"`
		RequiredTags       []string `json:"required_tags"`
		RequiredHeadings   []string `json:"required_headings"`
		OptionalHeadings   []string `json:"optional_headings"`
		RequiresPublicRepo bool     `json:"requires_public_repo"`
		RequiresDemo       bool     `json:"requires_demo"`
		JudgingCriteria    []string `json:"judging_criteria"`
	} `json:"prompts"`
}

func convertFinderRules(raw []byte) (*RulesDoc, bool) {
	var f finderRulesDoc
	if err := json.Unmarshal(raw, &f); err != nil || f.ChallengeURL == "" || len(f.Prompts) == 0 {
		return nil, false
	}
	team := "no"
	if f.Eligibility.TeamAllowed {
		team = "yes"
	}
	ai := "no"
	if f.Eligibility.AIHelpAllowed {
		ai = "yes"
	}
	minAge := FlexString("not found")
	if f.Eligibility.MinAgeYears > 0 {
		minAge = FlexString(strconv.Itoa(f.Eligibility.MinAgeYears))
	}
	var rulesURLs []string
	for _, u := range []string{f.ContestRulesURL, f.OfficialRulesURL} {
		if strings.TrimSpace(u) != "" {
			rulesURLs = append(rulesURLs, u)
		}
	}
	var prompts []PromptSpec
	for _, p := range f.Prompts {
		var reqSec, optSec, needs []string
		for _, h := range p.RequiredHeadings {
			reqSec = append(reqSec, strings.TrimSpace(strings.TrimLeft(h, "#")))
		}
		for _, h := range p.OptionalHeadings {
			optSec = append(optSec, strings.TrimSpace(strings.TrimLeft(h, "#")))
		}
		if p.RequiresPublicRepo {
			needs = append(needs, "public_code")
		}
		if p.RequiresDemo {
			needs = append(needs, "demo")
		}
		maxEnt := f.Eligibility.MaxEntriesPerPrompt
		if maxEnt <= 0 {
			maxEnt = 1
		}
		prompts = append(prompts, PromptSpec{
			ID:               p.ID,
			Title:            p.Title,
			EntriesMax:       maxEnt,
			Tags:             p.RequiredTags,
			RequiredSections: reqSec,
			OptionalSections: optSec,
			Needs:            needs,
			Judging:          p.JudgingCriteria,
		})
	}
	var notes []string
	if f.GoverningOrder != "" {
		notes = append(notes, f.GoverningOrder)
	}
	if f.Eligibility.PriorWorkRule != "" {
		notes = append(notes, f.Eligibility.PriorWorkRule)
	}
	return &RulesDoc{
		Schema:          RulesSchema,
		Name:            f.Name,
		Site:            f.Site,
		URL:             f.ChallengeURL,
		RulesURLs:       rulesURLs,
		ReadOn:          f.DateRead,
		Starts:          f.Dates.OpensAt,
		Ends:            f.Dates.ClosesAt,
		WinnersOn:       f.Dates.WinnersAnnounced,
		Team:            team,
		MinAge:          minAge,
		AIAllowed:       ai,
		Language:        f.Eligibility.LanguageForPrizes,
		Prompts:         prompts,
		CreditPriorWork: f.Eligibility.PriorWorkRule != "",
		Notes:           notes,
	}, true
}

// LoadRules reads and validates a challenge-rules-1 JSON file (or challenge-finder's rules record).
func LoadRules(path string) (*RulesDoc, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("missing --rules FILE; pass --rules /path/to/rules.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read rules file %q (%v); pass an existing --rules /path/to/rules.json", path, err)
	}
	var doc RulesDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("rules file %q is not valid JSON (%v); write it in challenge-rules-1 format", path, err)
	}
	if doc.Schema == "" {
		if converted, ok := convertFinderRules(raw); ok {
			doc = *converted
		}
	}
	if doc.Schema != RulesSchema {
		return nil, fmt.Errorf("rules file %q has schema %q, want %q; convert it to challenge-rules-1 format", path, CleanText(doc.Schema), RulesSchema)
	}
	cleanName, err := validateRuleText(path, "\"name\"", doc.Name, forbiddenRuleTitleChars)
	if err != nil {
		return nil, err
	}
	doc.Name = cleanName
	doc.Site = CleanText(doc.Site)
	doc.URL = strings.TrimSpace(doc.URL)
	if strings.ContainsAny(doc.URL, " \t\r\n") {
		return nil, fmt.Errorf("rules file %q \"url\" must not contain whitespace", path)
	}
	if err := CheckPublicHTTPS(doc.URL); err != nil {
		return nil, fmt.Errorf("rules file %q \"url\" is invalid: %w", path, err)
	}
	cleanRulesURLs := make([]string, 0, len(doc.RulesURLs))
	for idx, ru := range doc.RulesURLs {
		ru = strings.TrimSpace(ru)
		if ru == "" {
			continue
		}
		if strings.ContainsAny(ru, " \t\r\n") {
			return nil, fmt.Errorf("rules file %q rules_urls[%d] must not contain whitespace", path, idx)
		}
		if err := CheckPublicHTTPS(ru); err != nil {
			return nil, fmt.Errorf("rules file %q rules_urls[%d] is invalid: %w", path, idx, err)
		}
		cleanRulesURLs = append(cleanRulesURLs, ru)
	}
	doc.RulesURLs = cleanRulesURLs
	doc.ReadOn = CleanText(doc.ReadOn)
	doc.Starts = CleanText(doc.Starts)
	doc.Ends = CleanText(doc.Ends)
	doc.WinnersOn = CleanText(doc.WinnersOn)
	doc.Team = strings.ToLower(CleanText(doc.Team))
	doc.AIAllowed = strings.ToLower(CleanText(doc.AIAllowed))
	doc.Language = CleanText(doc.Language)
	doc.Notes = sanitizeSlice(doc.Notes)
	if len(doc.Prompts) == 0 {
		return nil, fmt.Errorf("rules file %q has no prompts; add at least one entry in \"prompts\"", path)
	}
	for i := range doc.Prompts {
		p := &doc.Prompts[i]
		if strings.ContainsAny(p.ID, "\r\n") {
			return nil, fmt.Errorf("rules file %q prompt #%d \"id\" must not contain newlines", path, i+1)
		}
		p.ID = strings.TrimSpace(p.ID)
		if !reValidPromptID.MatchString(p.ID) {
			return nil, fmt.Errorf("rules file %q prompt #%d \"id\" (%q) must match [A-Za-z0-9_-]+", path, i+1, CleanText(p.ID))
		}
		cleanTitle, err := validateRuleText(path, fmt.Sprintf("prompts[%d].title", i), p.Title, forbiddenRuleTitleChars)
		if err != nil {
			return nil, err
		}
		p.Title = cleanTitle
		cleanTags := make([]string, 0, len(p.Tags))
		for tidx, rawTag := range p.Tags {
			if strings.ContainsAny(rawTag, "\r\n") {
				return nil, fmt.Errorf("rules file %q prompts[%d].tags[%d] must not contain newlines", path, i, tidx)
			}
			t := strings.TrimSpace(rawTag)
			if !reValidTag.MatchString(t) {
				return nil, fmt.Errorf("rules file %q prompts[%d].tags[%d] (%q) must match [a-z0-9]+", path, i, tidx, CleanText(rawTag))
			}
			cleanTags = append(cleanTags, t)
		}
		p.Tags = cleanTags
		reqSec, err := validateSectionSlice(path, fmt.Sprintf("prompts[%d].required_sections", i), p.RequiredSections)
		if err != nil {
			return nil, err
		}
		p.RequiredSections = reqSec
		optSec, err := validateSectionSlice(path, fmt.Sprintf("prompts[%d].optional_sections", i), p.OptionalSections)
		if err != nil {
			return nil, err
		}
		p.OptionalSections = optSec
		p.Needs = sanitizeSlice(p.Needs)
		p.Judging = sanitizeSlice(p.Judging)
	}
	for i := range doc.Prizes {
		doc.Prizes[i].What = CleanText(doc.Prizes[i].What)
		doc.Prizes[i].Currency = CleanText(doc.Prizes[i].Currency)
	}
	if doc.Starts != "" && doc.Starts != "not found" {
		if _, err := time.Parse(time.RFC3339, doc.Starts); err != nil {
			return nil, fmt.Errorf("rules file %q \"starts\" (%q) must be RFC 3339 with time zone or \"not found\"", path, doc.Starts)
		}
	}
	if doc.Ends != "" && doc.Ends != "not found" {
		if _, err := time.Parse(time.RFC3339, doc.Ends); err != nil {
			return nil, fmt.Errorf("rules file %q \"ends\" (%q) must be RFC 3339 with time zone or \"not found\"", path, doc.Ends)
		}
	}
	return &doc, nil
}

func (r *RulesDoc) FindPrompt(id string) (*PromptSpec, bool) {
	for i := range r.Prompts {
		if r.Prompts[i].ID == id {
			return &r.Prompts[i], true
		}
	}
	return nil, false
}

// Freshness computes 30-day date_read freshness ("read", "stale", or "unread").
func Freshness(readOn string, now time.Time) string {
	readOn = strings.TrimSpace(readOn)
	if readOn == "" || readOn == "not found" {
		return "unread"
	}
	d, err := time.Parse("2006-01-02", readOn)
	if err != nil {
		return "unread"
	}
	todayUTC := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	if d.After(todayUTC) {
		return "unread"
	}
	days := int(todayUTC.Sub(d).Hours() / 24)
	if days <= 30 {
		return "read"
	}
	return "stale"
}

// DefaultStateDir returns the base folder for challenge state files.
func DefaultStateDir() string {
	if d := strings.TrimSpace(os.Getenv("CHALLENGE_GUIDE_DIR")); d != "" {
		return d
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "bashy", "challenge-guide")
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	return filepath.Join(home, ".local", "share", "bashy", "challenge-guide")
}

// SlugifyID derives a safe folder name from a challenge ID or name.
func SlugifyID(s string) string {
	s = strings.ToLower(CleanText(s))
	var b strings.Builder
	lastDash := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "challenge"
	}
	return out
}

// hasLatinLetter reports whether s contains an ASCII letter.
func hasLatinLetter(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

// shortURLHash returns six hex characters derived from url, used to keep
// two challenges whose name-derived folder would otherwise collide apart
// (SlugifyID strips everything but ASCII letters and digits, so two
// non-Latin names both fall back to "challenge" without this).
func shortURLHash(url string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(url)))
	return hex.EncodeToString(sum[:])[:6]
}

// challengeMatches reports whether st belongs to the challenge identified
// by rulesPath (the caller's rules.json, absolute), name, and url: by url
// when st has recorded one, else by the same rules_path or challenge_name
// — so a folder written before url tracking existed is still recognized
// as the same challenge instead of being treated as a stranger's.
func challengeMatches(st *StateDoc, rulesPath, name, url string) bool {
	if st == nil {
		return false
	}
	url = strings.TrimSpace(url)
	if stURL := strings.TrimSpace(st.ChallengeURL); stURL != "" {
		return url != "" && stURL == url
	}
	rulesPath = strings.TrimSpace(rulesPath)
	if stRulesPath := strings.TrimSpace(st.RulesPath); rulesPath != "" && stRulesPath != "" && rulesPath == stRulesPath {
		return true
	}
	name = strings.TrimSpace(name)
	return name != "" && strings.TrimSpace(st.ChallengeName) == name
}

// findChallengeFolder looks for an existing state.json directly under base
// matching the challenge identified by rulesPath, name and url (G-02):
// first by challenge_url, whatever the folder is named; else — for a
// folder written before url tracking existed — by the same rules_path or
// challenge_name, so it is found rather than started a second time.
// Returns the folder's base name, or "" when none matches.
func findChallengeFolder(base, rulesPath, name, url string) string {
	if strings.TrimSpace(url) == "" && strings.TrimSpace(name) == "" && strings.TrimSpace(rulesPath) == "" {
		return ""
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		st, _, lerr := LoadState(filepath.Join(base, e.Name(), "state.json"))
		if lerr != nil || st == nil {
			continue
		}
		if challengeMatches(st, rulesPath, name, url) {
			return e.Name()
		}
	}
	return ""
}

// ResolveChallengeID picks the challenge's state folder name (G-02):
// explicitID when given, else a folder already matching this challenge
// (by url, or — for one written before url tracking existed — by the
// same rules_path or challenge_name), whatever it is named, else the slug
// of name — with six characters of url's hash appended when that slug
// already belongs to a different challenge, or has no Latin letters to
// begin with (so two such challenges cannot collide on the same fallback
// folder).
func ResolveChallengeID(base, explicitID, rulesPath, name, url string) string {
	if explicitID != "" {
		return SlugifyID(explicitID)
	}
	if found := findChallengeFolder(base, rulesPath, name, url); found != "" {
		return found
	}
	slug := SlugifyID(name)
	if !hasLatinLetter(name) {
		return slug + "-" + shortURLHash(url)
	}
	if existing, _, lerr := LoadState(filepath.Join(base, slug, "state.json")); lerr == nil {
		if !challengeMatches(existing, rulesPath, name, url) {
			return slug + "-" + shortURLHash(url)
		}
	}
	return slug
}

// LoadState reads a challenge-guide-state-1 file and preserves any unknown top-level JSON fields.
func LoadState(path string) (*StateDoc, map[string]any, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil, errors.New("missing --state FILE; run `challenge-guide init --rules rules.json` or pass `--state /path/to/state.json`")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read state file %q (%v); initialize one with `challenge-guide init --rules rules.json --state %s`", path, err, path)
	}
	var extra map[string]any
	if err := json.Unmarshal(raw, &extra); err != nil {
		return nil, nil, fmt.Errorf("state file %q is not valid JSON (%v); repair it or re-run `challenge-guide init --restart`", path, err)
	}
	var st StateDoc
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, nil, fmt.Errorf("cannot decode state file %q (%v)", path, err)
	}
	if st.Schema != "" && st.Schema != StateSchema {
		return nil, nil, fmt.Errorf("state file %q has schema %q, want %q", path, CleanText(st.Schema), StateSchema)
	}
	st.Schema = StateSchema
	if st.Sent == nil {
		st.Sent = []string{}
	}
	if canon, ok := NormalizeStage(st.Stage); ok {
		st.Stage = canon
	} else if st.Stage == "" {
		st.Stage = "rules"
	}
	return &st, extra, nil
}

// SaveState writes st atomically to path (mode 0600 in a 0700 directory), preserving
// sent and any unknown top-level keys already present in extra.
func SaveState(path string, st *StateDoc, extra map[string]any) error {
	st.Schema = StateSchema
	if st.Sent == nil {
		st.Sent = []string{}
	}
	if extra != nil {
		if rawSent, ok := extra["sent"].([]any); ok {
			seen := map[string]bool{}
			for _, id := range st.Sent {
				seen[id] = true
			}
			for _, item := range rawSent {
				if s, ok := item.(string); ok && s != "" && !seen[s] {
					st.Sent = append(st.Sent, s)
					seen[s] = true
				}
			}
		}
	}
	encoded, err := json.Marshal(st)
	if err != nil {
		return err
	}
	merged := map[string]any{}
	for k, v := range extra {
		merged[k] = v
	}
	if err := json.Unmarshal(encoded, &merged); err != nil {
		return err
	}
	out, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create state folder %q: %w", dir, err)
	}
	tmp := filepath.Join(dir, ".state-"+strconv.Itoa(os.Getpid())+".tmp")
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return fmt.Errorf("cannot write temporary state file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cannot save state file %q: %w", path, err)
	}
	return nil
}

func (st *StateDoc) AddEvent(now time.Time, event string) {
	st.History = append(st.History, HistoryEvent{
		At:    now.UTC().Format(time.RFC3339),
		Stage: st.Stage,
		Event: CleanText(event),
	})
}
