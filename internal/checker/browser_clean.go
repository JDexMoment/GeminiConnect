package checker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

// GeminiURL is the Gemini web app entry point opened by the one-click unlock flow.
const GeminiURL = "https://gemini.google.com/app"

// managedAcceptLanguages is written into the managed browser profile so Gemini
// always sees an en-US Accept-Language header instead of a regional one.
const managedAcceptLanguages = "en-US,en;q=0.9"

// ErrBrowserUnavailable reports that no interactive Chromium/Chrome browser can
// be used right now (binary missing or headless environment).
var ErrBrowserUnavailable = errors.New("no interactive Chromium/Chrome browser available")

// GeminiCleanOrigins lists the Google origins whose local site data is wiped by
// CleanGeminiSession: cookies, localStorage, IndexedDB, caches and service
// workers. Chat history is stored server-side inside the Google account and is
// never touched by this list — clearing these origins only signs the managed
// profile out and drops region hints cached by the client.
var GeminiCleanOrigins = []string{
	"https://gemini.google.com",
	"https://www.google.com",
	"https://accounts.google.com",
	"https://myaccount.google.com",
	"https://aistudio.google.com",
	"https://antigravity.google",
	"https://cloud.google.com",
}

// SiteCleanReport describes what CleanGeminiSession wiped.
type SiteCleanReport struct {
	Browser        string   `json:"browser"` // launched | attached
	Origins        []string `json:"origins"`
	CookiesCleared bool     `json:"cookies_cleared"`
	Language       string   `json:"language"`
}

// managedCDPPortFile stores the CDP port of the long-lived managed browser so
// later runs can attach to the same window instead of launching a new one.
func managedCDPPortFile(paths *config.Paths) string {
	if paths == nil {
		return filepath.Join(os.TempDir(), "agy-browser.cdp")
	}
	return filepath.Join(paths.BaseDir, "browser.cdp")
}

// HardenManagedProfileLanguage merges intl.accept_languages into the managed
// Chromium profile Preferences file. It must be called before the browser
// launches; a running browser overwrites Preferences on exit.
func HardenManagedProfileLanguage(profileDir string) error {
	if strings.TrimSpace(profileDir) == "" {
		return fmt.Errorf("empty profile dir")
	}
	prefPath := filepath.Join(profileDir, "Default", "Preferences")
	data := map[string]any{}
	if raw, err := os.ReadFile(prefPath); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &data); err != nil {
			data = map[string]any{}
		}
	}
	if data == nil {
		data = map[string]any{}
	}
	intl, _ := data["intl"].(map[string]any)
	if intl == nil {
		intl = map[string]any{}
	}
	intl["accept_languages"] = managedAcceptLanguages
	data["intl"] = intl
	out, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err := config.EnsureDir(filepath.Dir(prefPath), 0o700); err != nil {
		return err
	}
	return config.AtomicWriteFile(prefPath, out, 0o600)
}

// AttachBrowserSession connects to an already-running browser's CDP endpoint
// on the given loopback port without spawning a new process.
func AttachBrowserSession(ctx context.Context, port int) (*BrowserSession, error) {
	if port <= 0 {
		return nil, fmt.Errorf("invalid CDP port %d", port)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/json/version", port), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	_ = resp.Body.Close()
	var v struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &v); err != nil || v.WebSocketDebuggerURL == "" {
		return nil, fmt.Errorf("no CDP endpoint on port %d", port)
	}
	ws, err := dialCDPWS(ctx, v.WebSocketDebuggerURL)
	if err != nil {
		return nil, err
	}
	return &BrowserSession{ws: ws, port: port}, nil
}

// attachOrLaunchManagedBrowser returns a CDP session for the app-owned browser
// profile, attaching to a running instance when possible. The returned mode is
// "attached" or "launched".
func attachOrLaunchManagedBrowser(ctx context.Context, paths *config.Paths, proxyURL string) (*BrowserSession, string, error) {
	if paths != nil {
		if raw, err := os.ReadFile(managedCDPPortFile(paths)); err == nil {
			if port, pErr := strconv.Atoi(strings.TrimSpace(string(raw))); pErr == nil && port > 0 {
				if sess, aErr := AttachBrowserSession(ctx, port); aErr == nil {
					return sess, "attached", nil
				}
			}
		}
	}
	bin := FindBrowser()
	if bin == "" {
		return nil, "", ErrBrowserUnavailable
	}
	if config.IsHeadless() {
		return nil, "", ErrBrowserUnavailable
	}
	prof := ProfileDir(paths, bin)
	_ = HardenManagedProfileLanguage(prof)
	sess, err := StartBrowserSession(ctx, paths, proxyURL, false)
	if err != nil {
		if strings.Contains(err.Error(), "DISPLAY") || strings.Contains(err.Error(), "browser found") {
			return nil, "", fmt.Errorf("%w: %v", ErrBrowserUnavailable, err)
		}
		return nil, "", err
	}
	if paths != nil && sess.Port() > 0 {
		_ = config.AtomicWriteFile(managedCDPPortFile(paths), []byte(strconv.Itoa(sess.Port())), 0o600)
	}
	return sess, "launched", nil
}

