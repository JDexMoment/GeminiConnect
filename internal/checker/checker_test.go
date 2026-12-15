package checker

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
)

func TestProbeReachDetailedPreservesTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, _, err := ProbeReachDetailed(ctx, nil, time.Second, &ProbeConfig{ReachURL: srv.URL})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a typed deadline error, got %T: %v", err, err)
	}
}

func TestParserLinksSubClassicChainAndProfile(t *testing.T) {
	vmessJSON := `{"add":"1.2.3.4","port":"443","id":"11111111-1111-1111-1111-111111111111","aid":"0","net":"ws","tls":"tls","sni":"cdn.example.com","ps":"vmess-node"}`
	vmessLink := "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessJSON))
	vlessLink := "vless://11111111-1111-1111-1111-111111111111@example.com:443?type=ws&security=tls&sni=example.com#vless-node"
	trojanLink := "trojan://secret@example.com:443?sni=example.com#trojan-node"
	ssLink := "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:pw")) + "@example.com:8388#ss-node"

	sub := strings.Join([]string{
		"# comment",
		"// another comment",
		"; semicolon comment",
		vlessLink,
		vlessLink + "-dup", // same without fragment -> deduped
		vmessLink,
		trojanLink,
		ssLink,
		"socks5://127.0.0.1:1080#local-socks",
		"http://127.0.0.1:8080#local-http",
		"1.1.1.1:443",
	}, "\n")

	b64Sub := base64.StdEncoding.EncodeToString([]byte(sub))
	links := ExtractLinks(b64Sub, false, true)
	if len(links) != 7 {
		t.Fatalf("ExtractLinks count = %d, want 7 (%v)", len(links), links)
	}

	for _, l := range []string{vlessLink, vmessLink, trojanLink, ssLink} {
		name, out, direct, err := ParseLink(l)
		if err != nil || out == nil || direct != "" || name == "" {
			t.Fatalf("ParseLink(%q) = (%q, %v, %q, %v)", l, name, out != nil, direct, err)
		}
		classic := ToClassic(out)
		settings := classic["settings"].(map[string]any)
		if _, hasVnext := settings["vnext"]; !hasVnext {
			if _, hasServers := settings["servers"]; !hasServers {
				t.Fatalf("ToClassic did not convert %q: %v", l, classic)
			}
		}
	}

	base, err := ParseBase(vlessLink)
	if err != nil {
		t.Fatal(err)
	}
	_, freeOut, _, _ := ParseLink(trojanLink)
	chained := ChainOutbounds(base, freeOut)
	if len(chained) != 2 {
		t.Fatalf("ChainOutbounds len = %d, want 2", len(chained))
	}
	if err := ApplyProfile(chained, &AntiDpiProfile{Fingerprint: "chrome", ALPN: []string{"h2", "http/1.1"}, Finalmask: DefaultFinalmask}); err != nil {
		t.Fatal(err)
	}
}

