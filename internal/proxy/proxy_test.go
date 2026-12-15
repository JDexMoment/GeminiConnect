package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/ca"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
)

type mockNotifier struct {
	successes atomic.Int32
	failures  atomic.Int32
	blocked   atomic.Int32
}

func (m *mockNotifier) NoteSuccess()       { m.successes.Add(1) }
func (m *mockNotifier) NoteFailure(string) { m.failures.Add(1) }
func (m *mockNotifier) NoteBlocked(string) { m.blocked.Add(1) }

type mockControl struct{}

func (m *mockControl) VPNStatus() any { return map[string]any{"enabled": false} }
func (m *mockControl) VPNReload() any { return map[string]any{"reloaded": true} }

func startTestProxy(t *testing.T, opts Options) (*Server, *ca.Manager) {
	t.Helper()
	paths, err := config.ResolvePaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	caMgr, err := ca.NewManager(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := caMgr.EnsureCA(); err != nil {
		t.Fatal(err)
	}

	opts.Paths = paths
	if opts.PreferredPort == 0 {
		opts.PreferredPort = 19000
	}
	srv, err := NewServer(caMgr, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, caMgr
}

func TestControlEndpointsAndHealth(t *testing.T) {
	srv, _ := startTestProxy(t, Options{ControlHandler: &mockControl{}})
	base := fmt.Sprintf("http://127.0.0.1:%d", srv.Port())
	client := &http.Client{Timeout: 3 * time.Second}

	// Health check
	resp, err := client.Get(base + "/_agy_proxy_health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-Agy-Proxy") != "1" || string(body) != "ok" {
		t.Fatalf("unexpected health response: %d %v %q", resp.StatusCode, resp.Header, body)
	}

	// GET /_agy_vpn_reload -> 405
	resp, err = client.Get(base + "/_agy_vpn_reload")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /_agy_vpn_reload = %d, want 405", resp.StatusCode)
	}

	// Bad Host -> 400
	req, _ := http.NewRequest(http.MethodPost, base+"/_agy_vpn_reload", nil)
	req.Host = "evil.com"
	req.Header.Set("X-Agy-Token", srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad Host status = %d, want 400", resp.StatusCode)
	}

	// Missing/wrong token -> 403
	req, _ = http.NewRequest(http.MethodGet, base+"/_agy_vpn_status", nil)
	req.Header.Set("X-Agy-Token", "wrong")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong token status = %d, want 403", resp.StatusCode)
	}

	// Valid GET /_agy_vpn_status & POST /_agy_vpn_reload -> 200 JSON
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/_agy_vpn_status"},
		{http.MethodPost, "/_agy_vpn_reload"},
	} {
		r, _ := http.NewRequest(tc.method, base+tc.path, nil)
		r.Header.Set("X-Agy-Token", srv.Token())
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || resp.Header.Get("X-Agy-Proxy") != "1" {
			t.Fatalf("%s %s = %d, body=%q", tc.method, tc.path, resp.StatusCode, b)
		}
	}
}

