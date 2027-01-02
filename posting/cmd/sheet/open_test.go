package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateSiteURL(t *testing.T) {
	good := []string{
		"https://www.linkedin.com/feed/update/urn:li:activity:7000000000000000001/",
		"https://dev.to/example/sample-post-1a2b#comments",
		"http://example.org/post/1?a=1#c",
		"http://127.0.0.1:8080/p",
	}
	for _, u := range good {
		if err := validateSiteURL(u); err != nil {
			t.Errorf("validateSiteURL(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{
		"",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"data:text/html,<script>alert(1)</script>",
		"ftp://example.org/a",
		"chrome://settings",
		"https://user:pass@example.org/",
		"http:example.org",
		"https://example.org/a b",
		"https://example.org/\nfoo",
		`https://example.org/"onload=1`,
	}
	for _, u := range bad {
		if err := validateSiteURL(u); err == nil {
			t.Errorf("validateSiteURL(%q) = nil, want error", u)
		}
	}
}

func TestSideBySide(t *testing.T) {
	left, right := sideBySide(bounds{X: 0, Y: 25, Width: 1440, Height: 875})
	if left != (bounds{X: 0, Y: 25, Width: 864, Height: 875}) {
		t.Fatalf("left = %+v", left)
	}
	if right != (bounds{X: 864, Y: 25, Width: 576, Height: 875}) {
		t.Fatalf("right = %+v", right)
	}
}

func TestFileURL(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My page")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(dir, "sheet.html")
	if err := os.WriteFile(sheet, []byte("<!doctype html>"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := fileURL(sheet)
	if err != nil || !strings.HasPrefix(got, "file:///") || !strings.HasSuffix(got, "/My%20page/sheet.html") {
		t.Fatalf("fileURL = %q, %v", got, err)
	}
	other := filepath.Join(dir, "other.html")
	if err := os.WriteFile(other, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := fileURL(other); err == nil {
		t.Fatal("accepted non-sheet filename")
	}
}

func TestChromeJXAContract(t *testing.T) {
	for _, want := range []string{"com.google.Chrome", "visibleFrame", "0.6", "Window().make()", "argv[0]", "argv[1]"} {
		if !strings.Contains(chromeJXA, want) {
			t.Errorf("chromeJXA missing %q", want)
		}
	}
	for _, forbidden := range []string{"execute", "document.", "innerHTML", "querySelector", ".click(", "fetch("} {
		if strings.Contains(chromeJXA, forbidden) {
			t.Errorf("chromeJXA must not contain %q", forbidden)
		}
	}
}