func TestFragProxyTLSFragmentationAndIdleTunnel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	receivedCh := make(chan []byte, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf, _ := io.ReadAll(c)
		receivedCh <- buf
	}()

	fp := NewFragProxy(ln.Addr().String(), []FragCfg{{
		Packets:    "tlshello",
		MinLen:     4,
		MaxLen:     8,
		MinDelayMs: 1,
		MaxDelayMs: 2,
	}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := fp.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer fp.Close()

	client, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", fp.Port()))
	if err != nil {
		t.Fatal(err)
	}

	// Send fake TLS ClientHello record (0x16 0x03 0x01 + len 12)
	hello := append([]byte{0x16, 0x03, 0x01, 0x00, 0x0c}, []byte("CLIENT_HELLO")...)
	if _, err := client.Write(hello); err != nil {
		t.Fatal(err)
	}
	// Pause to verify tunnel does not drop idle connections
	time.Sleep(150 * time.Millisecond)
	if _, err := client.Write([]byte("AFTER_IDLE")); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()

	got := <-receivedCh
	want := append(hello, []byte("AFTER_IDLE")...)
	if !bytes.Equal(got, want) {
		t.Fatalf("FragProxy relayed %q, want %q", got, want)
	}
}

func TestFragProxyShortNonTLSNoDeadlock(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.Copy(c, c)
	}()

	fp := NewFragProxy(ln.Addr().String(), []FragCfg{{Packets: "tlshello", MinLen: 1, MaxLen: 2}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := fp.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer fp.Close()

	client, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", fp.Port()), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(2 * time.Second))

	if _, err := client.Write([]byte("HI")); err != nil {
		t.Fatal(err)
	}
	var echo [2]byte
	if _, err := io.ReadFull(client, echo[:]); err != nil {
		t.Fatalf("short non-TLS packet deadlocked: %v", err)
	}
	if string(echo[:]) != "HI" {
		t.Fatalf("echo = %q, want HI", echo[:])
	}
}

func TestInstallXrayChecksumAndValidation(t *testing.T) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	binName := "xray"
	if runtime.GOOS == "windows" {
		binName = "xray.exe"
	}
	fw, _ := zw.Create(binName)
	_, _ = fw.Write([]byte("FAKE_XRAY_BINARY"))
	_ = zw.Close()
	validZip := zipBuf.Bytes()
	sum := sha256.Sum256(validZip)
	validSHA := hex.EncodeToString(sum[:])

	asset := XrayReleaseAsset(runtime.GOOS, runtime.GOARCH)
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + asset:
			if mode == "html" {
				_, _ = io.WriteString(w, "<html>not a zip</html>")
				return
			}
			_, _ = w.Write(validZip)
		case "/" + asset + ".dgst":
			if mode == "badsha" {
				_, _ = fmt.Fprintf(w, "SHA2-256 = %s\n", strings.Repeat("0", 64))
				return
			}
			_, _ = fmt.Fprintf(w, "SHA2-256 = %s\n", validSHA)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	paths, _ := config.ResolvePaths(t.TempDir())
	ctx := context.Background()

	mode = "html"
	if _, err := InstallXray(ctx, paths, nil, srv.URL); err == nil {
		t.Fatal("expected error for HTML response instead of ZIP")
	}

	mode = "badsha"
	if _, err := InstallXray(ctx, paths, nil, srv.URL); err == nil {
		t.Fatal("expected error for mismatched SHA-256")
	}

	mode = "ok"
	dest, err := InstallXray(ctx, paths, nil, srv.URL)
	if err != nil {
		t.Fatalf("InstallXray valid error: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "FAKE_XRAY_BINARY" {
		t.Fatalf("installed binary = %q, err=%v", got, err)
	}
	if filepath.Dir(dest) != paths.XrayBinDir() {
		t.Fatalf("installed outside XrayBinDir: %s", dest)
	}
}

func TestProbesAgainstLocalServer(t *testing.T) {
	reachCode := 400
	var agBlock bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/reach":
			w.WriteHeader(reachCode)
		case "/ag401":
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if agBlock {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		case "/ag200":
			if r.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(http.StatusOK)
		case "/geo":
			_, _ = io.WriteString(w, `{"ip":"8.8.8.8","country":"United States","country_code":"US","org":"Example Residential ISP"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	pc := &ProbeConfig{
		ReachURL: srv.URL + "/reach",
		AntigravityProbes: []ProbeEndpoint{
			{Name: "p1", Method: "POST", URL: srv.URL + "/ag401", Body: "{}", ExpectedStatus: 401},
			{Name: "p2", Method: "GET", URL: srv.URL + "/ag200", ExpectedStatus: 200},
		},
		GeoURLs: []string{srv.URL + "/geo"},
	}

	ctx := context.Background()
	st, _, errMsg := ProbeReach(ctx, nil, 2*time.Second, pc)
	if st != 400 || errMsg != "" {
		t.Fatalf("ProbeReach(400) = (%d, %q)", st, errMsg)
	}

	reachCode = 403
	st, _, _ = ProbeReach(ctx, nil, 2*time.Second, pc)
	if st != 403 {
		t.Fatalf("ProbeReach(403) = %d", st)
	}

	verdict, _, _ := ProbeAntigravity(ctx, nil, 2*time.Second, pc)
	if verdict != "ok" {
		t.Fatalf("ProbeAntigravity ok verdict = %q", verdict)
	}
	agBlock = true
	verdict, _, _ = ProbeAntigravity(ctx, nil, 2*time.Second, pc)
	if verdict != "blocked" {
		t.Fatalf("ProbeAntigravity blocked verdict = %q", verdict)
	}

	geo, err := ProbeGeo(ctx, nil, 2*time.Second, pc)
	if err != nil || geo.CountryCode != "US" || geo.IsDatacenter || geo.IsRestricted {
		t.Fatalf("ProbeGeo = %+v, err=%v", geo, err)
	}
}

func TestProbeAntigravityDetailed_CapturesMismatchReasonAndSnippet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok401":
			w.WriteHeader(http.StatusUnauthorized)
		case "/sandbox200":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"sandbox-unauth-200"}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	pc := &ProbeConfig{
		AntigravityProbes: []ProbeEndpoint{
			{Name: "cloudcode-pa", Method: "POST", URL: srv.URL + "/ok401", Body: "{}", ExpectedStatus: 401},
			{Name: "daily-sandbox", Method: "POST", URL: srv.URL + "/sandbox200", Body: "{}", ExpectedStatus: 401},
		},
	}
	verdict, res, details, errMsg := probeAntigravityDetailedWithClient(context.Background(), srv.Client(), pc, false)
	if verdict != "reachable" {
		t.Fatalf("verdict = %q, want reachable", verdict)
	}
	if res["daily-sandbox"] != 200 {
		t.Fatalf("status = %d, want 200", res["daily-sandbox"])
	}
	d, ok := details["daily-sandbox"]
	if !ok {
		t.Fatal("missing ProbeDetail for daily-sandbox")
	}
	if d.OK || d.Status != 200 || d.Expected != 401 {
		t.Fatalf("unexpected detail: %+v", d)
	}
	if !strings.Contains(d.BodySnippet, "sandbox-unauth-200") || !strings.Contains(d.Reason, "200") {
		t.Fatalf("expected reason and body snippet, got reason=%q snippet=%q", d.Reason, d.BodySnippet)
	}
	if !strings.Contains(errMsg, "daily-sandbox:") {
		t.Fatalf("expected detailed errMsg, got %q", errMsg)
	}

	// Google's Sign-In redirect/HTML on daily-sandbox should pass as reachable/OK.
	signInSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok401":
			w.WriteHeader(http.StatusUnauthorized)
		case "/sandbox-signin":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<!doctype html><html><head><base href="https://accounts.google.com/v3/signin/"></head></html>`))
		}
	}))
	defer signInSrv.Close()
	pc2 := &ProbeConfig{
		AntigravityProbes: []ProbeEndpoint{
			{Name: "cloudcode-pa", Method: "POST", URL: signInSrv.URL + "/ok401", Body: "{}", ExpectedStatus: 401},
			{Name: "daily-sandbox", Method: "POST", URL: signInSrv.URL + "/sandbox-signin", Body: "{}", ExpectedStatus: 401},
		},
	}
	verdict2, _, details2, errMsg2 := probeAntigravityDetailedWithClient(context.Background(), signInSrv.Client(), pc2, false)
	if verdict2 != "ok" || errMsg2 != "" || !details2["daily-sandbox"].OK {
		t.Fatalf("expected Google Sign-In on daily-sandbox to be OK, got verdict=%q err=%q detail=%+v", verdict2, errMsg2, details2["daily-sandbox"])
	}
}

