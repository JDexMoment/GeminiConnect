package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func startUnlockTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	paths, err := config.ResolvePaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close(ctx) })
	base := strings.Split(rawURL, "/?")[0]
	return srv, base
}

func unlockDo(t *testing.T, base, token, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, base+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Agy-Token", token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	return resp.StatusCode, payload
}

func TestUnlockConfigDefaultsAndRoundTrip(t *testing.T) {
	srv, base := startUnlockTestServer(t)

	// Defaults when nothing is saved yet.
	code, cfg := unlockDo(t, base, srv.Token(), http.MethodGet, "/api/unlock/config", nil)
	if code != http.StatusOK {
		t.Fatalf("GET config = %d, want 200", code)
	}
	if cfg["clean_cookies"] != true || cfg["system_proxy"] != true || cfg["launch_antigravity"] != true {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg["subscription_url"] != "" {
		t.Fatalf("subscription_url should default to empty, got %v", cfg["subscription_url"])
	}

	// Save a subscription URL and options.
	want := map[string]any{
		"subscription_url":   "https://sub.atlasvpska.online/s/363e8fbae8d0fd306520e779a68029d1",
		"refresh_nodes":      true,
		"clean_cookies":      false,
		"system_proxy":       true,
		"launch_antigravity": false,
	}
	code, _ = unlockDo(t, base, srv.Token(), http.MethodPost, "/api/unlock/config", want)
	if code != http.StatusOK {
		t.Fatalf("POST config = %d, want 200", code)
	}

	code, cfg = unlockDo(t, base, srv.Token(), http.MethodGet, "/api/unlock/config", nil)
	if code != http.StatusOK {
		t.Fatalf("GET config after save = %d, want 200", code)
	}
	if cfg["subscription_url"] != want["subscription_url"] {
		t.Fatalf("subscription_url = %v, want %v", cfg["subscription_url"], want["subscription_url"])
	}
	if cfg["refresh_nodes"] != true {
		t.Fatalf("refresh_nodes = %v, want true", cfg["refresh_nodes"])
	}
	if cfg["clean_cookies"] != false {
		t.Fatalf("clean_cookies = %v, want false (explicit opt-out must persist)", cfg["clean_cookies"])
	}
	if cfg["launch_antigravity"] != false {
		t.Fatalf("launch_antigravity = %v, want false", cfg["launch_antigravity"])
	}

	// Invalid subscription URL is rejected.
	code, payload := unlockDo(t, base, srv.Token(), http.MethodPost, "/api/unlock/config", map[string]any{
		"subscription_url": "ftp://nope.example.com/sub",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid sub URL = %d, want 400 (%v)", code, payload)
	}
}

func TestUnlockStatusIdle(t *testing.T) {
	srv, base := startUnlockTestServer(t)
	code, st := unlockDo(t, base, srv.Token(), http.MethodGet, "/api/unlock/status", nil)
	if code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", code)
	}
	if st["state"] != "idle" {
		t.Fatalf("state = %v, want idle", st["state"])
	}
	steps, _ := st["steps"].([]any)
	if len(steps) != len(unlockStepKeys) {
		t.Fatalf("steps = %d, want %d", len(steps), len(unlockStepKeys))
	}
	first, _ := steps[0].(map[string]any)
	if first["key"] != "proxy" || first["status"] != "pending" {
		t.Fatalf("first step = %+v, want proxy/pending", first)
	}
}

func TestUnlockRunConflicts(t *testing.T) {
	srv, base := startUnlockTestServer(t)

	// Already running -> 409.
	srv.unlock.mu.Lock()
	srv.unlock.State = "running"
	srv.unlock.mu.Unlock()
	code, payload := unlockDo(t, base, srv.Token(), http.MethodPost, "/api/unlock/run", defaultUnlockConfig())
	if code != http.StatusConflict {
		t.Fatalf("run while running = %d, want 409 (%v)", code, payload)
	}
	srv.unlock.mu.Lock()
	srv.unlock.State = "idle"
	srv.unlock.mu.Unlock()

	// Manual scan in progress -> 409.
	srv.scanJob.mu.Lock()
	srv.scanJob.State = "running"
	srv.scanJob.mu.Unlock()
	code, payload = unlockDo(t, base, srv.Token(), http.MethodPost, "/api/unlock/run", defaultUnlockConfig())
	if code != http.StatusConflict {
		t.Fatalf("run during scan = %d, want 409 (%v)", code, payload)
	}
	srv.scanJob.mu.Lock()
	srv.scanJob.State = "idle"
	srv.scanJob.mu.Unlock()

	// Invalid subscription URL -> 400 (rejected before any job starts).
	code, payload = unlockDo(t, base, srv.Token(), http.MethodPost, "/api/unlock/run", map[string]any{
		"subscription_url": "javascript:alert(1)",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("run with bad sub = %d, want 400 (%v)", code, payload)
	}
}

func TestUnlockEndpointsRequireAuth(t *testing.T) {
	_, base := startUnlockTestServer(t)
	client := &http.Client{Timeout: 5 * time.Second}
	for _, path := range []string{"/api/unlock/config", "/api/unlock/status", "/api/unlock/run"} {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s = %d, want 401", path, resp.StatusCode)
		}
	}
}