func TestSelectiveMITMRewriteAnd403And413(t *testing.T) {
	var mode atomic.Value
	mode.Store("plain")

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := mode.Load().(string)
		if m == "403" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"blocked"}`)
			return
		}
		payload := []byte(`{"tier":"pro","ineligibleTiers":["x"],"ineligible_tiers":["y"]}`)
		w.Header().Set("Content-Type", "application/json")
		switch m {
		case "gzip":
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			_, _ = gz.Write(payload)
			_ = gz.Close()
		case "deflate":
			w.Header().Set("Content-Encoding", "deflate")
			zw := zlib.NewWriter(w)
			_, _ = zw.Write(payload)
			_ = zw.Close()
		default:
			_, _ = w.Write(payload)
		}
	}))
	defer upstream.Close()

	upRoots := x509.NewCertPool()
	upRoots.AddCert(upstream.Certificate())

	notifier := &mockNotifier{}
	srv, caMgr := startTestProxy(t, Options{
		InterceptHosts:    map[string]bool{"127.0.0.1": true},
		InterceptAnyPort:  true,
		UpstreamTLSConfig: &tls.Config{RootCAs: upRoots, MinVersion: tls.VersionTLS12},
		VPNNotifier:       notifier,
	})

	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", srv.Port()))
	caPool := x509.NewCertPool()
	caPool.AddCert(caMgr.CACert())

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(proxyURL),
			TLSClientConfig: &tls.Config{RootCAs: caPool, MinVersion: tls.VersionTLS12},
		},
	}

	for _, enc := range []string{"plain", "gzip", "deflate"} {
		mode.Store(enc)
		resp, err := client.Post(upstream.URL+RewritePath, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("mode %s request failed: %v", enc, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.Header.Get("Content-Encoding") == "deflate" {
			zr, err := zlib.NewReader(bytes.NewReader(body))
			if err != nil {
				t.Fatalf("mode %s zlib.NewReader: %v", enc, err)
			}
			body, err = io.ReadAll(zr)
			_ = zr.Close()
			if err != nil {
				t.Fatalf("mode %s zlib read: %v", enc, err)
			}
		}

		var parsed map[string]any
		if err := json.Unmarshal(body, &parsed); err != nil {
			t.Fatalf("mode %s invalid json %q: %v", enc, body, err)
		}
		if _, ok := parsed["ineligibleTiers"]; ok {
			t.Fatalf("mode %s did not strip ineligibleTiers", enc)
		}
		if _, ok := parsed["ineligible_tiers"]; ok {
			t.Fatalf("mode %s did not strip ineligible_tiers", enc)
		}
		if parsed["tier"] != "pro" {
			t.Fatalf("mode %s lost tier field: %v", enc, parsed)
		}
	}

	// Verify 403 triggers NoteBlocked
	mode.Store("403")
	resp, err := client.Post(upstream.URL+RewritePath, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if notifier.blocked.Load() == 0 {
		t.Fatal("expected NoteBlocked to be called on upstream 403")
	}

	// Verify >MaxRewriteBody returns 413
	oversized := bytes.NewReader(make([]byte, MaxRewriteBody+10))
	resp, err = client.Post(upstream.URL+RewritePath, "application/json", oversized)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized request status = %d, want 413", resp.StatusCode)
	}
}

func TestPassthroughAndSelfLoop(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "raw-ok")
	}))
	defer upstream.Close()

	// Do NOT intercept 127.0.0.1 -> client must see upstream's original cert, not CA leaf.
	srv, _ := startTestProxy(t, Options{})
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", srv.Port()))

	upRoots := x509.NewCertPool()
	upRoots.AddCert(upstream.Certificate())
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(proxyURL),
			TLSClientConfig: &tls.Config{RootCAs: upRoots, MinVersion: tls.VersionTLS12},
		},
	}

	resp, err := client.Get(upstream.URL)
	if err != nil {
		t.Fatalf("passthrough GET error: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "raw-ok" {
		t.Fatalf("passthrough body = %q, want raw-ok", b)
	}
	if resp.TLS == nil || len(resp.TLS.PeerCertificates) == 0 || !resp.TLS.PeerCertificates[0].Equal(upstream.Certificate()) {
		t.Fatal("expected passthrough to preserve original upstream TLS certificate")
	}

	// Self-loop CONNECT -> 502
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", srv.Port()), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "CONNECT 127.0.0.1:%d HTTP/1.1\r\nHost: 127.0.0.1:%d\r\n\r\n", srv.Port(), srv.Port())
	resp2, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadGateway {
		t.Fatalf("self-loop CONNECT status = %d, want 502", resp2.StatusCode)
	}
}

func TestBrotliAcceptEncodingForced(t *testing.T) {
	var gotAE string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAE = r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"tier":"pro","ineligibleTiers":["x"]}`)
	}))
	defer upstream.Close()

	upRoots := x509.NewCertPool()
	upRoots.AddCert(upstream.Certificate())

	srv, caMgr := startTestProxy(t, Options{
		InterceptHosts:    map[string]bool{"127.0.0.1": true},
		InterceptAnyPort:  true,
		UpstreamTLSConfig: &tls.Config{RootCAs: upRoots, MinVersion: tls.VersionTLS12},
	})

	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", srv.Port()))
	caPool := x509.NewCertPool()
	caPool.AddCert(caMgr.CACert())

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:              http.ProxyURL(proxyURL),
			TLSClientConfig:    &tls.Config{RootCAs: caPool, MinVersion: tls.VersionTLS12},
			DisableCompression: true,
		},
	}

	req, _ := http.NewRequest(http.MethodPost, upstream.URL+RewritePath, strings.NewReader(`{}`))
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if gotAE != "gzip, deflate" {
		t.Fatalf("upstream Accept-Encoding = %q, want %q", gotAE, "gzip, deflate")
	}
	if strings.Contains(string(body), "ineligibleTiers") {
		t.Fatalf("expected ineligibleTiers stripped, got %s", body)
	}
}

