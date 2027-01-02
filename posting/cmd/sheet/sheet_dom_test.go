//go:build verifydom

package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const chromeHeadlessShellVersion = "156.0.8078.73"

const headlessShellFix = "page tests use only the pinned chrome-headless-shell " + chromeHeadlessShellVersion +
	" (same program path as yoke), never an installed Chrome; set BASHY_BIN_CACHE to a cache that holds it"

func checkHeadlessShell(path string) error {
	if path == "" {
		return fmt.Errorf("no browser path; %s", headlessShellFix)
	}
	base := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	base = strings.TrimSuffix(base, ".exe")
	if strings.Contains(path, ".app/") || base != "chrome-headless-shell" {
		return fmt.Errorf("page test would start %q; %s", path, headlessShellFix)
	}
	return nil
}

func chromeHeadlessShellRelPath() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/amd64":
		return filepath.Join("chrome-headless-shell-mac-x64", "chrome-headless-shell"), nil
	case "darwin/arm64":
		return filepath.Join("chrome-headless-shell-mac-arm64", "chrome-headless-shell"), nil
	case "linux/amd64":
		return filepath.Join("chrome-headless-shell-linux64", "chrome-headless-shell"), nil
	case "linux/arm64":
		return filepath.Join("chrome-headless-shell-linux-arm64", "chrome-headless-shell"), nil
	case "windows/amd64", "windows/arm64":
		return filepath.Join("chrome-headless-shell-win64", "chrome-headless-shell.exe"), nil
	default:
		return "", fmt.Errorf("unsupported platform %s/%s; %s", runtime.GOOS, runtime.GOARCH, headlessShellFix)
	}
}

func findHeadlessShell(t *testing.T) string {
	t.Helper()
	rel, err := chromeHeadlessShellRelPath()
	if err != nil {
		t.Fatal(err)
	}
	cacheRoot := strings.TrimSpace(os.Getenv("BASHY_BIN_CACHE"))
	if cacheRoot == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			t.Fatalf("cache dir: %v; %s", err, headlessShellFix)
		}
		cacheRoot = filepath.Join(base, "bashy", "bin")
	}
	binPath := filepath.Join(cacheRoot, "chrome-headless-shell", chromeHeadlessShellVersion, rel)
	if err := checkHeadlessShell(binPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(binPath); err != nil {
		t.Fatalf("missing managed chrome-headless-shell at %s: %v; %s", binPath, err, headlessShellFix)
	}
	return binPath
}

type cdpClient struct {
	conn net.Conn
	r    *bufio.Reader
	seq  int
}

func dialCDP(wsURL string) (*cdpClient, error) {
	trimmed := strings.TrimPrefix(wsURL, "ws://")
	slash := strings.IndexByte(trimmed, '/')
	if slash < 0 {
		return nil, fmt.Errorf("bad ws url %q", wsURL)
	}
	host, path := trimmed[:slash], trimmed[slash:]
	conn, err := net.DialTimeout("tcp", host, 10*time.Second)
	if err != nil {
		return nil, err
	}
	keyRaw := make([]byte, 16)
	_, _ = rand.Read(keyRaw)
	key := base64.StdEncoding.EncodeToString(keyRaw)
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", path, host, key)
	if _, err := io.WriteString(conn, req); err != nil {
		conn.Close()
		return nil, err
	}
	r := bufio.NewReader(conn)
	statusLine, err := r.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		conn.Close()
		return nil, fmt.Errorf("ws handshake: %q %v", statusLine, err)
	}
	expected := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	wantAccept := base64.StdEncoding.EncodeToString(expected[:])
	gotAccept := ""
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			conn.Close()
			return nil, err
		}
		if line == "\r\n" || line == "\n" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Sec-WebSocket-Accept") {
			gotAccept = strings.TrimSpace(v)
		}
	}
	if gotAccept != wantAccept {
		conn.Close()
		return nil, fmt.Errorf("ws accept mismatch: %q != %q", gotAccept, wantAccept)
	}
	return &cdpClient{conn: conn, r: r}, nil
}

func (c *cdpClient) Close() error { return c.conn.Close() }

func (c *cdpClient) writeFrame(opcode byte, payload []byte) error {
	var hdr []byte
	hdr = append(hdr, 0x80|opcode)
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n < 65536:
		hdr = append(hdr, 0x80|126)
		hdr = binary.BigEndian.AppendUint16(hdr, uint16(n))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	hdr = append(hdr, mask[:]...)
	masked := make([]byte, len(payload))
	for i, b := range payload {
		masked[i] = b ^ mask[i&3]
	}
	if _, err := c.conn.Write(hdr); err != nil {
		return err
	}
	_, err := c.conn.Write(masked)
	return err
}