func TestBrowserArgsVerdictsAndPartialWSFrame(t *testing.T) {
	args := BuildBrowserArgs(9222, "/tmp/prof", "socks5://127.0.0.1:1080", true)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--lang=en-US") {
		t.Fatalf("expected --lang=en-US in args: %v", args)
	}
	if strings.Contains(joined, "--remote-allow-origins=*") {
		t.Fatalf("must NOT include --remote-allow-origins=*: %v", args)
	}

	if StudioVerdict("Create new prompt", "https://aistudio.google.com") != "ok" {
		t.Fatal("StudioVerdict ok failed")
	}
	if GeminiVerdict("Gemini isn't currently supported in your country", "https://gemini.google.com") != "blocked" {
		t.Fatal("GeminiVerdict blocked failed")
	}
	if VerdictOf("ok", "blocked") != "blocked" || VerdictOf("ok", "ok") != "ok" {
		t.Fatal("VerdictOf failed")
	}

	params := CookieParams([]map[string]any{
		{"name": "SID", "value": "abc", "domain": ".google.com", "secure": true},
		{"name": "", "value": "skip", "domain": ".google.com"},
	})
	if len(params) != 1 || !HasAuthCookies(params) {
		t.Fatalf("CookieParams/HasAuthCookies unexpected: %v", params)
	}

	// Test partial/chunked WebSocket frame reading in cdpWS
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	ws := &cdpWS{conn: c1}
	msg := strings.Repeat("hello-cdp-", 20) // > 125 bytes -> 126 extended len
	go func() {
		var frame bytes.Buffer
		frame.WriteByte(0x81)
		frame.WriteByte(126)
		var l [2]byte
		binary.BigEndian.PutUint16(l[:], uint16(len(msg)))
		frame.Write(l[:])
		frame.WriteString(msg)

		raw := frame.Bytes()
		// Write header in 1-byte chunks to exercise partial frame buffering!
		for i := 0; i < 6; i++ {
			_, _ = c2.Write(raw[i : i+1])
			time.Sleep(5 * time.Millisecond)
		}
		_, _ = c2.Write(raw[6:])
	}()

	got, err := ws.ReadMessage(2 * time.Second)
	if err != nil || string(got) != msg {
		t.Fatalf("cdpWS partial ReadMessage = %q, err=%v", got, err)
	}
}

