package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

// FindBrowser locates an installed Chromium-based browser binary.
func FindBrowser() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		pf := os.Getenv("ProgramFiles")
		pf86 := os.Getenv("ProgramFiles(x86)")
		local := os.Getenv("LOCALAPPDATA")
		candidates = []string{
			filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(local, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		}
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	default:
		for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

// HasBrowser reports whether a Chromium-based browser is available.
func HasBrowser() bool { return FindBrowser() != "" }

// ProfileDir returns a Snap-safe browser profile directory under paths.BaseDir.
func ProfileDir(paths *config.Paths, browserBin string) string {
	if strings.Contains(browserBin, "snap") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "snap", "chromium", "common", "agy-browser-profile")
		}
	}
	if paths != nil {
		return filepath.Join(paths.BaseDir, "browser-profile")
	}
	return filepath.Join(os.TempDir(), "agy-browser-profile")
}

// BuildBrowserArgs constructs Chromium launch flags, always including --lang=en-US
// and never including --remote-allow-origins=*.
func BuildBrowserArgs(debugPort int, profileDir, proxyURL string, headless bool) []string {
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", debugPort),
		"--user-data-dir=" + profileDir,
		"--lang=en-US",
		"--no-first-run",
		"--no-default-browser-check",
	}
	if headless {
		args = append(args, "--headless=new", "--disable-gpu")
	}
	if strings.TrimSpace(proxyURL) != "" {
		args = append(args, "--proxy-server="+proxyURL)
	}
	return args
}

// BrowserSession manages a Chromium CDP debugging session.
type BrowserSession struct {
	cmd       *exec.Cmd
	ws        *cdpWS
	tempDir   string
	port      int
	sessionID string // optional flat-session id (Target.attachToTarget flatten)
	msgID     atomic.Int64
}

// StartBrowserSession launches Chromium with CDP enabled and connects to its WebSocket debugger.
func StartBrowserSession(ctx context.Context, paths *config.Paths, proxyURL string, headless bool) (*BrowserSession, error) {
	if !headless && runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil, fmt.Errorf("interactive browser requires DISPLAY or WAYLAND_DISPLAY on Linux")
	}
	bin := FindBrowser()
	if bin == "" {
		return nil, fmt.Errorf("no Chromium/Chrome browser found")
	}
	port, err := pickFreeLoopbackPort()
	if err != nil {
		return nil, err
	}
	prof := ProfileDir(paths, bin)
	var tempDir string
	if headless {
		parent := ""
		if strings.Contains(bin, "snap") {
			if home, hErr := os.UserHomeDir(); hErr == nil {
				parent = filepath.Join(home, "snap", "chromium", "common")
				_ = config.EnsureDir(parent, 0o700)
			}
		}
		var mkErr error
		tempDir, mkErr = os.MkdirTemp(parent, "agy-cdp-profile-*")
		if mkErr != nil {
			return nil, mkErr
		}
		prof = tempDir
	}
	if err := config.EnsureDir(prof, 0o700); err != nil {
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
		return nil, err
	}

	args := BuildBrowserArgs(port, prof, proxyURL, headless)
	cmd := exec.CommandContext(ctx, bin, args...)
	if err := cmd.Start(); err != nil {
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
		return nil, err
	}

	wsURL, err := waitForCDPWebSocket(ctx, port, 8*time.Second)
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
		return nil, err
	}
	ws, err := dialCDPWS(ctx, wsURL)
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
		return nil, err
	}
	return &BrowserSession{cmd: cmd, ws: ws, tempDir: tempDir, port: port}, nil
}

