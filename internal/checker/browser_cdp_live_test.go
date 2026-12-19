package checker

import (
	"context"
	"os"
	"strconv"
	"testing"
)

// TestLiveCDPRoundTrip exercises the exact CDP calls used by CleanGeminiSession
// against a real Chromium. Gated on AGY_LIVE_CDP_PORT so CI (no browser) skips
// it; run manually with a browser started on that port:
//
//	chromium --headless=new --remote-debugging-port=9333 --user-data-dir=/tmp/p about:blank
//	AGY_LIVE_CDP_PORT=9333 go test ./internal/checker -run 'TestLiveCDP' -v
func TestLiveCDPRoundTrip(t *testing.T) {
	portStr := os.Getenv("AGY_LIVE_CDP_PORT")
	if portStr == "" {
		t.Skip("AGY_LIVE_CDP_PORT not set")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("bad port %q", portStr)
	}
	ctx := context.Background()

	sess, err := AttachBrowserSession(ctx, port)
	if err != nil {
		t.Fatalf("AttachBrowserSession: %v", err)
	}
	defer sess.Release()

	cookies, origins, errs := clearSessionData(ctx, sess)
	for _, e := range errs {
		t.Logf("clear error: %s", e)
	}
	if !cookies && len(origins) == 0 {
		t.Fatalf("clearSessionData failed entirely: %v", errs)
	}
	if len(origins) != len(GeminiCleanOrigins) {
		t.Errorf("cleared %d origins, want %d", len(origins), len(GeminiCleanOrigins))
	}
	if !cookies {
		t.Error("cookie wipe did not succeed")
	}
}
