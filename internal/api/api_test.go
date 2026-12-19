package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/checker"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/testutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/updater"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

func TestMain(m *testing.M) { testutil.RunWithIsolatedAccounts(m) }

func seedDummyXray(t *testing.T, paths *config.Paths) {
	t.Helper()
	name := "xray"
	if runtime.GOOS == "windows" {
		name = "xray.exe"
	}
	if err := config.AtomicWriteFile(filepath.Join(paths.XrayBinDir(), name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestLoopbackAuthTokenAndCookie(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	// Without token -> 401
	resp, err := client.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/status = %d, want 401", resp.StatusCode)
	}

	// With X-Agy-Token -> 200 JSON
	req, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated /api/status = %d, want 200", resp.StatusCode)
	}

	// Visiting GET /?token=<tok> serves HTML without setting a host-wide cookie on 127.0.0.1.
	jar, _ := cookiejar.New(nil)
	jarClient := &http.Client{Jar: jar, Timeout: 3 * time.Second}
	resp, err = jarClient.Get(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	htmlBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(htmlBytes), "AgyConnect") {
		t.Fatalf("GET /?token= failed: %d", resp.StatusCode)
	}
	if len(resp.Cookies()) != 0 {
		t.Fatalf("expected no session cookie set on 127.0.0.1, got %+v", resp.Cookies())
	}

	// Without X-Agy-Token, /api/status remains unauthorized (origin-isolated via sessionStorage in browser).
	resp, err = jarClient.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie-less /api/status = %d, want 401", resp.StatusCode)
	}
}

func TestRemoteListenPasswordEnforcement(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())

	// Non-loopback without password -> error
	if _, err := NewServer(Options{Paths: paths, ListenAddr: "0.0.0.0:0"}); err == nil {
		t.Fatal("expected error for non-loopback listen without password")
	}

	// Non-loopback with password -> Basic Auth enforced
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "0.0.0.0:0", Password: "secret-vps-password"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	// Connect via 127.0.0.1:<port>
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	_, portPart, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	base := "http://127.0.0.1:" + portPart
	client := &http.Client{Timeout: 3 * time.Second}

	// Wrong password -> 401
	req, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
	req.SetBasicAuth("admin", "wrong")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", resp.StatusCode)
	}

	// Correct password -> 200
	req, _ = http.NewRequest(http.MethodGet, base+"/api/status", nil)
	req.SetBasicAuth("admin", "secret-vps-password")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid Basic Auth = %d, want 200", resp.StatusCode)
	}
}

func TestOverlappingScanConflict(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	seedDummyXray(t, paths)
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	srv.scanJob.mu.Lock()
	srv.scanJob.State = "running"
	srv.scanJob.mu.Unlock()

	base := strings.Split(rawURL, "/?")[0]
	req, _ := http.NewRequest(http.MethodPost, base+"/api/vpn/scan", strings.NewReader(`{"mode":"paste","input":"socks5://127.0.0.1:1080"}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("overlapping scan status = %d, want 409", resp.StatusCode)
	}
}

func TestWizardScanDefaults(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	seedDummyXray(t, paths)
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	// Start a wizard scan with invalid input so it finishes quickly while recording wizard defaults.
	req, _ := http.NewRequest(http.MethodPost, base+"/api/vpn/scan", strings.NewReader(`{"mode":"paste","input":"not-a-valid-link","wizard":true}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("wizard /api/vpn/scan = %d, want 202", resp.StatusCode)
	}

	reqStatus, _ := http.NewRequest(http.MethodGet, base+"/api/vpn/scan/status", nil)
	reqStatus.Header.Set("X-Agy-Token", srv.Token())
	sResp, err := client.Do(reqStatus)
	if err != nil {
		t.Fatal(err)
	}
	defer sResp.Body.Close()
	var statusBody map[string]any
	if err := json.NewDecoder(sResp.Body).Decode(&statusBody); err != nil {
		t.Fatal(err)
	}
	if int(statusBody["target_ok"].(float64)) != 10 {
		t.Fatalf("target_ok = %v, want 10", statusBody["target_ok"])
	}
	if int(statusBody["benchmark_top_n"].(float64)) != 3 {
		t.Fatalf("benchmark_top_n = %v, want 3", statusBody["benchmark_top_n"])
	}
}

func TestServiceEndpointsAndStatus(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	reqStatus, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
	reqStatus.Header.Set("X-Agy-Token", srv.Token())
	resp, err := client.Do(reqStatus)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/status = %d, want 200", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["service"].(map[string]any); !ok {
		t.Fatalf("expected service object in /api/status, got %T", body["service"])
	}

	for _, ep := range []string{"/api/service/enable", "/api/service/disable"} {
		req, _ := http.NewRequest(http.MethodGet, base+ep, nil)
		req.Header.Set("X-Agy-Token", srv.Token())
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s = %d, want 405", ep, r.StatusCode)
		}
	}
}

