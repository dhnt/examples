// Command sheet handles Unicode, image files and contextual HTML escaping.
// The caller supplies a validated, already arranged set of fields.
package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

//go:embed sheet.html
var page string

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(2)
}

func size(s string, encoded bool) int {
	if !encoded {
		return utf8.RuneCountInString(s)
	}
	return len(strings.ReplaceAll(url.QueryEscape(s), "+", "%20"))
}

func fit(fields map[string]any) {
	prefix, body, suffix := fields["prefix"].(string), fields["text"].(string), fields["suffix"].(string)
	limit, limited := fields["limit"].(float64)
	encoded := fields["encoded"].(bool)
	shortened := false
	if limited {
		room := limit - float64(size(prefix+suffix, encoded))
		for i, r := range body {
			room -= float64(size(string(r), encoded))
			if room < 0 {
				if i == 0 {
					fail("Shorten the title or public link so the text fits.")
				}
				body = body[:i]
				shortened = true
				break
			}
		}
	}
	fields["text"] = prefix + body + suffix
	fields["shortened"] = shortened
	delete(fields, "prefix")
	delete(fields, "suffix")
}

// Keep the spelling for display separate from the Unicode and URL decoded
// strings used for privacy checks. Never treat local filenames as public text.
func readDraft(path string) {
	const retry = "Check that the draft is complete and saved as UTF-8 or UTF-16."
	data, err := os.ReadFile(path)
	if err != nil {
		fail("Choose a draft file you can open.")
	}
	// An unmarked JSON object starts with ASCII whitespace or '{', so
	// the zero byte identifies the byte order for unmarked UTF-16.
	var fallback transform.Transformer = transform.Nop
	if len(data) >= 2 {
		switch {
		case data[0] == 0:
			fallback = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder()
		case data[1] == 0:
			fallback = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewDecoder()
		}
	}
	data, _, err = transform.Bytes(unicode.BOMOverride(fallback), data)
	var draft map[string]any
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &draft) != nil {
		fail(retry)
	}
	check := make(map[string]string)
	for _, k := range []string{"title", "price", "text", "link"} {
		s, ok := draft[k].(string)
		if !ok {
			continue
		}
		if k == "text" {
			s = strings.ReplaceAll(s, "\r\n", "\n")
			draft[k] = s
		}
		if k == "link" {
			s, err = url.PathUnescape(s)
			if err != nil || !utf8.ValidString(s) {
				fail("Check the public link for typing mistakes.")
			}
		}
		check[k] = norm.NFKC.String(strings.ReplaceAll(s, "\u200d", ""))
	}
	if json.NewEncoder(os.Stdout).Encode(map[string]any{"draft": draft, "check": check}) != nil {
		fail(retry)
	}
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "read-draft" {
		readDraft(os.Args[2])
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "open" {
		runOpen(os.Args[2], os.Args[3])
		return
	}
	const retry = "Choose a new folder where you can save the page."
	var fields map[string]any
	if len(os.Args) != 4 || os.Args[1] != "render" || json.NewDecoder(os.Stdin).Decode(&fields) != nil {
		fail("Check the draft and try again.")
	}
	if p, ok := fields["page"].(string); !ok || validateSiteURL(p) != nil {
		fail("Enter an http or https address for the page.")
	}
	fit(fields)
	var hashes []string
	photos := []string{}
	for i, src := range fields["photos"].([]any) {
		name, sum, err := copyPhoto(filepath.Join(filepath.Dir(os.Args[2]), src.(string)), os.Args[3], i+1)
		if err != nil {
			fail("Choose a readable JPEG or PNG photo beside the draft and try again.")
		}
		photos = append(photos, name)
		hashes = append(hashes, sum)
	}
	fields["photos"] = photos
	if len(hashes) > 0 {
		fields["photo_hashes"] = hashes
	}
	record, err := json.Marshal(fields)
	if err != nil {
		fail(retry)
	}
	// Bind even non-visible differences (place ID, image bytes) to this preview.
	fields["revision"] = fmt.Sprintf("%x", sha256.Sum256(record))
	f, err := os.OpenFile(filepath.Join(os.Args[3], "sheet.html"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fail(retry)
	}
	t := template.Must(template.New("sheet").Parse(page))
	if t.Execute(f, fields) != nil || f.Close() != nil {
		fail(retry)
	}
	fmt.Println(string(record))
}