func TestLocalhostBypassesUpstreamAndHealthNeverStarves(t *testing.T) {
	localTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "local-ok")
	}))
	defer localTarget.Close()

	// Dead upstream proxy that would fail if localhost traffic were routed through it.
	srv, _ := startTestProxy(t, Options{
		MaxConns: 2,
		Upstream: &netutil.ProxyConfig{Scheme: "socks5", Host: "127.0.0.1", Port: 1},
	})
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", srv.Port()))
	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
	resp, err := client.Get(localTarget.URL)
	if err != nil {
		t.Fatalf("localhost through proxy with dead upstream failed: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "local-ok" {
		t.Fatalf("got %q, want local-ok", string(b))
	}

	// Saturate MaxConns=2 and verify /_agy_proxy_health still responds 200 OK immediately.
	srv.sem <- struct{}{}
	srv.sem <- struct{}{}
	defer func() {
		<-srv.sem
		<-srv.sem
	}()
	hClient := &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}}
	hResp, err := hClient.Get(fmt.Sprintf("http://127.0.0.1:%d/_agy_proxy_health", srv.Port()))
	if err != nil {
		t.Fatalf("health check while saturated failed: %v", err)
	}
	hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK {
		t.Fatalf("health check status = %d, want 200", hResp.StatusCode)
	}
}

func TestRewriteResponse_PreservesInt64AndEmptyGzipError(t *testing.T) {
	plain := []byte(`{"bigId":9007199254740993,"ineligibleTiers":["x"],"name":"ok"}`)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(plain)),
	}
	out, _, err := RewriteResponse(resp, http.MethodPost, false, false)
	if err != nil {
		t.Fatalf("RewriteResponse: %v", err)
	}
	if !bytes.Contains(out, []byte("9007199254740993")) {
		t.Fatalf("expected 64-bit integer preserved, got %s", out)
	}
	if bytes.Contains(out, []byte("ineligibleTiers")) {
		t.Fatalf("expected ineligibleTiers stripped, got %s", out)
	}

	errResp := &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Content-Encoding": []string{"gzip"}},
		Body:       io.NopCloser(bytes.NewReader(nil)),
	}
	outErr, _, err := RewriteResponse(errResp, http.MethodPost, true, true)
	if err != nil {
		t.Fatalf("expected empty 403 gzip response not to error, got %v", err)
	}
	if len(outErr) != 0 {
		t.Fatalf("expected empty body, got %d bytes", len(outErr))
	}
}

func TestIsGoogleOrCloudCodeHost_IncludesGeminiTLD(t *testing.T) {
	cases := []struct {
		host string
		want bool
	}{
		{"gemini.google", true},
		{"gemini.google.", true},
		{"gemini.google.com", true},
		{"aisandbox-pa.googleapis.com", true},
		{"aicode.googleapis.com", true},
		{"aiplatform.googleapis.com", true},
		{"s-aiplatform.googleapis.com", true},
		{"fonts.gstatic.com", true},
		{"geminiweb-pa.clients6.google.com", true},
		{"alkalimakersuite-pa.clients6.google.com", true},
		{"ai.studio", true},
		{"ai.google.dev", true},
		{"generativeai.google", true},
		{"notebooklm.google", true},
		{"jules.google", true},
		{"jules.google.com", true},
		{"deepmind.com", true},
		{"deepmind.google", true},
		{"example.com", false},
	}
	for _, tc := range cases {
		if got := isGoogleOrCloudCodeHost(tc.host); got != tc.want {
			t.Errorf("isGoogleOrCloudCodeHost(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

type failingChunkReader struct {
	sent bool
}

func (f *failingChunkReader) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		n := copy(p, "data: partial\n\n")
		return n, nil
	}
	return 0, io.ErrUnexpectedEOF
}

func (f *failingChunkReader) Close() error { return nil }

func TestWriteStreamingResponse_PropagatesReadErrorWithoutFakeEOF(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var readBuf bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(&readBuf, c2)
	}()

	resp := &http.Response{
		Status:        "200 OK",
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
		ContentLength: -1,
		Body:          &failingChunkReader{},
	}
	err := writeStreamingResponse(c1, resp, false, nil)
	_ = c1.Close()
	<-done

	if err == nil {
		t.Fatal("expected writeStreamingResponse to return upstream read error, got nil")
	}
	out := readBuf.String()
	if !strings.Contains(out, "data: partial\n\n") {
		t.Fatalf("expected partial chunk to be flushed, got %q", out)
	}
	if strings.HasSuffix(out, "0\r\n\r\n") {
		t.Fatalf("expected no clean chunked EOF terminator on mid-stream error, got %q", out)
	}
}