func TestScanConfigsMaxOKEarlyStop(t *testing.T) {
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/reach":
			w.WriteHeader(http.StatusBadRequest)
		case "/ag401":
			w.WriteHeader(http.StatusUnauthorized)
		case "/ag200":
			w.WriteHeader(http.StatusOK)
		case "/geo":
			_, _ = io.WriteString(w, `{"ip":"8.8.8.8","country":"United States","country_code":"US","org":"Example ISP"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer probeSrv.Close()

	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			dst, err := net.DialTimeout("tcp", r.Host, 2*time.Second)
			if err != nil {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				_ = dst.Close()
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			src, _, err := hj.Hijack()
			if err != nil {
				_ = dst.Close()
				return
			}
			_, _ = src.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
			go func() {
				defer dst.Close()
				defer src.Close()
				_, _ = io.Copy(dst, src)
			}()
			_, _ = io.Copy(src, dst)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer proxySrv.Close()

	pc := &ProbeConfig{
		ReachURL: probeSrv.URL + "/reach",
		AntigravityProbes: []ProbeEndpoint{
			{Name: "p1", Method: "POST", URL: probeSrv.URL + "/ag401", Body: "{}", ExpectedStatus: 401},
			{Name: "p2", Method: "GET", URL: probeSrv.URL + "/ag200", ExpectedStatus: 200},
		},
		GeoURLs: []string{probeSrv.URL + "/geo"},
	}

	hostPort := strings.TrimPrefix(proxySrv.URL, "http://")
	rawLinks := strings.Join([]string{
		"http://u1:p@" + hostPort + "#n1",
		"http://u2:p@" + hostPort + "#n2",
		"http://u3:p@" + hostPort + "#n3",
		"http://u4:p@" + hostPort + "#n4",
		"http://u5:p@" + hostPort + "#n5",
	}, "\n")

	results, err := ScanConfigs(context.Background(), rawLinks, ScanOptions{
		Concurrency: 1,
		Timeout:     3 * time.Second,
		MaxOK:       2,
		Probes:      pc,
	})
	if err != nil {
		t.Fatalf("ScanConfigs: %v", err)
	}
	okCount := 0
	for _, r := range results {
		if r.Status == "ok" {
			okCount++
		}
	}
	if okCount != 2 {
		t.Fatalf("okCount = %d, want 2 (results=%+v)", okCount, results)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2 (early stop should not scan all 5)", len(results))
	}
}

func TestLoadInputTextSubscriptionURL(t *testing.T) {
	subBody := "vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?type=ws&security=tls#SubNode1\n" +
		"trojan://pass@5.6.7.8:443#SubNode2\n"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sub/test" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(subBody))
	}))
	defer ts.Close()

	got, err := LoadInputText(context.Background(), ts.URL+"/sub/test", "", "", nil, "", nil)
	if err != nil {
		t.Fatalf("LoadInputText: %v", err)
	}
	links := ExtractLinks(got, false, false)
	if len(links) != 2 {
		t.Fatalf("ExtractLinks len = %d, want 2 (got=%q)", len(links), got)
	}
}

func TestScanConfigs_MalformedLinksNoPanic(t *testing.T) {
	malformed := "vless://\nvmess://invalid\ntrojan://@:0"
	results, err := ScanConfigs(context.Background(), malformed, ScanOptions{
		Concurrency: 2,
	})
	if err != nil {
		t.Fatalf("ScanConfigs err = %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("len(results) = %d, want 3", len(results))
	}
	for i, r := range results {
		if r.Status != "error" && r.Err == "" {
			t.Fatalf("result[%d] = %+v, expected error status", i, r)
		}
	}
}

func TestCheckConnection_403StillRunsGeoAndSubURLPort(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/reach":
			w.WriteHeader(http.StatusForbidden)
		case "/geo":
			_, _ = w.Write([]byte(`{"ip":"1.2.3.4","country_code":"DE","org":"Test ISP"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	res := CheckConnection(context.Background(), nil, ScanOptions{
		Timeout: 3 * time.Second,
		Probes: &ProbeConfig{
			ReachURL: ts.URL + "/reach",
			GeoURLs:  []string{ts.URL + "/geo"},
		},
	})
	if res.Status != "blocked" {
		t.Fatalf("Status = %q, want blocked", res.Status)
	}
	if res.Geo == nil || res.Geo.IP != "1.2.3.4" || res.Geo.CountryCode != "DE" {
		t.Fatalf("expected Geo populated on 403, got %+v", res.Geo)
	}
	if !isSubscriptionURL("https://sub.example.com:2096") {
		t.Fatal("expected https://sub.example.com:2096 to be detected as subscription URL")
	}
	if isSubscriptionURL("http://127.0.0.1:8080") {
		t.Fatal("expected http://127.0.0.1:8080 not to be treated as subscription URL")
	}
}

func TestParseGeoBody_IPInfo(t *testing.T) {
	info := parseGeoBody([]byte(`{"ip":"5.160.1.1","country":"IR","org":"AS12345"}`))
	if info == nil {
		t.Fatal("expected non-nil GeoInfo")
	}
	if info.CountryCode != "IR" || !info.IsRestricted {
		t.Fatalf("got CountryCode=%q IsRestricted=%v, want IR and true", info.CountryCode, info.IsRestricted)
	}
}

func TestMeasureDownloadSpeed_TruncatedBodyFails(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijack", 500)
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			return
		}
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100000\r\n\r\n")
		_, _ = buf.Write(bytes.Repeat([]byte("a"), 1024))
		_ = buf.Flush()
		_ = conn.Close()
	}))
	defer ts.Close()

	sp := MeasureDownloadSpeed(context.Background(), nil, 3*time.Second, &ProbeConfig{SpeedURL: ts.URL})
	if sp.OK || sp.Err == "" {
		t.Fatalf("expected OK=false and non-empty Err on truncated body, got %+v", sp)
	}
}