func TestVPNRequiresXrayAndUpload(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	// Without xray installed, direct socks5:// scan succeeds (202), while vless:// scan and empty /api/vpn/connect return 412.
	reqDirect, _ := http.NewRequest(http.MethodPost, base+"/api/vpn/scan", strings.NewReader(`{"mode":"paste","input":"socks5://127.0.0.1:1080"}`))
	reqDirect.Header.Set("X-Agy-Token", srv.Token())
	reqDirect.Header.Set("Content-Type", "application/json")
	respDirect, err := client.Do(reqDirect)
	if err != nil {
		t.Fatal(err)
	}
	respDirect.Body.Close()
	if respDirect.StatusCode != http.StatusAccepted {
		t.Fatalf("/api/vpn/scan direct socks5 without xray = %d, want 202", respDirect.StatusCode)
	}
	// Stop the direct scan job before continuing.
	stopReq, _ := http.NewRequest(http.MethodPost, base+"/api/vpn/scan/stop", nil)
	stopReq.Header.Set("X-Agy-Token", srv.Token())
	if stopResp, err := client.Do(stopReq); err == nil {
		stopResp.Body.Close()
	}

	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/vpn/scan", `{"mode":"paste","input":"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443#test"}`},
		{"/api/vpn/connect", `{}`},
	} {
		req, _ := http.NewRequest(http.MethodPost, base+tc.path, strings.NewReader(tc.body))
		req.Header.Set("X-Agy-Token", srv.Token())
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusPreconditionFailed {
			t.Fatalf("%s without xray = %d, want 412", tc.path, resp.StatusCode)
		}
	}

	// Reject a shell script upload via /api/xray/upload (must have valid binary header).
	var badBody bytes.Buffer
	badMW := multipart.NewWriter(&badBody)
	badFW, err := badMW.CreateFormFile("file", "xray")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = badFW.Write([]byte("#!/bin/sh\nexit 0\n"))
	_ = badMW.Close()

	badReq, _ := http.NewRequest(http.MethodPost, base+"/api/xray/upload", &badBody)
	badReq.Header.Set("X-Agy-Token", srv.Token())
	badReq.Header.Set("Content-Type", badMW.FormDataContentType())
	badResp, err := client.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("/api/xray/upload shell script status = %d, want 400", badResp.StatusCode)
	}

	// Upload a raw xray binary with valid platform header via /api/xray/upload.
	var hdr []byte
	switch runtime.GOOS {
	case "windows":
		hdr = []byte{'M', 'Z', 0x90, 0x00}
	case "darwin":
		hdr = []byte{0xcf, 0xfa, 0xed, 0xfe}
	default:
		hdr = []byte{0x7f, 'E', 'L', 'F'}
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "xray")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(append(hdr, []byte("xray-bin-payload")...))
	_ = mw.Close()

	upReq, _ := http.NewRequest(http.MethodPost, base+"/api/xray/upload", &body)
	upReq.Header.Set("X-Agy-Token", srv.Token())
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upResp, err := client.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusOK {
		t.Fatalf("/api/xray/upload status = %d, want 200", upResp.StatusCode)
	}
}

func TestUpdateApplySignalsRestart(t *testing.T) {
	checkStagedUpdateApply(t, false)
}

func TestUpdateApplyPreservesExecutableIfServerStopsDuringSelfTest(t *testing.T) {
	checkStagedUpdateApply(t, true)
}

