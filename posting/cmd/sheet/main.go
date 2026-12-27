// Command sheet handles Unicode, image files and contextual HTML escaping.
// The caller supplies a validated, already arranged set of fields.
package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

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

func main() {
	if len(os.Args) == 2 && os.Args[1] == "normalize" {
		if _, err := io.Copy(os.Stdout, norm.NFKC.Reader(os.Stdin)); err != nil {
			fail("Check the draft text.")
		}
		return
	}
	const retry = "Choose a new folder where you can save the page."
	var fields map[string]any
	if len(os.Args) != 3 || json.NewDecoder(os.Stdin).Decode(&fields) != nil {
		fail("Check the draft and try again.")
	}
	fit(fields)
	var hashes []string
	photos := []string{}
	for i, src := range fields["photos"].([]any) {
		name, sum, err := copyPhoto(filepath.Join(filepath.Dir(os.Args[1]), src.(string)), os.Args[2], i+1)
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
	f, err := os.OpenFile(filepath.Join(os.Args[2], "sheet.html"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fail(retry)
	}
	t := template.Must(template.New("sheet").Parse(page))
	if t.Execute(f, fields) != nil || f.Close() != nil {
		fail(retry)
	}
	fmt.Println(string(record))
}