func (c *cdpClient) readMessage() ([]byte, error) {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(c.r, h[:]); err != nil {
			return nil, err
		}
		fin := h[0]&0x80 != 0
		opcode := h[0] & 0x0f
		masked := h[1]&0x80 != 0
		n := uint64(h[1] & 0x7f)
		if n == 126 {
			var b [2]byte
			if _, err := io.ReadFull(c.r, b[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(b[:]))
		} else if n == 127 {
			var b [8]byte
			if _, err := io.ReadFull(c.r, b[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(b[:])
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(c.r, mask[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(c.r, payload); err != nil {
			return nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i&3]
			}
		}
		switch opcode {
		case 0x8:
			return nil, io.EOF
		case 0x9:
			_ = c.writeFrame(0xA, payload)
			continue
		case 0xA:
			continue
		}
		msg = append(msg, payload...)
		if fin {
			return msg, nil
		}
	}
}

func (c *cdpClient) call(method string, params any) (json.RawMessage, error) {
	c.seq++
	id := c.seq
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	b, _ := json.Marshal(req)
	_ = c.conn.SetDeadline(time.Now().Add(20 * time.Second))
	if err := c.writeFrame(0x1, b); err != nil {
		return nil, err
	}
	for {
		raw, err := c.readMessage()
		if err != nil {
			return nil, err
		}
		var resp struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &resp) != nil || resp.ID != id {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("%s: %s (%d)", method, resp.Error.Message, resp.Error.Code)
		}
		return resp.Result, nil
	}
}

func (c *cdpClient) eval(expr string, out any) error {
	res, err := c.call("Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
		"awaitPromise":  true,
		"userGesture":   true,
	})
	if err != nil {
		return err
	}
	var env struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(res, &env); err != nil {
		return err
	}
	if env.ExceptionDetails != nil {
		return fmt.Errorf("js exception: %s", env.ExceptionDetails.Text)
	}
	if out != nil && len(env.Result.Value) > 0 {
		return json.Unmarshal(env.Result.Value, out)
	}
	return nil
}

func (c *cdpClient) poll(t *testing.T, desc, expr string) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for {
		var ok bool
		if err := c.eval("Boolean("+expr+")", &ok); err == nil && ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s (%s)", desc, expr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func startHeadlessShell(t *testing.T) *cdpClient {
	t.Helper()
	bin := findHeadlessShell(t)
	parent := os.TempDir()
	if runtime.GOOS == "linux" {
		parent = "/tmp"
	}
	dir, err := os.MkdirTemp(parent, "posting-dom-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	args := []string{
		"--headless",
		"--remote-debugging-port=0",
		"--user-data-dir=" + filepath.Join(dir, "profile"),
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-gpu",
	}
	if runtime.GOOS == "linux" {
		args = append(args, "--no-sandbox")
	}
	args = append(args, "about:blank")
	cmd := exec.Command(bin, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start chrome-headless-shell: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})
	if runtime.GOOS != "windows" {
		out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(cmd.Process.Pid)).Output()
		if err == nil {
			comm := strings.TrimSpace(string(out))
			if strings.Contains(comm, "Google Chrome") || filepath.Base(comm) != "chrome-headless-shell" {
				t.Fatalf("browser process is %q, want chrome-headless-shell", comm)
			}
		}
	}

	wsCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			if i := strings.Index(line, "ws://"); i >= 0 {
				wsCh <- strings.TrimSpace(line[i:])
				return
			}
		}
		wsCh <- ""
	}()

	var browserWS string
	select {
	case browserWS = <-wsCh:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for DevTools ws URL")
	}
	if browserWS == "" {
		t.Fatal("chrome-headless-shell exited before publishing DevTools ws URL")
	}
	portEnd := strings.IndexByte(strings.TrimPrefix(browserWS, "ws://127.0.0.1:"), '/')
	portStr := strings.TrimPrefix(browserWS, "ws://127.0.0.1:")[:portEnd]

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var pageWS string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && pageWS == ""; {
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+portStr+"/json/list", nil)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			var targets []struct {
				Type                 string `json:"type"`
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&targets)
			resp.Body.Close()
			for _, tg := range targets {
				if tg.Type == "page" && tg.WebSocketDebuggerURL != "" {
					pageWS = tg.WebSocketDebuggerURL
					break
				}
			}
		}
		if pageWS == "" {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if pageWS == "" {
		t.Fatal("no page target")
	}
	cdp, err := dialCDP(pageWS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cdp.Close() })
	if _, err := cdp.call("Page.enable", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := cdp.call("Runtime.enable", nil); err != nil {
		t.Fatal(err)
	}
	return cdp
}

func TestDOMPostingHelperRefusesInstalledChrome(t *testing.T) {
	for _, p := range []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		"",
	} {
		if err := checkHeadlessShell(p); err == nil {
			t.Errorf("checkHeadlessShell(%q) unexpectedly succeeded", p)
		}
	}
}