func waitForCDPWebSocket(ctx context.Context, port int, timeout time.Duration) (string, error) {
	client := &http.Client{Timeout: 1 * time.Second}
	deadline := time.Now().Add(timeout)
	targetURL := fmt.Sprintf("http://127.0.0.1:%d/json/version", port)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		resp, err := client.Do(req)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			_ = resp.Body.Close()
			var v struct {
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			if json.Unmarshal(body, &v) == nil && v.WebSocketDebuggerURL != "" {
				return v.WebSocketDebuggerURL, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", fmt.Errorf("CDP debugger not ready on port %d", port)
}

// Call sends a CDP JSON-RPC command and waits for its matching response.
func (s *BrowserSession) Call(method string, params any, timeout time.Duration) (map[string]any, error) {
	id := s.msgID.Add(1)
	msg := map[string]any{
		"id":     id,
		"method": method,
		"params": params,
	}
	if s.sessionID != "" {
		msg["sessionId"] = s.sessionID
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	if err := s.ws.WriteText(payload); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		raw, err := s.ws.ReadMessage(time.Until(deadline))
		if err != nil {
			return nil, err
		}
		var msg map[string]any
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		if anyToInt(msg["id"]) == int(id) {
			if errObj, ok := msg["error"].(map[string]any); ok {
				return nil, fmt.Errorf("cdp %s error: %v", method, errObj["message"])
			}
			res, _ := msg["result"].(map[string]any)
			return res, nil
		}
	}
	return nil, fmt.Errorf("cdp %s timed out", method)
}

// GetCookies retrieves browser cookies via Network.getAllCookies.
func (s *BrowserSession) GetCookies() ([]map[string]any, error) {
	res, err := s.Call("Network.getAllCookies", map[string]any{}, 5*time.Second)
	if err != nil {
		return nil, err
	}
	rawCookies, _ := res["cookies"].([]any)
	return sliceToMaps(rawCookies), nil
}

// Close terminates the WebSocket and browser process.
func (s *BrowserSession) Close() error {
	if s.ws != nil {
		_ = s.ws.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_, _ = s.cmd.Process.Wait()
	}
	if s.tempDir != "" {
		_ = os.RemoveAll(s.tempDir)
	}
	return nil
}

// Release closes only the CDP connection, leaving the browser process running
// so the user can keep working in the window that was opened for them.
func (s *BrowserSession) Release() error {
	if s.ws != nil {
		err := s.ws.Close()
		s.ws = nil
		return err
	}
	return nil
}

// Port returns the CDP debugging port of the attached browser (0 when unknown).
func (s *BrowserSession) Port() int { return s.port }

// HasAuthCookies reports whether cookies contain Google auth session cookies.
func HasAuthCookies(cookies []map[string]any) bool {
	for _, c := range cookies {
		name, _ := c["name"].(string)
		switch name {
		case "SID", "HSID", "SSID", "APISID", "SAPISID", "__Secure-1PSID":
			return true
		}
	}
	return false
}

// CookieParams filters and normalizes cookies for Network.setCookies.
func CookieParams(cookies []map[string]any) []map[string]any {
	var out []map[string]any
	for _, c := range cookies {
		name, _ := c["name"].(string)
		val, _ := c["value"].(string)
		domain, _ := c["domain"].(string)
		if name == "" || domain == "" {
			continue
		}
		entry := map[string]any{
			"name":   name,
			"value":  val,
			"domain": domain,
			"path":   c["path"],
		}
		if entry["path"] == nil || entry["path"] == "" {
			entry["path"] = "/"
		}
		if sec, ok := c["secure"].(bool); ok {
			entry["secure"] = sec
		}
		if httpOnly, ok := c["httpOnly"].(bool); ok {
			entry["httpOnly"] = httpOnly
		}
		out = append(out, entry)
	}
	return out
}

// StudioVerdict classifies AI Studio page text/URL.
func StudioVerdict(text, pageURL string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "available in your country") && strings.Contains(lower, "not"):
		return "blocked"
	case strings.Contains(lower, "region is not supported") || strings.Contains(lower, "country is not supported"):
		return "blocked"
	case strings.Contains(strings.ToLower(pageURL), "accounts.google.com"):
		return "login_required"
	case strings.Contains(lower, "aistudio") || strings.Contains(lower, "create new prompt") || strings.Contains(lower, "get api key"):
		return "ok"
	default:
		return "unknown"
	}
}

// GeminiVerdict classifies Gemini web page text/URL.
func GeminiVerdict(text, pageURL string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "gemini isn't currently supported in your country") || strings.Contains(lower, "not supported in your region"):
		return "blocked"
	case strings.Contains(strings.ToLower(pageURL), "accounts.google.com"):
		return "login_required"
	case strings.Contains(lower, "gemini") || strings.Contains(lower, "enter a prompt"):
		return "ok"
	default:
		return "unknown"
	}
}

// VerdictOf combines AI Studio and Gemini verdicts into a single verdict.
func VerdictOf(studio, gemini string) string {
	if studio == "blocked" || gemini == "blocked" {
		return "blocked"
	}
	if studio == "ok" && gemini == "ok" {
		return "ok"
	}
	if studio == "login_required" || gemini == "login_required" {
		return "login_required"
	}
	if studio == "ok" || gemini == "ok" {
		return "ok"
	}
	return "unknown"
}
