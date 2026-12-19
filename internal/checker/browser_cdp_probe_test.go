package checker

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestLiveCDPProbe discovers which cookie/storage clearing methods work on a
// real Chromium, on both the browser-level socket and a flat page session.
// Gated on AGY_LIVE_CDP_PORT (see browser_cdp_live_test.go).
func TestLiveCDPProbe(t *testing.T) {
	portStr := os.Getenv("AGY_LIVE_CDP_PORT")
	if portStr == "" {
		t.Skip("AGY_LIVE_CDP_PORT not set")
	}
	port, _ := strconv.Atoi(portStr)
	ctx := context.Background()
	sess, err := AttachBrowserSession(ctx, port)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	defer sess.Release()

	try := func(label string, method string, params map[string]any, timeout time.Duration) {
		res, err := sess.Call(method, params, timeout)
		if err != nil {
			t.Logf("%-70s ERR  %v", label, err)
			return
		}
		t.Logf("%-70s OK   %v", label, res)
	}

	// --- browser-level socket ---
	try("browser Browser.getVersion", "Browser.getVersion", map[string]any{}, 5*time.Second)
	try("browser Network.getAllCookies", "Network.getAllCookies", map[string]any{}, 5*time.Second)
	try("browser Network.clearBrowserCookies", "Network.clearBrowserCookies", map[string]any{}, 5*time.Second)
	try("browser Network.enable + clearBrowserCookies", "Network.enable", map[string]any{}, 5*time.Second)
	try("browser Network.clearBrowserCookies (after enable)", "Network.clearBrowserCookies", map[string]any{}, 5*time.Second)
	try("browser Storage.getCookies", "Storage.getCookies", map[string]any{}, 5*time.Second)
	try("browser Storage.clearCookies", "Storage.clearCookies", map[string]any{}, 5*time.Second)
	try("browser Storage.clearDataForOrigin no key", "Storage.clearDataForOrigin",
		map[string]any{"origin": "https://gemini.google.com", "storageTypes": "all"}, 5*time.Second)
	try("browser Storage.clearDataForOrigin with storageKey", "Storage.clearDataForOrigin",
		map[string]any{"origin": "https://gemini.google.com", "storageTypes": "all", "storageKey": "https://gemini.google.com"}, 5*time.Second)
	try("browser Storage.clearDataForOrigin cookies only", "Storage.clearDataForOrigin",
		map[string]any{"origin": "https://gemini.google.com", "storageTypes": "cookies"}, 5*time.Second)

	// --- flat page session ---
	targets, err := sess.Call("Target.getTargets", map[string]any{}, 5*time.Second)
	if err != nil {
		t.Fatalf("getTargets: %v", err)
	}
	var pageTarget string
	if infos, ok := targets["targetInfos"].([]any); ok {
		for _, raw := range infos {
			info, _ := raw.(map[string]any)
			if info["type"] == "page" {
				pageTarget, _ = info["targetId"].(string)
				break
			}
		}
	}
	if pageTarget == "" {
		t.Fatal("no page target")
	}
	att, err := sess.Call("Target.attachToTarget", map[string]any{"targetId": pageTarget, "flatten": true}, 5*time.Second)
	if err != nil {
		t.Fatalf("attachToTarget: %v", err)
	}
	sid, _ := att["sessionId"].(string)
	t.Logf("page sessionId=%s", sid)

	// Call on the page session by temporarily swapping the session id.
	oldSID := sess.sessionID
	sess.sessionID = sid
	defer func() { sess.sessionID = oldSID }()

	try("page Network.clearBrowserCookies", "Network.clearBrowserCookies", map[string]any{}, 5*time.Second)
	try("page Network.getAllCookies", "Network.getAllCookies", map[string]any{}, 5*time.Second)
	try("page Network.enable", "Network.enable", map[string]any{}, 5*time.Second)
	try("page Network.clearBrowserCookies (after enable)", "Network.clearBrowserCookies", map[string]any{}, 5*time.Second)
	try("page Storage.clearDataForOrigin", "Storage.clearDataForOrigin",
		map[string]any{"origin": "https://gemini.google.com", "storageTypes": "all"}, 5*time.Second)
	try("page Storage.clearDataForOrigin cookies", "Storage.clearDataForOrigin",
		map[string]any{"origin": "https://gemini.google.com", "storageTypes": "cookies"}, 5*time.Second)
	fmt.Println("probe done")
}