func TestDOMPostingSheetCopyAgainRequiredReloadStartOverAndRefused(t *testing.T) {
	dir := t.TempDir()
	sheetPath := filepath.Join(dir, "sheet.html")
	f, err := os.OpenFile(sheetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{
		"revision":     "rev-test",
		"site":         "Facebook Marketplace",
		"destination":  "Item for sale",
		"title":        "Oak Desk",
		"price":        "$45",
		"text":         "Solid oak desk\nPick up only",
		"page":         "https://www.facebook.com/marketplace/",
		"host":         "www.facebook.com",
		"steps":        []string{"Paste title, price, and description."},
		"source":       "not checked",
		"steps_source": "not checked",
	}
	if err := template.Must(template.New("sheet").Parse(page)).Execute(f, fields); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	sheetURL, err := fileURL(sheetPath)
	if err != nil {
		t.Fatal(err)
	}

	c := startHeadlessShell(t)
	if _, err := c.call("Page.navigate", map[string]any{"url": sheetURL}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Page.bringToFront", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "progress bar ready", `document.getElementById('progress') && document.getElementById('progress').textContent === '0 of 3 copied'`)

	// 1. Initial state: 0 of 3 copied, 2 required left (Title, Text), Start over hidden.
	var init struct {
		Progress  string   `json:"progress"`
		ReqStatus string   `json:"reqStatus"`
		ReqLinks  []string `json:"reqLinks"`
		StartHide bool     `json:"startHide"`
	}
	if err := c.eval(`({
		progress: document.getElementById('progress').textContent,
		reqStatus: document.getElementById('req-status').textContent,
		reqLinks: Array.from(document.querySelectorAll('#req-links a')).map(a => a.textContent),
		startHide: document.getElementById('start-over').hidden
	})`, &init); err != nil {
		t.Fatal(err)
	}
	if init.Progress != "0 of 3 copied" || init.ReqStatus != "2 required left:" || !init.StartHide || strings.Join(init.ReqLinks, ",") != "Title,Text" {
		t.Fatalf("unexpected initial state: %+v", init)
	}

	// 2. Keyboard jump via required link + Tab to Copy button + Enter -> copies Title.
	var focusedID string
	if err := c.eval(`document.querySelectorAll('#req-links a')[0].focus()`, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Enter", "code": "Enter", "text": "\r", "unmodifiedText": "\r", "windowsVirtualKeyCode": 13}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}); err != nil {
		t.Fatal(err)
	}
	if err := c.eval(`document.activeElement ? document.activeElement.id : ''`, &focusedID); err != nil {
		t.Fatal(err)
	}
	if focusedID != "f-title" {
		t.Fatalf("required link jump focused %q, want f-title", focusedID)
	}
	if _, err := c.call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Tab", "code": "Tab", "windowsVirtualKeyCode": 9}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Tab", "code": "Tab", "windowsVirtualKeyCode": 9}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Enter", "code": "Enter", "text": "\r", "unmodifiedText": "\r", "windowsVirtualKeyCode": 13}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "Title copied", `document.querySelector('#f-title .copy').textContent === 'Copied'`)

	var statusMsg, markDisplay, opacity string
	var btnDisabled bool
	if err := c.eval(`document.getElementById('status').textContent`, &statusMsg); err != nil {
		t.Fatal(err)
	}
	if statusMsg != "Title copied, 1 of 3" {
		t.Fatalf("screen reader status = %q, want %q", statusMsg, "Title copied, 1 of 3")
	}
	c.poll(t, "Title button flips to Copy again", `document.querySelector('#f-title .copy').textContent === 'Copy again'`)
	if err := c.eval(`getComputedStyle(document.querySelector('#f-title .mark')).display`, &markDisplay); err != nil {
		t.Fatal(err)
	}
	if err := c.eval(`getComputedStyle(document.querySelector('#f-title')).opacity`, &opacity); err != nil {
		t.Fatal(err)
	}
	if err := c.eval(`document.querySelector('#f-title .copy').disabled`, &btnDisabled); err != nil {
		t.Fatal(err)
	}
	if markDisplay == "none" || opacity != "1" || btnDisabled {
		t.Fatalf("visual state wrong: mark=%q opacity=%q disabled=%v", markDisplay, opacity, btnDisabled)
	}

	// 3. Copy Price, then Copy again on Title -> Title becomes .last again, count stays 2 of 3.
	if err := c.eval(`document.querySelector('#f-price .copy').click()`, nil); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "2 of 3 copied", `document.getElementById('progress').textContent === '2 of 3 copied' && document.getElementById('f-price').classList.contains('last')`)
	if err := c.eval(`document.querySelector('#f-title .copy').click()`, nil); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "Title becomes last again", `document.getElementById('f-title').classList.contains('last') && document.getElementById('progress').textContent === '2 of 3 copied'`)

	// 4. Copy Text -> 3 of 3 copied, All required fields copied.
	if err := c.eval(`document.querySelector('#f-text .copy').click()`, nil); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "All required fields copied", `document.getElementById('progress').textContent === '3 of 3 copied' && document.getElementById('req-status').textContent === 'All required fields copied.' && document.getElementById('req-links').hidden`)

	// 5. No field values stored in localStorage or sessionStorage.
	var storageDump string
	if err := c.eval(`JSON.stringify({local: Object.entries(localStorage), session: Object.entries(sessionStorage)})`, &storageDump); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"Oak Desk", "$45", "Solid oak desk", "Pick up only"} {
		if strings.Contains(storageDump, forbidden) {
			t.Fatalf("storage leaked %q: %s", forbidden, storageDump)
		}
	}

	// 6. Reload survival.
	if _, err := c.call("Page.reload", nil); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "marks survive reload", `document.getElementById('progress') && document.getElementById('progress').textContent === '3 of 3 copied'`)
	var reload struct {
		ReqStatus string   `json:"reqStatus"`
		DoneCount int      `json:"doneCount"`
		LastID    string   `json:"lastID"`
		Btns      []string `json:"btns"`
	}
	if err := c.eval(`({
		reqStatus: document.getElementById('req-status').textContent,
		doneCount: document.querySelectorAll('.f.done').length,
		lastID: document.querySelector('.f.last') ? document.querySelector('.f.last').id : '',
		btns: Array.from(document.querySelectorAll('.f.done .copy')).map(b => b.textContent)
	})`, &reload); err != nil {
		t.Fatal(err)
	}
	if reload.ReqStatus != "All required fields copied." || reload.DoneCount != 3 || reload.LastID != "f-text" {
		t.Fatalf("reload mismatch: %+v", reload)
	}
	for _, b := range reload.Btns {
		if b != "Copy again" {
			t.Fatalf("expected Copy again after reload, got %v", reload.Btns)
		}
	}

	// 7. Start over clears marks, highlight, storage.
	if err := c.eval(`document.getElementById('start-over').click()`, nil); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "start over resets count", `document.getElementById('progress').textContent === '0 of 3 copied'`)
	var reset struct {
		ReqStatus string `json:"reqStatus"`
		DoneCount int    `json:"doneCount"`
		LastCount int    `json:"lastCount"`
		StartHide bool   `json:"startHide"`
		Storage   string `json:"storage"`
	}
	if err := c.eval(`({
		reqStatus: document.getElementById('req-status').textContent,
		doneCount: document.querySelectorAll('.f.done').length,
		lastCount: document.querySelectorAll('.f.last').length,
		startHide: document.getElementById('start-over').hidden,
		storage: localStorage.getItem('bashy-copysheet:' + location.pathname) || ''
	})`, &reset); err != nil {
		t.Fatal(err)
	}
	if reset.DoneCount != 0 || reset.LastCount != 0 || !reset.StartHide || reset.ReqStatus != "2 required left:" || reset.Storage != "" {
		t.Fatalf("start over mismatch: %+v", reset)
	}

	// 8. Refused clipboard: field is NOT marked and sheet says so.
	if err := c.eval(`(() => {
		Object.defineProperty(navigator, 'clipboard', {
			configurable: true,
			value: { writeText: () => Promise.reject(new DOMException('Denied', 'NotAllowedError')) }
		});
		document.execCommand = () => false;
	})()`, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.eval(`document.querySelector('#f-title .copy').click()`, nil); err != nil {
		t.Fatal(err)
	}
	c.poll(t, "clipboard refused message", `document.getElementById('status').classList.contains('err')`)
	var refused struct {
		DoneCount int    `json:"doneCount"`
		LastCount int    `json:"lastCount"`
		Progress  string `json:"progress"`
		Status    string `json:"status"`
		Storage   string `json:"storage"`
	}
	if err := c.eval(`({
		doneCount: document.querySelectorAll('.f.done').length,
		lastCount: document.querySelectorAll('.f.last').length,
		progress: document.getElementById('progress').textContent,
		status: document.getElementById('status').textContent,
		storage: localStorage.getItem('bashy-copysheet:' + location.pathname) || ''
	})`, &refused); err != nil {
		t.Fatal(err)
	}
	if refused.DoneCount != 0 || refused.LastCount != 0 || refused.Progress != "0 of 3 copied" || !strings.Contains(refused.Status, "Clipboard refused") || refused.Storage != "" {
		t.Fatalf("refused clipboard mismatch: %+v", refused)
	}
}

var _ = errors.New
