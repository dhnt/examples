package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func localAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestReadmeRegistration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BASHY_HOME", home)
	t.Setenv("BASHY_APPS_DIR", filepath.Join(home, "apps"))
	t.Setenv("BASHY_COORD_DIR", filepath.Join(home, "coord"))
	source, err := filepath.Abs(root + "/storefront")
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command("bashy", "app", "add", "storefront", "--type", "shaped", "--source", source)
	c.Dir = source
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("README registration: %v %s", err, b)
	}
}

func TestE11Shape(t *testing.T) {
	home := t.TempDir()
	source := saleSource(t)
	candidate := saleSource(t)
	path := filepath.Join(candidate, "cmd/server/catalog.json")
	catalog, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	catalog = bytes.Replace(catalog, []byte(`"name": ""`), []byte(`"name": "Oak Street Sale"`), 1)
	catalog = bytes.Replace(catalog, []byte(`"price_cents":2400`), []byte(`"price_cents":1900`), 1)
	if err := os.WriteFile(path, catalog, 0600); err != nil {
		t.Fatal(err)
	}

	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	// Loopback requests use the console's local OS principal.
	principal := "os:" + account.Username
	cache := os.Getenv("BASHY_BIN_CACHE")
	if cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		cache = filepath.Join(base, "bashy", "bin")
	}
	adapterCache := os.Getenv("BASHY_ADAPTER_CACHE")
	if adapterCache == "" {
		base := os.Getenv("XDG_CACHE_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				t.Fatal(err)
			}
			base = filepath.Join(home, ".cache")
		}
		adapterCache = filepath.Join(base, "bashy", "adapters")
	}
	// Act as a local test owner with no inherited agent or account session.
	env := []string{
		"HOME=" + home, "USER=fixture-owner", "LOGNAME=fixture-owner",
		"BASHY_HOME=" + filepath.Join(home, "bashy"),
		"BASHY_APPS_DIR=" + filepath.Join(home, "apps"),
		"BASHY_COORD_DIR=" + filepath.Join(home, "coord"),
		"BASHY_PRINCIPAL=" + principal, "BASHY_BIN_CACHE=" + cache,
		"BASHY_ADAPTER_CACHE=" + adapterCache, "BASHY_HINTS=off", "BASHY_OFFLINE=1", "BASHY_ADAPTER_INPROC=1",
		"GOPROXY=off", "GOSUMDB=off", "GOWORK=off",
	}
	for _, name := range []string{"PATH", "LANG", "TMPDIR", "GOCACHE", "BASHY_ADAPTERS_ROOT"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	run := func(args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, "bashy", args...)
		cmd.Dir, cmd.Env = home, env
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v %s %s", strings.Join(args[:2], " "), err, stderr.String(), b)
		}
		return b
	}
	const app = "garage-sale"
	run("app", "add", app, "--type", "shaped", "--source", source)
	addr := localAddress(t)
	_, port, _ := net.SplitHostPort(addr)
	consoleLog, err := os.Create(filepath.Join(home, "console.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer consoleLog.Close()
	console := exec.CommandContext(ctx, "bashy", "app", "serve", "--port", port, "--scope", home)
	console.Dir, console.Env = home, env
	console.Stdout, console.Stderr = consoleLog, consoleLog
	if err := console.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { console.Process.Kill(); console.Wait() }()
	client := &http.Client{Timeout: 5 * time.Second}
	live := func(title, price string) {
		t.Helper()
		end := time.Now().Add(45 * time.Second)
		var last string
		for time.Now().Before(end) {
			res, err := client.Get("http://" + addr + "/" + app + "/catalog.json")
			if err == nil {
				b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
				res.Body.Close()
				last = string(b)
				if res.StatusCode == 200 && has(last, `"title":"`+title+`"`, `"price_cents":`+price) {
					return
				}
			}
			time.Sleep(250 * time.Millisecond)
		}
		log, _ := os.ReadFile(consoleLog.Name())
		t.Fatalf("live %s at %s cents: %s\n%s", title, price, last, log)
	}
	live("Garage sale", "2400")
	wish := run("shape", "wish", app, "Name the shop Oak Street Sale and price the desk lamp at $19", "--from", candidate, "--user", principal, "--json")
	var result struct {
		ID, Status string
		Verdict    struct{ Pass bool }
	}
	if err := json.Unmarshal(wish, &result); err != nil || result.ID == "" {
		t.Fatalf("shape wish: %v %s", err, wish)
	}
	id := result.ID
	verified := run("shape", "verify", app, id, "--user", principal, "--json")
	if err := json.Unmarshal(verified, &result); err != nil || !result.Verdict.Pass || result.Status != "verified" {
		t.Fatalf("shape verify: %v %s", err, verified)
	}
	live("Garage sale", "2400")
	run("shape", "approve", app, id, "--user", principal, "--json")
	live("Oak Street Sale", "1900")
	run("shape", "undo", app, "--user", principal, "--json")
	live("Garage sale", "2400")
}
