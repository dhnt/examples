package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type bounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type windowSpec struct {
	Role   string `json:"role"`
	URL    string `json:"url"`
	Bounds bounds `json:"bounds"`
}

type openPlan struct {
	Action    string       `json:"action"`
	LeftRatio float64      `json:"left_ratio"`
	Separate  bool         `json:"separate_windows"`
	Windows   []windowSpec `json:"windows"`
}

type openResult struct {
	Site    string  `json:"site"`
	Sheet   string  `json:"sheet"`
	Placed  bool    `json:"placed"`
	Browser string  `json:"browser,omitempty"`
	Left    *bounds `json:"left,omitempty"`
	Right   *bounds `json:"right,omitempty"`
	Note    string  `json:"note,omitempty"`
}

const fallbackNote = "Could not place the windows side by side; opened both normally."

// macOS JXA: checks default browser bundle ID, creates two separate Chrome
// windows (60% left, 40% right) using argv URLs, never reads or fills pages.
const chromeJXA = `ObjC.import('AppKit');
function run(argv) {
  var u = $.NSWorkspace.sharedWorkspace.URLForApplicationToOpenURL($.NSURL.URLWithString('https://example.org'));
  var b = u ? $.NSBundle.bundleWithURL(u) : null, id = b ? ObjC.unwrap(b.bundleIdentifier) : '';
  if (id !== 'com.google.Chrome') return JSON.stringify({placed: false, browser: id || 'unknown'});
  var s = $.NSScreen.mainScreen;
  if (!s) return JSON.stringify({placed: false, browser: 'Google Chrome'});
  var f = s.visibleFrame, h = s.frame.size.height;
  var x = Math.round(f.origin.x), y = Math.round(h - f.origin.y - f.size.height);
  var w = Math.round(f.size.width), H = Math.round(f.size.height), L = Math.round(w * 0.6);
  var left = {x: x, y: y, width: L, height: H}, right = {x: x + L, y: y, width: w - L, height: H};
  var c = Application('Google Chrome');
  function win(addr, box) { var n = c.Window().make(); n.activeTab.url = addr; n.bounds = box; }
  win(argv[0], left); win(argv[1], right); c.activate();
  return JSON.stringify({placed: true, browser: 'Google Chrome', left: left, right: right});
}
`

func validateSiteURL(raw string) error {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n\"'<>\\") {
		return errors.New("invalid url")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return errors.New("control character")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" {
		return errors.New("invalid url")
	}
	if s := strings.ToLower(u.Scheme); s != "http" && s != "https" {
		return errors.New("unsupported scheme")
	}
	return nil
}

func fileURL(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(abs); err != nil || !info.Mode().IsRegular() || filepath.Base(abs) != "sheet.html" {
		return "", errors.New("invalid sheet path")
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String(), nil
}

func sideBySide(s bounds) (bounds, bounds) {
	l := int(math.Round(float64(s.Width) * 0.6))
	return bounds{s.X, s.Y, l, s.Height}, bounds{s.X + l, s.Y, s.Width - l, s.Height}
}

func parseScreen(raw string) bounds {
	def := bounds{0, 0, 1440, 900}
	parts := strings.Split(raw, ",")
	if len(parts) != 4 {
		return def
	}
	var v [4]int
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return def
		}
		v[i] = n
	}
	if v[2] <= 0 || v[3] <= 0 {
		return def
	}
	return bounds{v[0], v[1], v[2], v[3]}
}

func openNormal(opener, target string) error {
	if opener != "" {
		return exec.Command(opener, "open", target).Run()
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", target).Run()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Run()
	default:
		return exec.Command("xdg-open", target).Run()
	}
}

func openBoth(siteURL, sheetURL string) (openResult, error) {
	opener := os.Getenv("POSTING_OPENER")
	var res openResult
	if opener != "" {
		left, right := sideBySide(parseScreen(os.Getenv("POSTING_SCREEN")))
		plan, _ := json.Marshal(openPlan{"open", 0.6, true, []windowSpec{{"site", siteURL, left}, {"sheet", sheetURL, right}}})
		cmd := exec.Command(opener, "place")
		cmd.Stdin = bytes.NewReader(plan)
		if out, err := cmd.Output(); err == nil && json.Unmarshal(out, &res) == nil && res.Placed {
			if res.Left == nil {
				res.Left = &left
			}
			if res.Right == nil {
				res.Right = &right
			}
			res.Site, res.Sheet = siteURL, sheetURL
			return res, nil
		}
	} else if runtime.GOOS == "darwin" {
		cmd := exec.Command("osascript", "-l", "JavaScript", "-", siteURL, sheetURL)
		cmd.Stdin = strings.NewReader(chromeJXA)
		if out, err := cmd.Output(); err == nil && json.Unmarshal(out, &res) == nil && res.Placed {
			res.Site, res.Sheet = siteURL, sheetURL
			return res, nil
		}
	}
	for _, u := range []string{siteURL, sheetURL} {
		if err := openNormal(opener, u); err != nil {
			return openResult{}, err
		}
	}
	return openResult{Site: siteURL, Sheet: sheetURL, Placed: false, Browser: res.Browser, Note: fallbackNote}, nil
}

func runOpen(siteURL, sheetPath string) {
	if validateSiteURL(siteURL) != nil {
		fail("Enter an http or https address for the page.")
	}
	sheetURL, err := fileURL(sheetPath)
	if err != nil {
		fail("Choose a folder with a valid sheet.html.")
	}
	res, err := openBoth(siteURL, sheetURL)
	if err != nil || json.NewEncoder(os.Stdout).Encode(res) != nil {
		fail("Could not open the site and posting sheet.")
	}
}
