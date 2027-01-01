package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style|noscript|svg)\b[^>]*>.*?</(script|style|noscript|svg)>`)
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reBlockTag    = regexp.MustCompile(`(?i)</?(p|div|section|article|header|footer|li|ul|ol|h[1-6]|br|tr|td|th|aside)\b[^>]*>`)
	reAnyTag      = regexp.MustCompile(`(?s)<[^>]+>`)
	reH1          = regexp.MustCompile(`(?is)<h1\b[^>]*>(.*?)</h1>`)
	reTitle       = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	reAnchorHref  = regexp.MustCompile(`(?is)<a\b[^>]*\bhref=["']([^"']+)["'][^>]*>`)

	// dev.to patterns
	reDevXData          = regexp.MustCompile(`x-data="challenge\('([^']+)',\s*'([^']+)'\)"`)
	reDevPromptsSection = regexp.MustCompile(`(?is)<section\b[^>]*id=["']prompts["'][^>]*>(.*?)</section>`)
	reDevPromptBlock    = regexp.MustCompile(`(?is)<div\b[^>]*class=["'][^"']*challenge-prompt[^"']*["'][^>]*>(.*?)</div>\s*</div>`)
	reDevH3             = regexp.MustCompile(`(?is)<h3\b[^>]*>(.*?)</h3>`)
	reDevPara           = regexp.MustCompile(`(?is)<p\b[^>]*>(.*?)</p>`)
	reDevPeriodEnds     = regexp.MustCompile(`(?i)(?:Contest\s+entry\s+period\s+ends|ends\s+on)\s+([A-Z][a-z]+\s+\d{1,2},\s+\d{4}\s+at\s+\d{1,2}:\d{2}\s*[AP]M\s+[A-Z]{2,5})`)
	reDevSubmissionsDue = regexp.MustCompile(`(?is)Submissions\s+due:\s*</span>\s*<span[^>]*>(.*?)</span>`)
	reDevMonthlyWindow  = regexp.MustCompile(`(?is)Current\s+challenge\s+window\s*·\s*([^<\n]+).*?<p[^>]*>\s*(Each\s+calendar\s+month[^<]*)</p>`)
	reDevPrizePool      = regexp.MustCompile(`(?i)(\$[0-9,]+(?:\s+USD)?\s+prize\s+pool)`)
	reDevPerProject     = regexp.MustCompile(`(?is)(\$[0-9,]+)\s*</[^>]+>\s*<[^>]+>\s*(Per\s+selected\s+project)`)
	reDevContestRules   = regexp.MustCompile(`(?i)href=["']((?:https://dev\.to)?/page/[a-z0-9_-]*contest-rules)["']`)
	reDevAIFAQ          = regexp.MustCompile(`(?is)<h[34][^>]*>\s*Can\s+I\s+use\s+AI\??\s*</h[34]>\s*<p[^>]*>(.*?)</p>`)
	reDevHowParticipate = regexp.MustCompile(`(?is)<h2[^>]*>\s*How\s+To\s+Participate\s*</h2>(.*?)</section>`)
	reDevRulesEligibility = regexp.MustCompile(`(?is)Eligibility:\s*</strong>\s*([^<]+)|Eligibility:\s*([^<\n]+)`)

	// devfolio patterns
	reNextData = regexp.MustCompile(`(?is)<script\s+id=["']__NEXT_DATA__["'][^>]*>(.*?)</script>`)
	reValidSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

	// warning patterns
	reEntryFee = regexp.MustCompile(`(?i)\b(?:entry\s+fee|registration\s+fee)\s*(?:of|:|is)\s*(?:\$|USD\s*|EUR\s*|INR\s*|Rs\.?\s*)([1-9][0-9,]*)`)
	reUpfrontSSN = regexp.MustCompile(`(?i)\b(?:include|enter|submit|provide)\s+your\s+(?:social\s+security\s+number|passport\s+number|tax\s+id)\s+(?:with|in)\s+your\s+(?:entry|submission|application)\b`)
)