func TestLoadInputText_MultiLineSubFailurePropagatesError(t *testing.T) {
	_, err := LoadInputText(context.Background(), "my sub:\nhttp://127.0.0.1:1/fail", "", "", nil, "", nil)
	if err == nil {
		t.Fatal("expected HTTP connection error when subscription fails and no valid links exist in otherLines")
	}
}

func TestLoadInputTextWithOptions_BlocksPrivateSubscriptions(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443#ShouldNotFetch"))
	}))
	defer ts.Close()

	blocked := []string{
		ts.URL + "/sub",
		"http://localhost:8080/sub",
		"http://127.0.0.1/sub",
		"http://[::1]/sub",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/sub",
		"http://metadata.internal/sub",
	}
	for _, u := range blocked {
		_, err := LoadInputTextWithOptions(context.Background(), u, "", "", nil, "", nil, false, true)
		if err == nil {
			t.Fatalf("expected error for blocked private subscription URL %q", u)
		}
	}
}

func TestCDPWS_RejectsOversizedFrame(t *testing.T) {
	var ws cdpWS
	// Frame header: FIN=1, opcode=1, masked=0, plen=127, 64-bit length = 0xFFFFFFFF00000000
	hdr := []byte{0x81, 0x7F, 0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00, 0x00}
	ws.rxBuf.Write(hdr)
	_, _, _, err := ws.readOneFrame()
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected oversized frame error, got %v", err)
	}
}

