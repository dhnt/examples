// Copyright (c) 2026 qiangli
// See LICENSE for licensing information

// Direct tests of scanPrivate/ScanEntryPrivateFindings (stages.go), the
// scanner `write done` and `validate` both run. Small folders only; each
// call is bounded to 5 s so a walk that failed to end would fail the
// test instead of exhausting memory (story 2f966adfefed:
// a folder that links to itself inside `code` once used 84 GB and was
// killed by the OS — never reproduced here against the old code).
package challengeguide

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// withinSeconds runs fn in a goroutine and fails the test if it has not
// returned within the given bound.
func withinSeconds(t *testing.T, seconds int, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Duration(seconds) * time.Second):
		t.Fatalf("did not end within %ds", seconds)
	}
}

// 1: a link inside the entry's own `code` folder that leads back into it
// (even to itself) is never followed — only named — so the walk ends by
// itself instead of growing without end.
func TestScanPrivateEndsOnALinkLoopInsideCode(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "entry")
	repo := filepath.Join(root, "repo")
	for _, d := range []string{entry, repo} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(entry, "post.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(repo, filepath.Join(entry, "code")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(repo, filepath.Join(repo, "loop")); err != nil {
		t.Fatal(err)
	}

	var findings []string
	withinSeconds(t, 5, func() {
		var err error
		findings, err = ScanEntryPrivateFindings(entry, "")
		if err != nil {
			t.Fatal(err)
		}
	})
	want := "code/loop:0: a link, not read"
	found := false
	for _, f := range findings {
		if f == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("want %q among findings, got %v", want, findings)
	}
}

// 1 (outside case, unchanged): a link inside `code` that leads outside it
// is still named "a link outside the entry", never opened.
func TestScanPrivateNamesALinkOutsideCode(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "entry")
	repo := filepath.Join(root, "repo")
	for _, d := range []string{entry, repo} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(entry, "post.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.env")
	if err := os.WriteFile(outside, []byte("X=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(repo, filepath.Join(entry, "code")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "escape")); err != nil {
		t.Fatal(err)
	}

	var findings []string
	withinSeconds(t, 5, func() {
		var err error
		findings, err = ScanEntryPrivateFindings(entry, "")
		if err != nil {
			t.Fatal(err)
		}
	})
	want := "code/escape:0: a link outside the entry"
	found := false
	for _, f := range findings {
		if f == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("want %q among findings, got %v", want, findings)
	}
}

// 2: a bound of maxScanFiles files or maxScanBytes read in one scan; the
// test lowers both (restored after) so a small folder trips it.
func TestScanPrivateBoundsOneScan(t *testing.T) {
	oldFiles, oldBytes := maxScanFiles, maxScanBytes
	maxScanFiles, maxScanBytes = 3, 1<<30
	t.Cleanup(func() { maxScanFiles, maxScanBytes = oldFiles, oldBytes })

	root := t.TempDir()
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(root, "f"+strconv.Itoa(i)+".txt"), []byte("hi\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var findings []string
	withinSeconds(t, 5, func() {
		var err error
		findings, err = ScanPrivateFindings(root)
		if err != nil {
			t.Fatal(err)
		}
	})
	found := false
	for _, f := range findings {
		if strings.Contains(f, "too large to check safely") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want a bound finding, got %v", findings)
	}
}

// 3: a file that cannot be read is named "cannot be read (...)", never
// passed over as if it were ok (it was "ok" today).
func TestScanPrivateNamesAnUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked.txt")
	if err := os.WriteFile(locked, []byte("secret=redacted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o644) })

	var findings []string
	withinSeconds(t, 5, func() {
		var err error
		findings, err = ScanPrivateFindings(root)
		if err != nil {
			t.Fatal(err)
		}
	})
	found := false
	for _, f := range findings {
		if strings.HasPrefix(f, "locked.txt:0: cannot be read") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want locked.txt named as unreadable, got %v", findings)
	}
}

// 3 (folder case): a folder that cannot be listed is named too, not
// silently skipped as if it held nothing private.
func TestScanPrivateNamesAnUnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "a.env"), []byte("X=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	var findings []string
	withinSeconds(t, 5, func() {
		var err error
		findings, err = ScanPrivateFindings(root)
		if err != nil {
			t.Fatal(err)
		}
	})
	found := false
	for _, f := range findings {
		if strings.HasPrefix(f, "locked:0: cannot be read") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want locked/ named as unreadable, got %v", findings)
	}
}