// cleanPlainText strips control characters (including ANSI escapes, tabs,
// newlines, and BiDi overrides) and collapses whitespace into single spaces.
func cleanPlainText(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range s {
		if isUnsafeRune(r) || unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func isUnsafeRune(r rune) bool {
	if r < 0x20 || r == 0x7f {
		return true
	}
	if r >= 0x80 && r <= 0x9f {
		return true
	}
	if (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
		return true
	}
	return false
}

// htmlToText strips script/style/comments/tags, unescapes HTML entities once,
// and cleans control characters.
func htmlToText(fragment string) string {
	s := reScriptStyle.ReplaceAllString(fragment, " ")
	s = reHTMLComment.ReplaceAllString(s, " ")
	s = reBlockTag.ReplaceAllString(s, " ")
	s = reAnyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return cleanPlainText(s)
}

// cleanURL accepts only https:// URLs (or http:// on a loopback IP for local
// stand-in tests) without embedded user credentials or control characters.
func cleanURL(raw string) string {
	s := cleanPlainText(raw)
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return "not found"
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return "not found"
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme == "https" || (u.Scheme == "http" && ip != nil && ip.IsLoopback()) {
		return u.String()
	}
	return "not found"
}

func (c config) fetchPage(targetURL string, budget *int) (string, error) {
	if *budget >= maxSiteRequests {
		return "", fmt.Errorf("request cap (%d) reached", maxSiteRequests)
	}
	if err := validateFetchURL(targetURL); err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", genericUserAgent)
	req.Header.Set("Accept", "text/html,application/json;q=0.9,*/*;q=0.5")

	*budget++
	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s returned HTTP %d", targetURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxResponseBytes {
		return "", fmt.Errorf("GET %s exceeded %d bytes", targetURL, maxResponseBytes)
	}
	return string(body), nil
}

// ---- dev.to source --------------------------------------------------------

func (c config) fetchDevTo() ([]Challenge, error) {
	budget := 0
	indexHTML, err := c.fetchPage(c.devtoURL, &budget)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(c.devtoURL)
	if err != nil {
		return nil, err
	}
	links := parseDevToIndex(indexHTML, base)
	var rows []Challenge
	for _, link := range links {
		if budget >= maxSiteRequests {
			break
		}
		pageHTML, err := c.fetchPage(link, &budget)
		if err != nil {
			return nil, err
		}
		rulesHTML := ""
		if m := reDevContestRules.FindStringSubmatch(pageHTML); len(m) == 2 && budget < maxSiteRequests {
			if ru, rerr := resolveSameHost(base, m[1]); rerr == nil {
				if body, ferr := c.fetchPage(ru, &budget); ferr == nil {
					rulesHTML = body
				}
			}
		}
		ch := parseDevToChallenge(link, pageHTML, rulesHTML, c.today)
		rows = append(rows, ch)
	}
	return rows, nil
}

func resolveSameHost(base *url.URL, href string) (string, error) {
	ref, err := url.Parse(strings.TrimSpace(html.UnescapeString(href)))
	if err != nil {
		return "", err
	}
	u := base.ResolveReference(ref)
	u.Fragment = ""
	if !sameOrSubhost(base, u) {
		return "", errors.New("off-host link ignored")
	}
	if err := validateFetchURL(u.String()); err != nil {
		return "", err
	}
	return u.String(), nil
}

// parseDevToIndex extracts challenge URLs listed under "Active Challenges"
// (stopping before "Past Challenges").
func parseDevToIndex(indexHTML string, base *url.URL) []string {
	active := indexHTML
	if idx := strings.Index(active, "Active Challenges"); idx >= 0 {
		active = active[idx:]
	}
	if idx := strings.Index(active, "Past Challenges"); idx >= 0 {
		active = active[:idx]
	}
	seen := make(map[string]bool)
	var links []string
	for _, m := range reAnchorHref.FindAllStringSubmatch(active, -1) {
		u, err := resolveSameHost(base, m[1])
		if err != nil {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil {
			continue
		}
		p := parsed.Path
		if p == "/challenges" || p == "/challenges/" || p == "/" {
			continue
		}
		if !strings.HasPrefix(p, "/challenges/") && p != "/mlh-hackathon" && !strings.HasSuffix(p, "-challenge") && !strings.HasSuffix(p, "-hackathon") {
			continue
		}
		if !seen[u] {
			seen[u] = true
			links = append(links, u)
		}
	}
	return links
}

func parseDevToChallenge(pageURL, pageHTML, rulesHTML, today string) Challenge {
	cleanBody := reScriptStyle.ReplaceAllString(pageHTML, " ")
	cleanRules := reScriptStyle.ReplaceAllString(rulesHTML, " ")

	ch := Challenge{
		Site:        "dev.to",
		Link:        pageURL,
		DateRead:    today,
		Status:      "open",
		Name:        "not found",
		WhatToBuild: "not found",
		End:         "not found",
		Prize:       "not found",
		WhoMayEnter: "not found",
		AIHelp:      "not found",
	}

	if m := reH1.FindStringSubmatch(cleanBody); len(m) == 2 {
		if n := htmlToText(m[1]); n != "" {
			ch.Name = n
		}
	} else if m := reTitle.FindStringSubmatch(cleanBody); len(m) == 2 {
		t := htmlToText(m[1])
		t = strings.TrimSuffix(t, " - DEV Challenge - DEV Community")
		t = strings.TrimSuffix(t, " - DEV Community")
		if t != "" {
			ch.Name = t
		}
	}

	// Status + UTC timestamp from challenge('...', 'Live'|'Ended') if present.
	if m := reDevXData.FindStringSubmatch(pageHTML); len(m) == 3 {
		if strings.EqualFold(strings.TrimSpace(m[2]), "ended") {
			ch.Status = "closed"
		}
		rawJSDate := strings.TrimSpace(m[1])
		if idx := strings.Index(rawJSDate, " ("); idx > 0 {
			rawJSDate = rawJSDate[:idx]
		}
		if t, err := time.Parse("Mon Jan 02 2006 15:04:05 GMT-0700", rawJSDate); err == nil {
			ch.EndAt = t.Format(time.RFC3339)
		}
	}

	// End date with time zone.
	if m := reDevPeriodEnds.FindStringSubmatch(cleanBody); len(m) == 2 {
		if parsed, ok := parseEnglishDeadlinePST(cleanPlainText(m[1])); ok {
			ch.End = cleanPlainText(m[1])
			ch.EndAt = parsed
		}
	} else if m := reDevPeriodEnds.FindStringSubmatch(cleanRules); len(m) == 2 {
		if parsed, ok := parseEnglishDeadlinePST(cleanPlainText(m[1])); ok {
			ch.End = cleanPlainText(m[1])
			ch.EndAt = parsed
		}
	} else if m := reDevMonthlyWindow.FindStringSubmatch(cleanBody); len(m) == 3 {
		// Recognize only the recurring window and a known zone label, never
		// retain the provider's paragraph or arbitrary zone text.
		zone := "time zone not found"
		for _, known := range []string{"Eastern Time", "Central Time", "Mountain Time", "Pacific Time", "UTC", "GMT", "PST", "PDT", "EST", "EDT", "CST", "CDT", "MST", "MDT"} {
			if strings.EqualFold(htmlToText(m[1]), known) {
				zone = known
				break
			}
		}
		window, _, _ := strings.Cut(htmlToText(m[2]), ". ")
		if strings.EqualFold(strings.TrimSuffix(window, "."), "Each calendar month") {
			ch.End = "Each calendar month (" + zone + ")"
		}
	} else if m := reDevSubmissionsDue.FindStringSubmatch(cleanBody); len(m) == 2 {
		end, stamp := recognizedSubmissionDate(htmlToText(m[1]))
		ch.End = end
		// A date-only or unknown label must not erase a validated machine deadline.
		if stamp != "" {
			ch.EndAt = stamp
		}
	}

	// What to build.
	ch.WhatToBuild = extractDevWhatToBuild(cleanBody)

	// Prize.
	ch.Prize = extractDevPrize(cleanBody, cleanRules)

	// Who may enter.
	ch.WhoMayEnter = extractDevEligibility(cleanBody, cleanRules)

	// AI help rule.
	if m := reDevAIFAQ.FindStringSubmatch(cleanBody); len(m) == 2 {
		if ans := firstSentence(htmlToText(m[1]), 180); ans != "" {
			ch.AIHelp = ans
		}
	}

	ch.Warning = detectWarning(htmlToText(cleanBody) + " " + htmlToText(cleanRules))
	return sanitizeChallenge(ch, today)
}

// Only recognized date facts survive a submissions span; explanatory sentences
// are not cache fields. Unrecognized dates do not acquire invented precision.
func recognizedSubmissionDate(raw string) (string, string) {
	first, _, _ := strings.Cut(raw, ". ")
	first = strings.TrimSuffix(strings.TrimSpace(first), ".")
	if stamp, ok := parseEnglishDeadlinePST(first); ok {
		return first, stamp
	}
	for _, layout := range []string{"January 2, 2006", "Jan 2, 2006", "2006-01-02"} {
		if t, err := time.Parse(layout, first); err == nil {
			return t.Format("January 2, 2006") + " (time zone not found)", ""
		}
	}
	return "not found", ""
}

var tzOffsets = map[string]string{
	"PST": "-08:00",
	"PDT": "-07:00",
	"EST": "-05:00",
	"EDT": "-04:00",
	"CST": "-06:00",
	"CDT": "-05:00",
	"MST": "-07:00",
	"MDT": "-06:00",
	"UTC": "+00:00",
	"GMT": "+00:00",
}

func parseEnglishDeadlinePST(s string) (string, bool) {
	// e.g. "January 17, 2027 at 11:59 PM PST"
	parts := strings.Fields(s)
	if len(parts) < 7 {
		return "", false
	}
	tz := strings.ToUpper(parts[len(parts)-1])
	off, ok := tzOffsets[tz]
	if !ok {
		return "", false
	}
	withoutTZ := strings.Join(parts[:len(parts)-1], " ")
	withoutTZ = strings.Replace(withoutTZ, " at ", " ", 1)
	t, err := time.Parse("January 2, 2006 3:04 PM -07:00", withoutTZ+" "+off)
	if err != nil {
		return "", false
	}
	return t.Format(time.RFC3339), true
}

func extractDevWhatToBuild(cleanBody string) string {
	if sec := reDevPromptsSection.FindStringSubmatch(cleanBody); len(sec) == 2 {
		// Split by <h3> prompt headings inside <section id="prompts">.
		raw := sec[1]
		h3Locs := reDevH3.FindAllStringSubmatchIndex(raw, -1)
		var prompts []string
		for i, loc := range h3Locs {
			title := htmlToText(raw[loc[2]:loc[3]])
			if strings.EqualFold(title, "Prize Categories") {
				continue
			}
			endIdx := len(raw)
			if i+1 < len(h3Locs) {
				endIdx = h3Locs[i+1][0]
			}
			chunk := raw[loc[1]:endIdx]
			mandate := ""
			reqLine := ""
			for _, pm := range reDevPara.FindAllStringSubmatch(chunk, -1) {
				pt := htmlToText(pm[1])
				low := strings.ToLower(pt)
				if mandate == "" && (strings.Contains(low, "your mandate is") || strings.Contains(low, "build ") || strings.Contains(low, "publish ")) {
					mandate = firstSentence(pt, 160)
				}
				if reqLine == "" && strings.Contains(low, "submission must include") {
					reqLine = firstSentence(pt, 160)
				}
			}
			desc := title
			if mandate != "" {
				desc += ": " + strings.TrimSuffix(mandate, ".")
			}
			if reqLine != "" {
				desc += " (" + strings.TrimSuffix(reqLine, ".") + ")"
			}
			prompts = append(prompts, desc)
		}
		if len(prompts) > 0 {
			return truncateText(strings.Join(prompts, "; "), 420)
		}
	}

	// Feature challenge layout (e.g. /mlh-hackathon "How it works" h3 + p steps).
	if idx := strings.Index(cleanBody, "How it works"); idx >= 0 {
		sub := cleanBody[idx:]
		if end := strings.Index(sub, "</section>"); end > 0 {
			sub = sub[:end]
		}
		h3s := reDevH3.FindAllStringSubmatchIndex(sub, -1)
		var steps []string
		for i := 0; i < len(h3s) && len(steps) < 2; i++ {
			title := htmlToText(sub[h3s[i][2]:h3s[i][3]])
			endIdx := len(sub)
			if i+1 < len(h3s) {
				endIdx = h3s[i+1][0]
			}
			if pm := reDevPara.FindStringSubmatch(sub[h3s[i][1]:endIdx]); len(pm) == 2 {
				steps = append(steps, title+": "+strings.TrimSuffix(firstSentence(htmlToText(pm[1]), 140), "."))
			}
		}
		if len(steps) > 0 {
			return truncateText(strings.Join(steps, "; "), 320)
		}
	}
	return "not found"
}

func extractDevPrize(cleanBody, cleanRules string) string {
	var parts []string
	if m := reDevPrizePool.FindStringSubmatch(cleanBody); len(m) == 2 {
		parts = append(parts, cleanPlainText(m[1]))
	}
	// Check winner lines such as "Four winners: $100 USD each" or rules "Winners (4) will each receive: $100 USD"
	reWinners := regexp.MustCompile(`(?i)((?:One|Two|Three|Four|Five|Six|Seven|Eight|Nine|Ten|\d+)\s+winners?(?:\s*\([^)]+\))?:\s*\$[0-9,]+(?:\s*USD)?\s*each)`)
	seen := make(map[string]bool)
	for _, m := range reWinners.FindAllStringSubmatch(htmlToText(cleanBody), -1) {
		w := cleanPlainText(m[1])
		lw := strings.ToLower(w)
		if !seen[lw] {
			seen[lw] = true
			parts = append(parts, w)
		}
	}
	if len(parts) > 0 {
		return truncateText(strings.Join(parts, "; "), 260)
	}
	if m := reDevPerProject.FindStringSubmatch(cleanBody); len(m) == 3 {
		return cleanPlainText(m[1]) + " " + strings.ToLower(cleanPlainText(m[2]))
	}
	return "not found"
}

func extractDevEligibility(cleanBody, cleanRules string) string {
	if m := reDevHowParticipate.FindStringSubmatch(cleanBody); len(m) == 2 {
		var parts []string
		seen := make(map[string]bool)
		for _, pm := range reDevPara.FindAllStringSubmatch(m[1], -1) {
			pt := htmlToText(pm[1])
			low := strings.ToLower(pt)
			if strings.Contains(low, "participants must") || strings.Contains(low, "years of age") || strings.Contains(low, "team submissions") || strings.Contains(low, "open only to") || strings.Contains(low, "eligible") {
				if !seen[low] {
					seen[low] = true
					parts = append(parts, pt)
				}
			}
		}
		if len(parts) > 0 {
			return truncateText(strings.Join(parts, "; "), 240)
		}
	}
	if m := reDevRulesEligibility.FindStringSubmatch(cleanRules); len(m) >= 2 {
		elig := cleanPlainText(m[1])
		if elig == "" && len(m) >= 3 {
			elig = cleanPlainText(m[2])
		}
		if elig != "" {
			return truncateText(elig, 240)
		}
	}
	bodyText := htmlToText(cleanBody)
	if strings.Contains(bodyText, "Create a project at an MLH event") && strings.Contains(bodyText, "Additional participation terms") {
		return "Participants who built a project at an MLH event (additional participation terms not yet finalized)"
	}
	return "not found"
}

// ---- devfolio.co source ---------------------------------------------------

type devfolioIndexNextData struct {
	Props struct {
		PageProps struct {
			DehydratedState struct {
				Queries []struct {
					State struct {
						Data json.RawMessage `json:"data"`
					} `json:"state"`
				} `json:"queries"`
			} `json:"dehydratedState"`
		} `json:"pageProps"`
	} `json:"props"`
}

type devfolioQueryData struct {
	OpenHackathons     []devfolioHackathon `json:"open_hackathons"`
	FeaturedHackathons []devfolioHackathon `json:"featured_hackathons"`
}

type devfolioDetailNextData struct {
	Props struct {
		PageProps struct {
			Hackathon              *devfolioHackathon `json:"hackathon"`
			AggregatePrizeValue    float64            `json:"aggregatePrizeValue"`
			AggregatePrizeCurrency string             `json:"aggregatePrizeCurrency"`
		} `json:"pageProps"`
	} `json:"props"`
}

type devfolioHackathon struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Tagline  string `json:"tagline"`
	Desc     string `json:"desc"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
	Timezone string `json:"timezone"`
	IsOnline bool   `json:"is_online"`
	TeamMin  int    `json:"team_min"`
	TeamMax  int    `json:"team_max"`
	Themes   []struct {
		Theme struct {
			Name string `json:"name"`
		} `json:"theme"`
	} `json:"themes"`
	Settings struct {
		RegEndsAt string `json:"reg_ends_at"`
	} `json:"settings"`
	FAQs []struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	} `json:"faqs"`
}

func (c config) fetchDevfolio() ([]Challenge, error) {
	budget := 0
	indexHTML, err := c.fetchPage(c.devfolioURL, &budget)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(c.devfolioURL)
	if err != nil {
		return nil, err
	}
	slugs, err := parseDevfolioIndex(indexHTML)
	if err != nil {
		return nil, err
	}
	var rows []Challenge
	for _, slug := range slugs {
		if budget >= maxSiteRequests {
			break
		}
		detailURL := buildDevfolioDetailURL(base, slug)
		pageHTML, err := c.fetchPage(detailURL, &budget)
		if err != nil {
			return nil, err
		}
		ch, err := parseDevfolioChallenge(detailURL, pageHTML, c.today)
		if err != nil {
			continue
		}
		rows = append(rows, ch)
	}
	return rows, nil
}

func buildDevfolioDetailURL(base *url.URL, slug string) string {
	ip := net.ParseIP(base.Hostname())
	if ip != nil && ip.IsLoopback() {
		return fmt.Sprintf("%s://%s/devfolio/%s/overview", base.Scheme, base.Host, slug)
	}
	return fmt.Sprintf("https://%s.devfolio.co/overview", slug)
}

func parseDevfolioIndex(indexHTML string) ([]string, error) {
	m := reNextData.FindStringSubmatch(indexHTML)
	if len(m) != 2 {
		return nil, errors.New("missing __NEXT_DATA__ on devfolio index page")
	}
	var nd devfolioIndexNextData
	if err := json.Unmarshal([]byte(m[1]), &nd); err != nil {
		return nil, fmt.Errorf("invalid devfolio __NEXT_DATA__: %w", err)
	}
	seen := make(map[string]bool)
	var slugs []string
	for _, q := range nd.Props.PageProps.DehydratedState.Queries {
		if len(q.State.Data) == 0 || q.State.Data[0] != '{' {
			continue
		}
		var qd devfolioQueryData
		if err := json.Unmarshal(q.State.Data, &qd); err != nil {
			continue
		}
		lists := [][]devfolioHackathon{
			qd.OpenHackathons,
			qd.FeaturedHackathons,
		}
		for _, list := range lists {
			for _, h := range list {
				if !h.IsOnline {
					continue
				}
				slug := strings.ToLower(strings.TrimSpace(h.Slug))
				if !reValidSlug.MatchString(slug) || seen[slug] {
					continue
				}
				seen[slug] = true
				slugs = append(slugs, slug)
			}
		}
	}
	return slugs, nil
}

func parseDevfolioChallenge(pageURL, pageHTML, today string) (Challenge, error) {
	m := reNextData.FindStringSubmatch(pageHTML)
	if len(m) != 2 {
		return Challenge{}, errors.New("missing __NEXT_DATA__ on devfolio challenge page")
	}
	var nd devfolioDetailNextData
	if err := json.Unmarshal([]byte(m[1]), &nd); err != nil {
		return Challenge{}, err
	}
	hk := nd.Props.PageProps.Hackathon
	if hk == nil {
		return Challenge{}, errors.New("missing hackathon object in devfolio __NEXT_DATA__")
	}

	ch := Challenge{
		Site:        "devfolio.co",
		Name:        cleanPlainText(hk.Name),
		Link:        pageURL,
		DateRead:    today,
		Status:      "open",
		WhatToBuild: extractDevfolioBuild(*hk),
		Prize:       extractDevfolioPrize(*hk, nd.Props.PageProps.AggregatePrizeValue, nd.Props.PageProps.AggregatePrizeCurrency),
		WhoMayEnter: extractDevfolioEligibility(*hk),
		AIHelp:      extractDevfolioAI(*hk),
	}
	ch.End, ch.EndAt = formatDevfolioEnd(hk.EndsAt, hk.Settings.RegEndsAt, hk.Timezone)
	var faqTexts []string
	for _, f := range hk.FAQs {
		faqTexts = append(faqTexts, f.Question, f.Answer)
	}
	ch.Warning = detectWarning(hk.Desc + " " + strings.Join(faqTexts, " "))
	return sanitizeChallenge(ch, today), nil
}

func formatDevfolioEnd(endsAt, regEndsAt, tzName string) (string, string) {
	if strings.TrimSpace(endsAt) == "" {
		return "not found", ""
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(endsAt))
	if err != nil {
		return "not found", ""
	}
	tz := cleanPlainText(tzName)
	var loc *time.Location
	if tz != "" {
		loc, _ = time.LoadLocation(tz)
	}
	if loc == nil {
		loc = time.UTC
		tz = "UTC" // Unknown provider labels must not enter cached display text.
	}
	inLoc := t.In(loc)
	abbr, _ := inLoc.Zone()
	if abbr == "" {
		abbr = "UTC"
	}
	endDisplay := fmt.Sprintf("%s %s (%s)", inLoc.Format("2006-01-02 15:04"), abbr, tz)
	if regEndsAt != "" {
		if rt, rerr := time.Parse(time.RFC3339, strings.TrimSpace(regEndsAt)); rerr == nil && rt.Before(t.Add(-5*time.Minute)) {
			rLoc := rt.In(loc)
			rAbbr, _ := rLoc.Zone()
			endDisplay += fmt.Sprintf("; registration closes %s %s", rLoc.Format("2006-01-02 15:04"), rAbbr)
		}
	}
	return endDisplay, inLoc.Format(time.RFC3339)
}

func extractDevfolioBuild(hk devfolioHackathon) string {
	lines := splitLines(hk.Desc)
	var taskParts []string
	seen := make(map[string]bool)
	hasChoice := false
	hasDeliverable := false
	hasFormatMention := false
	addTask := func(raw string) {
		c := strings.TrimRight(cleanPlainText(raw), ":")
		c = strings.TrimSpace(c)
		if c == "" {
			return
		}
		lc := strings.ToLower(c)
		if !seen[lc] {
			seen[lc] = true
			taskParts = append(taskParts, c)
		}
	}
	for _, line := range lines {
		low := strings.ToLower(line)
		isChoice := strings.HasPrefix(low, "choose ") || strings.Contains(low, "choose one problem") || (!hasChoice && strings.HasPrefix(low, "select one problem"))
		isImperativeBuild := strings.HasPrefix(low, "build ") || strings.HasPrefix(low, "create ") || strings.HasPrefix(low, "develop ")
		isDeliverable := strings.Contains(low, "submit ") || strings.HasPrefix(low, "deliverable:") || strings.HasPrefix(low, "deliverables:")
		if isChoice {
			hasChoice = true
			addTask(line)
			continue
		}
		if isDeliverable {
			hasDeliverable = true
			if strings.Contains(low, "ppt") || strings.Contains(low, "pdf") || strings.Contains(low, "format") {
				hasFormatMention = true
			}
			addTask(line)
			continue
		}
		if isImperativeBuild {
			addTask(line)
			continue
		}
		if hasDeliverable && !hasFormatMention && strings.HasPrefix(low, "format:") {
			hasFormatMention = true
			addTask(line)
		}
	}
	if len(taskParts) > 0 {
		return truncateText(strings.Join(taskParts, "; "), 260)
	}
	for _, line := range lines {
		low := strings.ToLower(line)
		if strings.Contains(low, "build ") || strings.Contains(low, "online coding challenge") {
			return truncateText(cleanPlainText(line), 260)
		}
	}
	if hk.Tagline != "" {
		return truncateText(cleanPlainText(hk.Tagline), 220)
	}
	if len(lines) > 0 {
		return truncateText(cleanPlainText(lines[0]), 220)
	}
	return "not found"
}

func extractDevfolioPrize(hk devfolioHackathon, val float64, curr string) string {
	if val > 0 && cleanPlainText(curr) != "" {
		return fmt.Sprintf("%s %s", formatIntCommas(int64(val)), cleanPlainText(curr))
	}
	lines := splitLines(hk.Desc)
	for i, line := range lines {
		low := strings.ToLower(line)
		if low == "what you get" || low == "prizes" || strings.HasPrefix(low, "prize pool") {
			var items []string
			if strings.HasPrefix(low, "prize pool") {
				items = append(items, cleanPlainText(line))
			}
			for j := i + 1; j < len(lines) && len(items) < 3; j++ {
				nxt := cleanPlainText(lines[j])
				nlow := strings.ToLower(nxt)
				if strings.HasPrefix(nlow, "eligibility") || strings.HasPrefix(nlow, "team size") || strings.HasPrefix(nlow, "how it works") {
					break
				}
				items = append(items, nxt)
			}
			if len(items) > 0 {
				return truncateText(strings.Join(items, "; ")+" (exact cash amount not found)", 240)
			}
		}
	}
	return "not found"
}

func extractDevfolioEligibility(hk devfolioHackathon) string {
	var parts []string
	seen := make(map[string]bool)
	addPart := func(raw string) {
		c := cleanPlainText(raw)
		if c == "" {
			return
		}
		lc := strings.ToLower(c)
		if !seen[lc] {
			seen[lc] = true
			parts = append(parts, c)
		}
	}
	switch {
	case hk.TeamMin == 1 && hk.TeamMax == 1:
		addPart("Solo only (1 person)")
	case hk.TeamMin >= 1 && hk.TeamMax >= hk.TeamMin:
		addPart(fmt.Sprintf("Teams of %d to %d", hk.TeamMin, hk.TeamMax))
	}
	inEligSection := false
	for _, line := range splitLines(hk.Desc) {
		low := strings.ToLower(line)
		if isEligibilityHeading(low) {
			inEligSection = true
			continue
		}
		if inEligSection {
			if isOtherSectionHeading(low) {
				inEligSection = false
			} else {
				addPart(line)
				continue
			}
		}
		if isStandaloneEligibilityLine(low) {
			addPart(line)
		}
	}
	if len(parts) == 0 {
		return "not found"
	}
	return truncateText(strings.Join(parts, "; "), 240)
}

func isEligibilityHeading(low string) bool {
	return low == "eligibility" ||
		low == "eligibility criteria" ||
		low == "eligibility & team size" ||
		low == "eligibility and team size" ||
		low == "who can participate" ||
		low == "who can apply" ||
		low == "who may enter" ||
		(strings.HasPrefix(low, "eligibility") && !strings.Contains(low, ":") && !strings.Contains(low, ".") && len(low) <= 45) ||
		((strings.HasPrefix(low, "who can ") || strings.HasPrefix(low, "who may ")) && !strings.Contains(low, ".") && len(low) <= 45)
}

func isOtherSectionHeading(low string) bool {
	if isEligibilityHeading(low) {
		return false
	}
	for _, p := range []string{
		"how it works", "what you get", "prizes", "prize pool",
		"tracks", "themes", "problem statement", "submission",
		"judging", "evaluation", "schedule", "timeline", "key dates",
		"important dates", "format", "rules", "guidelines",
		"faq", "contact", "organizer", "sponsor", "about", "phase ", "round ",
	} {
		if low == p || (strings.HasPrefix(low, p) && !strings.Contains(low, ".") && len(low) <= 50) {
			return true
		}
	}
	return false
}

func isStandaloneEligibilityLine(low string) bool {
	if isEligibilityHeading(low) || isOtherSectionHeading(low) {
		return false
	}
	return strings.HasPrefix(low, "open to ") ||
		strings.HasPrefix(low, "open only to ") ||
		strings.HasPrefix(low, "eligibility:") ||
		strings.HasPrefix(low, "team size:") ||
		strings.HasPrefix(low, "team composition:") ||
		strings.HasPrefix(low, "participants must ") ||
		strings.Contains(low, "college students") ||
		strings.Contains(low, "university students") ||
		strings.Contains(low, "eligible") ||
		strings.Contains(low, "at least 1 ") ||
		strings.Contains(low, "atleast 1 ") ||
		strings.Contains(low, "cross-college") ||
		strings.Contains(low, "years of age")
}

var reWholeWordAI = regexp.MustCompile(`(?i)\b(?:AI|AI-assisted|AI-generated|generative\s+AI)\b`)

func extractDevfolioAI(hk devfolioHackathon) string {
	for _, faq := range hk.FAQs {
		if reWholeWordAI.MatchString(faq.Question) {
			ans := firstSentence(cleanPlainText(faq.Answer), 200)
			if ans != "" {
				return ans
			}
		}
	}
	for _, line := range splitLines(hk.Desc) {
		low := strings.ToLower(line)
		if reWholeWordAI.MatchString(line) && (strings.Contains(low, "allowed") || strings.Contains(low, "permitted") || strings.Contains(low, "prohibited") || strings.Contains(low, "coding assistant")) {
			return firstSentence(cleanPlainText(line), 200)
		}
	}
	return "not found"
}

// ---- shared text helpers --------------------------------------------------

func detectWarning(text string) string {
	var warnings []string
	if m := reEntryFee.FindStringSubmatch(text); len(m) == 2 {
		warnings = append(warnings, "page mentions an entry or registration fee ("+cleanPlainText(m[0])+")")
	}
	if reUpfrontSSN.MatchString(text) {
		warnings = append(warnings, "page asks for sensitive tax or government ID in the entry itself")
	}
	return strings.Join(warnings, "; ")
}

func splitLines(s string) []string {
	raw := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	for _, line := range raw {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-•*# "))
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func firstSentence(s string, maxLen int) string {
	s = cleanPlainText(s)
	if s == "" {
		return ""
	}
	for _, sep := range []string{". ", "! ", "? "} {
		if idx := strings.Index(s, sep); idx > 0 && idx+1 <= maxLen {
			return s[:idx+1]
		}
	}
	return truncateText(s, maxLen)
}

func truncateText(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 0 {
		return ""
	}
	if maxLen == 1 {
		return "…"
	}
	limit := maxLen - 1
	cut := 0
	if unicode.IsSpace(runes[limit]) || (isWordEndPunct(runes[limit]) && (limit+1 == len(runes) || unicode.IsSpace(runes[limit+1]))) {
		cut = limit
	} else {
		for i := limit - 1; i > 0; i-- {
			if unicode.IsSpace(runes[i]) {
				cut = i
				break
			}
		}
	}
	if cut > 0 {
		trimmed := strings.TrimRight(string(runes[:cut]), " \t\r\n,;:-–—(")
		if trimmed != "" {
			return trimmed + "…"
		}
	}
	return strings.TrimSpace(string(runes[:limit])) + "…"
}

func isWordEndPunct(r rune) bool {
	switch r {
	case '.', ',', ';', ':', '!', '?', ')':
		return true
	default:
		return false
	}
}

func formatIntCommas(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return string(out)
}