func TestProbeReach_CategorizedStatuses(t *testing.T) {
	var status atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(status.Load()))
	}))
	defer srv.Close()

	pc := &ProbeConfig{ReachURL: srv.URL}
	ctx := context.Background()

	status.Store(http.StatusTooManyRequests)
	if _, _, msg := ProbeReach(ctx, nil, 2*time.Second, pc); !strings.Contains(msg, "429") {
		t.Fatalf("expected 429 message, got %q", msg)
	}

	status.Store(http.StatusServiceUnavailable)
	if _, _, msg := ProbeReach(ctx, nil, 2*time.Second, pc); !strings.Contains(msg, "503") {
		t.Fatalf("expected 503 message, got %q", msg)
	}

	status.Store(http.StatusOK)
	if _, _, msg := ProbeReach(ctx, nil, 2*time.Second, pc); !strings.Contains(msg, "captive portal") {
		t.Fatalf("expected captive portal message, got %q", msg)
	}
}

func TestFragProxy_CloseAbortsImmediately(t *testing.T) {
	// Use a TEST-NET-1 unroutable address so DialContext blocks until cancelled.
	fp := NewFragProxy("192.0.2.1:443", []FragCfg{{MinLen: 1, MaxLen: 5}})
	if err := fp.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", fp.Port()), time.Second)
	if err != nil {
		_ = fp.Close()
		t.Fatal(err)
	}
	defer c.Close()
	time.Sleep(40 * time.Millisecond)

	start := time.Now()
	if err := fp.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("FragProxy.Close took %v, expected immediate abort", elapsed)
	}
}

func TestGoogleAndAIHostLists_ContainExpectedUniqueHosts(t *testing.T) {
	seen := make(map[string]bool)
	for _, list := range [][]string{GeminiAndAIStudioHosts, AntigravitySupportHosts} {
		for _, h := range list {
			if h == "" || strings.TrimSpace(h) != h {
				t.Fatalf("invalid host entry %q", h)
			}
			if seen[h] {
				t.Fatalf("duplicate host entry %q", h)
			}
			if !netutil.IsGoogleOrCloudCodeHost(h) {
				t.Fatalf("host %q is not matched by netutil.IsGoogleOrCloudCodeHost", h)
			}
			seen[h] = true
		}
	}
	for _, required := range []string{
		"aicode.googleapis.com",
		"fonts.gstatic.com",
		"ai.studio",
		"ai.google.dev",
		"jules.google",
		"deepmind.google",
		"aiplatform.googleapis.com",
	} {
		if !seen[required] {
			t.Fatalf("missing expected host %q", required)
		}
	}
}
