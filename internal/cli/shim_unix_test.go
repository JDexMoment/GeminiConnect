//go:build !windows

package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
)

func TestRunAgyShimInjectsProxyEnvAndRespectsPause(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AGY_PROXY_DIR", "")
	t.Setenv(agyShimHopEnvKey, "")

	paths, err := config.ResolvePaths("")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.EnsureDir(paths.CADir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.CABundle(), []byte("test-ca"), 0o600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_agy_proxy_health" {
			w.Header().Set("X-Agy-Proxy", "1")
			w.Header().Set("X-Agy-Proxy-PID", strconv.Itoa(os.Getpid()))
			w.Header().Set("X-Agy-Proxy-Dir", config.ProxyDirTag(paths.BaseDir))
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	addrParts := strings.Split(srv.Listener.Addr().String(), ":")
	port, err := strconv.Atoi(addrParts[len(addrParts)-1])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.PortFile(), []byte(strconv.Itoa(port)), 0o600); err != nil {
		t.Fatal(err)
	}

	outFile := filepath.Join(t.TempDir(), "captured.txt")
	realAgy := filepath.Join(t.TempDir(), "agy")
	script := fmt.Sprintf(`#!/bin/sh
printf "ARGS=%%s\nHTTPS_PROXY=%%s\nSSL_CERT_FILE=%%s\nAGY_PROXY_ATTACHED=%%s\nHOP=%%s\n" "$*" "$HTTPS_PROXY" "$SSL_CERT_FILE" "$AGY_PROXY_ATTACHED" "$AGY_SHIM_HOP" > %q
exit 7
`, outFile)
	if err := os.WriteFile(realAgy, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGY_CLI_REAL_PATH", realAgy)

	// Force subprocess fallback in execRealAgy so the test process stays alive.
	origExec := syscallExecFn
	syscallExecFn = func(string, []string, []string) error { return fmt.Errorf("mock exec fallback") }
	defer func() { syscallExecFn = origExec }()

	code := runAgyShim([]string{"-p", "hello"})
	if code != 7 {
		t.Fatalf("expected exit code 7 from real agy, got %d", code)
	}
	gotBytes, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	wantProxy := fmt.Sprintf("http://127.0.0.1:%d", port)
	if !strings.Contains(got, "ARGS=-p hello\n") {
		t.Fatalf("unexpected args capture:\n%s", got)
	}
	if !strings.Contains(got, "HTTPS_PROXY="+wantProxy+"\n") {
		t.Fatalf("expected HTTPS_PROXY=%s, got:\n%s", wantProxy, got)
	}
	if !strings.Contains(got, "SSL_CERT_FILE="+paths.CABundle()+"\n") {
		t.Fatalf("expected SSL_CERT_FILE=%s, got:\n%s", paths.CABundle(), got)
	}
	if !strings.Contains(got, "AGY_PROXY_ATTACHED=1\n") || !strings.Contains(got, "HOP=1\n") {
		t.Fatalf("expected attached=1 and hop=1, got:\n%s", got)
	}

	// When proxy is explicitly paused (agyconnect down), shim must pass through without proxy env.
	if err := launcher.SetProxyPaused(paths, true); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("SSL_CERT_FILE", "")
	t.Setenv("AGY_PROXY_ATTACHED", "")
	_ = os.Remove(outFile)

	code2 := runAgyShim([]string{"--version"})
	if code2 != 7 {
		t.Fatalf("expected exit code 7 when paused, got %d", code2)
	}
	got2Bytes, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	got2 := string(got2Bytes)
	if !strings.Contains(got2, "HTTPS_PROXY=\n") || !strings.Contains(got2, "AGY_PROXY_ATTACHED=\n") {
		t.Fatalf("expected no proxy env when paused, got:\n%s", got2)
	}
}