// flatPageSession attaches a flat CDP session to the first page target
// (creating an about:blank page when none exists) and returns its session id.
// Modern Chrome only implements Network.* and Storage.clearDataForOrigin
// inside a page session — on the browser-level socket they answer
// "wasn't found" / "Internal error".
func flatPageSession(sess *BrowserSession) (string, error) {
	res, err := sess.Call("Target.getTargets", map[string]any{}, 8*time.Second)
	if err != nil {
		return "", err
	}
	pageID := ""
	if infos, ok := res["targetInfos"].([]any); ok {
		for _, raw := range infos {
			info, _ := raw.(map[string]any)
			if info["type"] == "page" {
				if tid, _ := info["targetId"].(string); tid != "" {
					pageID = tid
					break
				}
			}
		}
	}
	if pageID == "" {
		created, cErr := sess.Call("Target.createTarget", map[string]any{"url": "about:blank"}, 10*time.Second)
		if cErr != nil {
			return "", cErr
		}
		pageID, _ = created["targetId"].(string)
		if pageID == "" {
			return "", fmt.Errorf("createTarget returned no targetId")
		}
	}
	att, err := sess.Call("Target.attachToTarget", map[string]any{"targetId": pageID, "flatten": true}, 8*time.Second)
	if err != nil {
		return "", err
	}
	sid, _ := att["sessionId"].(string)
	if sid == "" {
		return "", fmt.Errorf("attachToTarget returned no sessionId")
	}
	return sid, nil
}

// clearSessionData wipes cookies and per-origin site data. It reports whether
// any cookie wipe succeeded, the origins cleared, and human-readable errors
// for every failed call (kept for the UI step detail and the app log).
func clearSessionData(ctx context.Context, sess *BrowserSession) (bool, []string, []string) {
	var errs []string
	var origins []string
	cookiesCleared := false

	sid, err := flatPageSession(sess)
	if err != nil {
		errs = append(errs, "page session: "+err.Error())
	} else {
		old := sess.sessionID
		sess.sessionID = sid
		defer func() { sess.sessionID = old }()

		if _, cErr := sess.Call("Network.clearBrowserCookies", map[string]any{}, 8*time.Second); cErr == nil {
			cookiesCleared = true
		} else {
			errs = append(errs, "Network.clearBrowserCookies: "+cErr.Error())
		}
		for _, origin := range GeminiCleanOrigins {
			if ctx.Err() != nil {
				errs = append(errs, "cancelled: "+ctx.Err().Error())
				break
			}
			if _, oErr := sess.Call("Storage.clearDataForOrigin", map[string]any{
				"origin":       origin,
				"storageTypes": "all",
			}, 10*time.Second); oErr == nil {
				origins = append(origins, origin)
			} else {
				errs = append(errs, origin+": "+oErr.Error())
			}
		}
	}

	// Extra browser-level cookie wipe (exposed as Storage.clearCookies on
	// modern Chrome; harmless "wasn't found" on older builds).
	if _, sErr := sess.Call("Storage.clearCookies", map[string]any{}, 8*time.Second); sErr == nil {
		cookiesCleared = true
	} else {
		errs = append(errs, "Storage.clearCookies: "+sErr.Error())
	}
	return cookiesCleared, origins, errs
}

// CleanGeminiSession wipes Google/Gemini site data in the managed browser
// profile: all profile cookies plus per-origin storage (localStorage,
// IndexedDB, caches, service workers) for GeminiCleanOrigins. It never touches
// Google account data, so chat history stored on Google's servers survives.
// The browser is left running so the caller can open Gemini in it afterwards.
func CleanGeminiSession(ctx context.Context, paths *config.Paths, proxyURL string) (*SiteCleanReport, error) {
	sess, mode, err := attachOrLaunchManagedBrowser(ctx, paths, proxyURL)
	if err != nil {
		return nil, err
	}
	defer sess.Release()

	rep := &SiteCleanReport{Browser: mode, Language: managedAcceptLanguages}
	cookies, origins, errs := clearSessionData(ctx, sess)
	rep.CookiesCleared = cookies
	rep.Origins = origins
	for _, e := range errs {
		config.DefaultLogger().Log("WARN", "unlock", "cookie clean: %s", e)
	}
	if ctx.Err() != nil {
		return rep, ctx.Err()
	}
	if !rep.CookiesCleared && len(rep.Origins) == 0 {
		return rep, fmt.Errorf("browser storage cleanup failed: %s", strings.Join(errs, "; "))
	}
	return rep, nil
}

// OpenManagedURL opens targetURL inside the managed browser, reusing an
// existing tab for the same site when one is already open. It returns the
// browser mode ("launched" or "attached").
func OpenManagedURL(ctx context.Context, paths *config.Paths, proxyURL, targetURL string) (string, error) {
	sess, mode, err := attachOrLaunchManagedBrowser(ctx, paths, proxyURL)
	if err != nil {
		return "", err
	}
	defer sess.Release()

	if res, err := sess.Call("Target.getTargets", map[string]any{}, 8*time.Second); err == nil {
		if infos, ok := res["targetInfos"].([]any); ok {
			site := siteRootOf(targetURL)
			for _, raw := range infos {
				info, _ := raw.(map[string]any)
				u, _ := info["url"].(string)
				tid, _ := info["targetId"].(string)
				if tid != "" && site != "" && strings.HasPrefix(u, site) {
					if _, err := sess.Call("Target.activateTarget", map[string]any{"targetId": tid}, 8*time.Second); err == nil {
						return mode, nil
					}
				}
			}
		}
	}
	if _, err := sess.Call("Target.createTarget", map[string]any{"url": targetURL}, 10*time.Second); err != nil {
		return mode, err
	}
	return mode, nil
}

// siteRootOf reduces an URL to its scheme://host prefix for tab matching.
func siteRootOf(raw string) string {
	i := strings.Index(raw, "://")
	if i < 0 {
		return ""
	}
	rest := raw[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	if rest == "" {
		return ""
	}
	return raw[:i+3] + rest
}