func checkStagedUpdateApply(t *testing.T, stopDuringSelfTest bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	paths, _ := config.ResolvePaths(t.TempDir())
	targetExe := filepath.Join(t.TempDir(), "agyconnect")
	if err := os.WriteFile(targetExe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var hdr []byte
	switch runtime.GOOS {
	case "windows":
		hdr = []byte{'M', 'Z', 0x90, 0x00}
	case "darwin":
		hdr = []byte{0xcf, 0xfa, 0xed, 0xfe}
	default:
		hdr = []byte{0x7f, 'E', 'L', 'F'}
	}
	newBin := append(hdr, []byte("new-binary")...)
	stagedDir := filepath.Join(paths.BaseDir, "staged_update")
	stagedBin := filepath.Join(stagedDir, "agyconnect")
	if err := config.AtomicWriteFile(stagedBin, newBin, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(newBin)
	sumHex := hex.EncodeToString(sum[:])

	relManifest := updater.ReleaseManifest{
		SchemaVersion: 1,
		Channel:       updater.ChannelStable,
		Version:       "v9.9.9",
		PublishedAt:   time.Now().UTC().Format(time.RFC3339),
		Artifacts: map[string]updater.ArtifactMeta{
			runtime.GOOS + "/" + runtime.GOARCH: {
				URL:       "https://github.com/javadSharifi/AgyConnect/releases/download/v9.9.9/agyconnect",
				SizeBytes: int64(len(newBin)),
				SHA256:    sumHex,
				Format:    "bin",
			},
		},
	}
	rawRel, _ := json.Marshal(relManifest)
	sigRel := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, rawRel))
	sm := updater.StageManifest{
		Version:      "v9.9.9",
		AssetURL:     "https://github.com/javadSharifi/AgyConnect/releases/download/v9.9.9/agyconnect",
		BinarySHA256: sumHex,
		StagedPath:   stagedBin,
		ManifestRaw:  rawRel,
		ManifestSig:  sigRel,
	}
	manifestBytes, _ := json.Marshal(sm)
	if err := config.AtomicWriteFile(filepath.Join(stagedDir, "staged_update.json"), manifestBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	restartCh := make(chan struct{}, 1)
	srv, err := NewServer(Options{
		Paths:            paths,
		ListenAddr:       "127.0.0.1:0",
		ExePath:          targetExe,
		RestartCh:        restartCh,
		UpdatePublicKeys: []ed25519.PublicKey{pub},
		UpdateSelfTestFn: func(context.Context, string, string) error {
			if stopDuringSelfTest {
				cancel()
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.latestUpdate = &updater.UpdateInfo{
		Status:            "ok",
		Current:           "v2.0.0",
		Latest:            "v9.9.9",
		Channel:           updater.ChannelStable,
		AssetURL:          sm.AssetURL,
		ExpectedSHA256:    sumHex,
		SizeBytes:         int64(len(newBin)),
		Format:            "bin",
		ManifestRaw:       rawRel,
		ManifestSig:       sigRel,
		SignatureVerified: true,
		UpdateAvailable:   true,
	}
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(context.Background())

	base := strings.Split(rawURL, "/?")[0]
	req, _ := http.NewRequest(http.MethodPost, base+"/api/update/apply", strings.NewReader(`{"latest":"v9.9.9"}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if stopDuringSelfTest {
		if resp.StatusCode == http.StatusOK {
			t.Error("canceled update reported success")
		}
		gotBin, err := os.ReadFile(targetExe)
		if err != nil || string(gotBin) != "old-binary" {
			t.Fatalf("canceled update replaced the executable (err=%v)", err)
		}
		return
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/update/apply = %d, want 200", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["restarting"] != true {
		t.Fatalf("unexpected response: %+v", out)
	}
	gotBin, err := os.ReadFile(targetExe)
	if err != nil || !bytes.Equal(gotBin, newBin) {
		t.Fatalf("targetExe content = %q (err=%v), want %q", string(gotBin), err, string(newBin))
	}
	select {
	case <-restartCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected RestartCh to be signaled after /api/update/apply")
	}
	if got := os.Getenv("AGY_RESTART_TOKEN"); got != "" {
		t.Fatalf("expected AGY_RESTART_TOKEN not to be set in process env, got %q", got)
	}
}

func TestHandleUpdateApply_RejectsUntrustedURL(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	req, _ := http.NewRequest(http.MethodPost, base+"/api/update/apply", strings.NewReader(`{"latest":"v9.9.9","asset_url":"https://evil.example/bin"}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("/api/update/apply with evil URL = %d, want 403", resp.StatusCode)
	}
}

func TestServerVerifyReady_SuccessAndFailure(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := srv.VerifyReady(ctx, 2*time.Second); err != nil {
		t.Fatalf("VerifyReady on live server failed: %v", err)
	}
	if err := srv.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := srv.VerifyReady(ctx, 300*time.Millisecond); err == nil {
		t.Fatal("expected VerifyReady to fail after server Close")
	}
}

func TestHandleUpdateApply_RejectsWithoutServerCheckAndMismatches(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	paths, _ := config.ResolvePaths(t.TempDir())
	targetExe := filepath.Join(t.TempDir(), "agyconnect")
	_ = os.WriteFile(targetExe, []byte("old-binary"), 0o755)

	// Even with a valid signed staged_update.json on disk, /api/update/apply must fail 403
	// if /api/update/check has not established a trusted server-side latestUpdate.
	stagedDir := filepath.Join(paths.BaseDir, "staged_update")
	stagedBin := filepath.Join(stagedDir, "agyconnect")
	newBin := []byte{0x7f, 'E', 'L', 'F', 'n', 'e', 'w'}
	_ = config.AtomicWriteFile(stagedBin, newBin, 0o755)
	sum := sha256.Sum256(newBin)
	sumHex := hex.EncodeToString(sum[:])
	relManifest := updater.ReleaseManifest{
		SchemaVersion: 1,
		Channel:       updater.ChannelStable,
		Version:       "v9.9.9",
		PublishedAt:   time.Now().UTC().Format(time.RFC3339),
		Artifacts: map[string]updater.ArtifactMeta{
			runtime.GOOS + "/" + runtime.GOARCH: {
				URL:       "https://github.com/javadSharifi/AgyConnect/releases/download/v9.9.9/agyconnect",
				SizeBytes: int64(len(newBin)),
				SHA256:    sumHex,
				Format:    "bin",
			},
		},
	}
	rawRel, _ := json.Marshal(relManifest)
	sigRel := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, rawRel))
	smBytes, _ := json.Marshal(updater.StageManifest{
		Version:      "v9.9.9",
		AssetURL:     "https://github.com/javadSharifi/AgyConnect/releases/download/v9.9.9/agyconnect",
		BinarySHA256: sumHex,
		StagedPath:   stagedBin,
		ManifestRaw:  rawRel,
		ManifestSig:  sigRel,
	})
	_ = config.AtomicWriteFile(filepath.Join(stagedDir, "staged_update.json"), smBytes, 0o600)

	srv, err := NewServer(Options{
		Paths:            paths,
		ListenAddr:       "127.0.0.1:0",
		ExePath:          targetExe,
		UpdatePublicKeys: []ed25519.PublicKey{pub},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	// 1. No latestUpdate -> 403 Forbidden
	req, _ := http.NewRequest(http.MethodPost, base+"/api/update/apply", strings.NewReader(`{"latest":"v9.9.9"}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("/api/update/apply without check = %d, want 403", resp.StatusCode)
	}

	// 2. With latestUpdate set, mismatched version or sha256 -> 403 Forbidden
	srv.updateMu.Lock()
	srv.latestUpdate = &updater.UpdateInfo{
		Status:            "ok",
		Current:           "v2.0.0",
		Latest:            "v9.9.9",
		AssetURL:          "https://github.com/javadSharifi/AgyConnect/releases/download/v9.9.9/agyconnect",
		ExpectedSHA256:    sumHex,
		ManifestRaw:       rawRel,
		ManifestSig:       sigRel,
		SignatureVerified: true,
		UpdateAvailable:   true,
	}
	srv.updateMu.Unlock()

	for _, body := range []string{
		`{"latest":"v9.9.8"}`,
		`{"latest":"v9.9.9","expected_sha256":"` + strings.Repeat("0", 64) + `"}`,
		`{"latest":"v9.9.9","manifest_sig":"tampered"}`,
	} {
		req2, _ := http.NewRequest(http.MethodPost, base+"/api/update/apply", strings.NewReader(body))
		req2.Header.Set("X-Agy-Token", srv.Token())
		req2.Header.Set("Content-Type", "application/json")
		resp2, err := client.Do(req2)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp2.Body.Close()
		if resp2.StatusCode != http.StatusForbidden {
			t.Fatalf("/api/update/apply with %s = %d, want 403", body, resp2.StatusCode)
		}
	}
}

func TestHandleInstallXray_ConflictWhenActive(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	if !srv.tryBeginXrayInstall("downloading") {
		t.Fatal("expected initial tryBeginXrayInstall to succeed")
	}
	defer srv.setXrayInstallState(xrayInstallState{Active: false})

	base := strings.Split(rawURL, "/?")[0]
	req, _ := http.NewRequest(http.MethodPost, base+"/api/xray/install", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("/api/xray/install while active = %d, want 409", resp.StatusCode)
	}
}

func TestAuthMiddleware_RejectsCrossPortCSRF(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	req, _ := http.NewRequest(http.MethodPost, base+"/api/shutdown", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: srv.Token()})
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-port POST with session cookie = %d, want 403", resp.StatusCode)
	}
}

func TestVPNScanRejectsEmptyPasteAndDoesNotReadLocalFile(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	seedDummyXray(t, paths)
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	base := strings.Split(rawURL, "/?")[0]

	req, _ := http.NewRequest(http.MethodPost, base+"/api/vpn/scan", strings.NewReader(`{"mode":"paste","input":"   "}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("X-Agy-Requested-With", "1")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty paste scan = %d, want 400", resp.StatusCode)
	}

	// Passing a local file path in paste mode must NOT read the file from disk.
	secretFile := filepath.Join(t.TempDir(), "secret.txt")
	_ = os.WriteFile(secretFile, []byte("vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443#Leak"), 0o600)
	got, err := checker.LoadInputTextWithOptions(ctx, secretFile, "", secretFile, nil, "", paths, false, false)
	if err != nil {
		t.Fatalf("LoadInputTextWithOptions: %v", err)
	}
	if strings.Contains(got, "vless://") {
		t.Fatalf("expected allowFilePath=false not to read %s, got %q", secretFile, got)
	}
}

func TestAccountsSaveAndAddFinishDoNotLeakTokens(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	paths, err := config.ResolvePaths(filepath.Join(base, "agy-proxy"))
	if err != nil {
		t.Fatal(err)
	}
	locator := accounts.NewStoreLocator(home)
	mgr, err := accounts.NewManager(paths, locator, noopKeyring{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	secretRefresh := "rt-secret-must-not-leak"
	cred := `{"refresh_token":"` + secretRefresh + `","email":"leaktest@example.com"}`
	if err := mgr.ApplyLiveState(accounts.LiveState{
		Files: map[string]string{
			"cliToken": cred,
		},
	}, true); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(Options{
		Paths:       paths,
		AccountsMgr: mgr,
		ListenAddr:  "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	baseURL := strings.TrimRight(strings.Split(rawURL, "/?")[0], "/")

	for _, endpoint := range []string{"/api/accounts/save", "/api/accounts/add/finish"} {
		req, _ := http.NewRequest(http.MethodPost, baseURL+endpoint, strings.NewReader(`{"name":"leak-check"}`))
		req.Header.Set("X-Agy-Token", srv.Token())
		req.Header.Set("X-Agy-Requested-With", "1")
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want 200 (%s)", endpoint, resp.StatusCode, string(bodyBytes))
		}
		body := string(bodyBytes)
		for _, forbidden := range []string{secretRefresh, `"refresh_token"`, `"keyring"`, `"dbs"`, `"app_storage"`} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("BUG-01 regression: %s leaked %s in response: %s", endpoint, forbidden, body)
			}
		}
	}
}

func TestUploadXrayBlockedInRemoteMode(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "0.0.0.0:0",
		Password:   "supersecret",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	baseURL := strings.TrimRight(strings.Split(rawURL, "/?")[0], "/")

	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/xray/upload", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("X-Agy-Requested-With", "1")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("/api/xray/upload in remote mode = %d, want 403", resp.StatusCode)
	}
}

func TestRootHandlerSecurityHeaders(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options: DENY, got %q", resp.Header.Get("X-Frame-Options"))
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing Referrer-Policy: no-referrer, got %q", resp.Header.Get("Referrer-Policy"))
	}
	if resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing Content-Security-Policy header")
	}
}

func TestScanLinkNeedsXray_MultiLineAndDirectHTTP(t *testing.T) {
	if scanLinkNeedsXray("socks5://1.2.3.4:1080") {
		t.Fatal("direct socks5 should not need xray")
	}
	if scanLinkNeedsXray("http://1.2.3.4:8080") {
		t.Fatal("direct http proxy should not need xray")
	}
	if !scanLinkNeedsXray("https://sub.example.com/sub") {
		t.Fatal("https subscription URL should need xray")
	}
	if !scanLinkNeedsXray("http://sub.example.com/api/v1/sub?token=abc") {
		t.Fatal("http subscription URL with path/query should need xray")
	}

	// Verify /api/vpn/scan rejects multi-line paste containing socks5 + https subscription when xray is missing.
	paths, _ := config.ResolvePaths(t.TempDir())
	t.Setenv("PATH", "")
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	baseURL := strings.TrimRight(strings.Split(rawURL, "/?")[0], "/")

	body := `{"mode":"paste","input":"socks5://1.2.3.4:1080\nhttps://sub.example.com/sub"}`
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/vpn/scan", strings.NewReader(body))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("X-Agy-Requested-With", "1")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("/api/vpn/scan with multi-line subscription and no xray = %d, want 412", resp.StatusCode)
	}
}

func TestServerClose_DoesNotClobberOverwrittenUIURL(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	uiPath := filepath.Join(paths.BaseDir, "ui.url")
	if b, err := os.ReadFile(uiPath); err != nil || strings.TrimSpace(string(b)) != rawURL {
		t.Fatalf("expected ui.url=%q, got %q (err=%v)", rawURL, string(b), err)
	}

	// Simulate a newer instance overwriting ui.url before the old server closes.
	newerURL := "http://127.0.0.1:9999/?token=newer"
	if err := os.WriteFile(uiPath, []byte(newerURL), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := srv.Close(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(uiPath)
	if err != nil {
		t.Fatalf("ui.url should be preserved when overwritten by newer instance: %v", err)
	}
	if strings.TrimSpace(string(b)) != newerURL {
		t.Fatalf("ui.url content = %q, want %q", string(b), newerURL)
	}
}

func TestRedactLogLines(t *testing.T) {
	in := []string{
		"Authorization: Bearer eyJsecretTokenPayload.abcdef123456.sigXYZ",
		"oauth token ya29.a0AfH6SM_secret_access_token",
		"refresh=1//0gSecretRefreshToken_123",
		"secret=GOCSPX-abcdef1234567890abcdef",
		"keyring=go-keyring-base64:c2VjcmV0LWtleXJpbmctZGF0YQ==",
		"url=http://127.0.0.1:8990/?token=deadbeefcafe&foo=bar",
		`json={"access_token":"tok123","client_secret":"sec456"}`,
		"X-Agy-Token: supersecrettoken",
		"jwt=eyJhbGciOiJIUzI1NiJ9.eyJlbWFpbCI6ImFAZ21haWwuY29tIn0.sig1234567890",
		`json={"accessToken":"camelCaseFixture","refresh_token":"prefix\"suffixFixture","X-Agy-Token":"quotedHeaderFixture","status":"ok"}`,
	}
	out := redactLogLines(in)
	secrets := []string{
		"eyJsecretTokenPayload",
		"a0AfH6SM_secret_access_token",
		"0gSecretRefreshToken_123",
		"abcdef1234567890abcdef",
		"c2VjcmV0LWtleXJpbmctZGF0YQ==",
		"deadbeefcafe",
		"tok123",
		"sec456",
		"supersecrettoken",
		"eyJhbGciOiJIUzI1NiJ9",
		"camelCaseFixture",
		"suffixFixture",
		"quotedHeaderFixture",
	}
	joined := strings.Join(out, "\n")
	for _, s := range secrets {
		if strings.Contains(joined, s) {
			t.Fatalf("secret %q leaked in redacted output:\n%s", s, joined)
		}
	}
	if !strings.Contains(out[5], "?token=[REDACTED]&foo=bar") {
		t.Fatalf("unexpected URL token redaction: %q", out[5])
	}
	var redacted map[string]string
	if err := json.Unmarshal([]byte(strings.TrimPrefix(out[9], "json=")), &redacted); err != nil || redacted["status"] != "ok" {
		t.Fatalf("redaction damaged the rest of the JSON log line (err=%v)", err)
	}
}

func TestGoogleDiagnostics_MethodPostOnly(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	base := strings.Split(rawURL, "/?")[0]

	req, _ := http.NewRequest(http.MethodGet, base+"/api/diagnostics/google", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/diagnostics/google = %d, want 405", resp.StatusCode)
	}
}

func TestVPNScanAndSwitch_ValidateBeforeXray(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/vpn/scan", `{"mode":"paste","input":"   "}`},
		{"/api/vpn/scan", `{"mode":"bogus"}`},
		{"/api/vpn/switch", `{"index":99}`},
	} {
		req, _ := http.NewRequest(http.MethodPost, base+tc.path, strings.NewReader(tc.body))
		req.Header.Set("X-Agy-Token", srv.Token())
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s %s = %d, want 400 before xray check", tc.path, tc.body, resp.StatusCode)
		}
	}
}

type failingDaemonCtrl struct{}

func (failingDaemonCtrl) FindHealthyPort(int) int { return 0 }
func (failingDaemonCtrl) RestartProxy(int) (int, error) {
	return 0, fmt.Errorf("mock daemon restart failure")
}

func TestVPNConnect_RollbackOnSyncFailure(t *testing.T) {
	checkVPNSelectionRollback(t, "/api/vpn/connect", `{}`, -1, http.StatusInternalServerError)
}

func TestVPNSwitch_RollbackOnSyncFailure(t *testing.T) {
	checkVPNSelectionRollback(t, "/api/vpn/switch", `{"index":1}`, 0, http.StatusBadRequest)
}

func checkVPNSelectionRollback(t *testing.T, endpoint, body string, originalIndex, wantStatus int) {
	t.Helper()
	paths, _ := config.ResolvePaths(t.TempDir())
	if err := vpn.UpdateVPNState(context.Background(), paths, func(st *vpn.VPNState) (bool, error) {
		st.Enabled = false
		st.ActiveIndex = originalIndex
		st.Servers = []vpn.ServerEntry{
			{Name: "s1", Protocol: "socks", Link: "socks5://127.0.0.1:1080"},
			{Name: "s2", Protocol: "socks", Link: "socks5://127.0.0.1:1081"},
		}
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "127.0.0.1:0",
		DaemonCtrl: failingDaemonCtrl{},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	base := strings.Split(rawURL, "/?")[0]

	req, _ := http.NewRequest(http.MethodPost, base+endpoint, strings.NewReader(body))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s status = %d, want %d", endpoint, resp.StatusCode, wantStatus)
	}
	st, err := vpn.LoadVPNState(paths)
	if err != nil {
		t.Fatal(err)
	}
	if st.Enabled || st.ActiveIndex != originalIndex {
		t.Fatalf("failed request changed saved VPN selection to enabled=%v index=%d", st.Enabled, st.ActiveIndex)
	}
}

func TestRemoteAuthRateLimit_EvictsOldestWithoutFullWipe(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{
		Paths:      paths,
		ListenAddr: "0.0.0.0:0",
		Password:   "secret-pass",
	})
	if err != nil {
		t.Fatal(err)
	}
	attacker := "198.51.100.1"
	for i := 0; i < 5; i++ {
		srv.recordRemoteAuthFailure(attacker)
	}
	if !srv.isRemoteAuthRateLimited(attacker) {
		t.Fatal("expected attacker IP to be rate limited initially")
	}
	// Backdate a pool of distinct IPs, then push past 2048 so eviction runs.
	srv.authMu.Lock()
	oldTime := time.Now().Add(-30 * time.Second)
	for i := 0; i < 2045; i++ {
		ip := fmt.Sprintf("203.0.%d.%d", i/256, i%256)
		srv.authFailures[ip] = []time.Time{oldTime}
	}
	srv.authMu.Unlock()

	srv.recordRemoteAuthFailure("203.0.99.99")
	if !srv.isRemoteAuthRateLimited(attacker) {
		t.Fatal("expected recent attacker IP to remain rate-limited after oldest-entry eviction")
	}
}

type switchMockApp struct {
	running bool
	quits   int
}

func (a *switchMockApp) IsRunning() bool         { return a.running }
func (a *switchMockApp) Quit(time.Duration) bool { a.quits++; a.running = false; return true }
func (a *switchMockApp) Relaunch(bool) error     { a.running = true; return nil }

type noopKeyring struct{}

func (noopKeyring) Kind() string          { return "noop" }
func (noopKeyring) Available() bool       { return false }
func (noopKeyring) Read() (string, error) { return "", nil }
func (noopKeyring) Write(string) error    { return nil }
func (noopKeyring) Delete() error         { return nil }

func TestAccountsSwitch_DefaultsRestartTrue(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGY_HOME", home)
	paths, _ := config.ResolvePaths(filepath.Join(t.TempDir(), "agy"))

	app := &switchMockApp{running: true}
	mgr, err := accounts.NewManager(paths, accounts.NewStoreLocator(home), noopKeyring{}, app)
	if err != nil {
		t.Fatal(err)
	}
	credPath := filepath.Join(home, ".gemini", "oauth_creds.json")
	if err := os.MkdirAll(filepath.Dir(credPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credPath, []byte(`{"refresh_token":"rt-1","email":"one@example.com"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(Options{
		Paths:       paths,
		ListenAddr:  "127.0.0.1:0",
		AccountsMgr: mgr,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)
	base := strings.Split(rawURL, "/?")[0]

	// Omitting "restart" must default to true (Quit + Relaunch) rather than false.
	req, _ := http.NewRequest(http.MethodPost, base+"/api/accounts/switch", strings.NewReader(`{"name":"one"}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/accounts/switch status = %d, want 200", resp.StatusCode)
	}
	var out accounts.SwitchResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.Restarted || app.quits != 1 {
		t.Fatalf("expected omitted restart to default true, got out=%+v quits=%d", out, app.quits)
	}
}

func TestStatusIncludesAppAttachFields(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	req, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/status = %d, want 200", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["app_attached"]; !ok {
		t.Fatalf("expected app_attached field in /api/status response: %+v", body)
	}
	if _, ok := body["unattached_pids"]; !ok {
		t.Fatalf("expected unattached_pids field in /api/status response: %+v", body)
	}
}

func TestTrafficEndpointsLifecycle(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	srv, err := NewServer(Options{Paths: paths, ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(ctx)

	base := strings.Split(rawURL, "/?")[0]
	client := &http.Client{Timeout: 3 * time.Second}

	// Pause capture via toggle
	req, _ := http.NewRequest(http.MethodPost, base+"/api/traffic/toggle", strings.NewReader(`{"paused":true}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var tog map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&tog)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || tog["paused"] != true || tog["enabled"] != nil {
		t.Fatalf("unexpected toggle response: status=%d body=%+v", resp.StatusCode, tog)
	}

	// Resume capture
	req, _ = http.NewRequest(http.MethodPost, base+"/api/traffic/toggle", strings.NewReader(`{"paused":false}`))
	req.Header.Set("X-Agy-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var resumed map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&resumed); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resumed["paused"] != false || resumed["enabled"] != nil {
		t.Fatalf("unexpected resume response: status=%d body=%+v", resp.StatusCode, resumed)
	}
	resp.Body.Close()

	// GET /api/traffic
	req, _ = http.NewRequest(http.MethodGet, base+"/api/traffic?limit=10", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || list["paused"] != false || list["enabled"] != nil {
		t.Fatalf("unexpected /api/traffic response: status=%d body=%+v", resp.StatusCode, list)
	}
	if entries, ok := list["entries"].([]any); !ok || len(entries) != 0 {
		t.Fatalf("expected empty JSON array for entries, got %#v", list["entries"])
	}

	// DELETE /api/traffic
	req, _ = http.NewRequest(http.MethodDelete, base+"/api/traffic", nil)
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/traffic = %d, want 200", resp.StatusCode)
	}
}

func TestCliExecFallbackCmdForOS(t *testing.T) {
	notFound := func(string) (string, error) { return "", os.ErrNotExist }
	found := func(string) (string, error) { return "/usr/local/bin/agyconnect", nil }

	cases := []struct {
		name     string
		exe      string
		goos     string
		lookPath func(string) (string, error)
		want     string
	}{
		{"in path", `/tmp/agyconnect`, "darwin", found, "agyconnect exec -- agy"},
		{"empty exe", "", "linux", notFound, "agyconnect exec -- agy"},
		{"windows spaces", `C:\Program Files\AgyConnect\agyconnect.exe`, "windows", notFound, `"C:\Program Files\AgyConnect\agyconnect.exe" exec -- agy`},
		{"windows simple", `C:\AgyConnect\agyconnect.exe`, "windows", notFound, `C:\AgyConnect\agyconnect.exe exec -- agy`},
		{"posix spaces and dollar", `/Applications/My $App/agyconnect`, "darwin", notFound, `'/Applications/My $App/agyconnect' exec -- agy`},
		{"posix single quote", `/tmp/bob's/agyconnect`, "linux", notFound, `'/tmp/bob'\''s/agyconnect' exec -- agy`},
		{"posix simple", `/opt/agyconnect`, "linux", notFound, `/opt/agyconnect exec -- agy`},
	}
	for _, tc := range cases {
		if got := cliExecFallbackCmdForOS(tc.exe, tc.goos, tc.lookPath); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	psGot := cliExecPowerShellCmdForOS(`C:\Program Files\AgyConnect\agyconnect.exe`, "windows", notFound)
	psWant := `& "C:\Program Files\AgyConnect\agyconnect.exe" exec -- agy`
	if psGot != psWant {
		t.Errorf("windows powershell fallback: got %q, want %q", psGot, psWant)
	}
}
