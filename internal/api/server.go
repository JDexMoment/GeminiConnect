package api

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/updater"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

// Options configures the local Web UI and JSON API server.
type Options struct {
	Paths            *config.Paths
	PreferredPort    int
	ListenAddr       string
	Password         string
	ExePath          string
	AccountsMgr      *accounts.Manager
	AutoAttach       bool
	ShutdownCh       chan<- struct{}
	RestartCh        chan<- struct{}
	UpdatePublicKeys []ed25519.PublicKey
	UpdateSelfTestFn func(ctx context.Context, binaryPath, expectedVersion string) error
	DaemonCtrl       vpn.ProxyDaemonController
}

// Server serves the embedded Web UI and authenticated /api/* endpoints.
type Server struct {
	opts       Options
	accounts   *accounts.Manager
	token      string
	bootID     string
	remoteMode bool
	httpSrv    *http.Server
	ln         net.Listener

	scanJob      scanJobState
	xrayMu       sync.Mutex
	xrayInstall  xrayInstallState
	opCoord      *opCoordinator
	updateMu     sync.Mutex
	updateOp     updateOpRecord
	latestUpdate *updater.UpdateInfo
	acctCacheMu  sync.Mutex
	acctCachedAt time.Time
	acctActive   accounts.ActiveStatus
	acctCount    int
	bgMu         sync.Mutex
	bgClosed     bool
	bgCtx        context.Context
	bgCancel     context.CancelFunc
	bgWG         sync.WaitGroup
	closeOnce    sync.Once
	uiURL        string
	vpnOpMu      sync.Mutex
	unlock       unlockRunState
	authMu       sync.Mutex
	authFailures map[string][]time.Time
}

// NewServer constructs an API Server, rejecting non-loopback binds without a password.
func NewServer(opts Options) (*Server, error) {
	if opts.Paths == nil {
		return nil, fmt.Errorf("api server requires non-nil paths")
	}
	listenAddr := strings.TrimSpace(opts.ListenAddr)
	if listenAddr == "" {
		listenAddr = "127.0.0.1:0"
	}
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return nil, fmt.Errorf("invalid listen address %q: %w", listenAddr, err)
	}
	remote := !isStrictLoopback(host)
	if remote && strings.TrimSpace(opts.Password) == "" {
		return nil, fmt.Errorf("refusing non-loopback listen %q without --password", listenAddr)
	}
	opts.ListenAddr = listenAddr

	acctMgr := opts.AccountsMgr
	if acctMgr == nil {
		appCtrl := &launcher.AppControllerAdapter{
			Paths:         opts.Paths,
			PreferredPort: opts.PreferredPort,
			ExePath:       opts.ExePath,
		}
		acctMgr, err = accounts.NewManager(opts.Paths, nil, nil, appCtrl)
		if err != nil {
			return nil, err
		}
	}

	var tok string
	if envTok := strings.TrimSpace(os.Getenv("AGY_RESTART_TOKEN")); envTok != "" {
		tok = envTok
		_ = os.Unsetenv("AGY_RESTART_TOKEN")
	} else {
		tok, err = generateSessionToken()
		if err != nil {
			return nil, err
		}
	}

	return &Server{
		opts:       opts,
		accounts:   acctMgr,
		token:      tok,
		bootID:     fmt.Sprintf("%d", time.Now().UnixNano()),
		remoteMode: remote,
		scanJob:    scanJobState{State: "idle"},
		unlock:     unlockRunState{State: "idle", Steps: newUnlockSteps()},
		opCoord:    newOpCoordinator(),
		updateOp:   updateOpRecord{status: updateOpStatus{State: updateStateIdle}},
	}, nil
}

// Token returns the generated 32-char hex session token.
func (s *Server) Token() string { return s.token }

// Start binds the HTTP listener and begins serving requests.
func (s *Server) Start(ctx context.Context) (string, error) {
	ln, err := net.Listen("tcp", s.opts.ListenAddr)
	if err != nil {
		return "", err
	}
	s.ln = ln
	s.bgMu.Lock()
	s.bgClosed = false
	s.bgCtx, s.bgCancel = context.WithCancel(ctx)
	s.bgMu.Unlock()

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/api/status", s.handleStatus)
	apiMux.HandleFunc("/api/proxy/enable", s.handleProxyEnable)
	apiMux.HandleFunc("/api/proxy/disable", s.handleProxyDisable)
	apiMux.HandleFunc("/api/system-proxy/enable", s.handleSystemProxyEnable)
	apiMux.HandleFunc("/api/system-proxy/disable", s.handleSystemProxyDisable)
	apiMux.HandleFunc("/api/service/enable", s.handleServiceEnable)
	apiMux.HandleFunc("/api/service/disable", s.handleServiceDisable)
	apiMux.HandleFunc("/api/app/launch", s.handleAppLaunch)
	apiMux.HandleFunc("/api/ip/check", s.handleIPCheck)
	apiMux.HandleFunc("/api/xray/install", s.handleInstallXray)
	apiMux.HandleFunc("/api/xray/upload", s.handleUploadXray)
	apiMux.HandleFunc("/api/xray/status", s.handleXrayStatus)
	apiMux.HandleFunc("/api/diagnostics/resolve-unlockers", s.handleResolveUnlockers)
	apiMux.HandleFunc("/api/diagnostics/google", s.handleGoogleDiagnostics)
	apiMux.HandleFunc("/api/diagnostics/google/run", s.handleGoogleDiagnostics)
	apiMux.HandleFunc("/api/update/check", s.handleUpdateCheck)
	apiMux.HandleFunc("/api/update/stage", s.handleUpdateStage)
	apiMux.HandleFunc("/api/update/apply", s.handleUpdateApply)
	apiMux.HandleFunc("/api/update/status", s.handleUpdateStatus)
	apiMux.HandleFunc("/api/update/cancel", s.handleUpdateCancel)
	apiMux.HandleFunc("/api/star-prompt/complete", s.handleStarPromptComplete)
	apiMux.HandleFunc("/api/logs", s.handleLogs)
	apiMux.HandleFunc("/api/traffic", s.handleTraffic)
	apiMux.HandleFunc("/api/traffic/toggle", s.handleTrafficToggle)
	apiMux.HandleFunc("/api/shutdown", s.handleShutdown)

	apiMux.HandleFunc("/api/vpn/pool", s.handleVPNPool)
	apiMux.HandleFunc("/api/vpn/connect", s.handleVPNConnect)
	apiMux.HandleFunc("/api/vpn/disconnect", s.handleVPNDisconnect)
	apiMux.HandleFunc("/api/vpn/switch", s.handleVPNSwitch)
	apiMux.HandleFunc("/api/vpn/clear", s.handleVPNClear)
	apiMux.HandleFunc("/api/vpn/scan", s.handleVPNScan)
	apiMux.HandleFunc("/api/vpn/scan/stop", s.handleVPNScanStop)
	apiMux.HandleFunc("/api/vpn/scan/status", s.handleVPNScanStatus)

	apiMux.HandleFunc("/api/unlock/config", s.handleUnlockConfig)
	apiMux.HandleFunc("/api/unlock/run", s.handleUnlockRun)
	apiMux.HandleFunc("/api/unlock/status", s.handleUnlockStatus)

	apiMux.HandleFunc("/api/accounts", s.handleAccountsList)
	apiMux.HandleFunc("/api/accounts/quota", s.handleAccountsQuota)
	apiMux.HandleFunc("/api/accounts/save", s.handleAccountsSave)
	apiMux.HandleFunc("/api/accounts/switch", s.handleAccountsSwitch)
	apiMux.HandleFunc("/api/accounts/delete", s.handleAccountsDelete)
	apiMux.HandleFunc("/api/accounts/add/begin", s.handleAccountsAddBegin)
	apiMux.HandleFunc("/api/accounts/add/finish", s.handleAccountsAddFinish)
	apiMux.HandleFunc("/api/accounts/add/cancel", s.handleAccountsAddCancel)

	rootMux := http.NewServeMux()
	rootMux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	rootMux.Handle("/api/", s.authMiddleware(apiMux))
	rootMux.Handle("/", s.rootHandler(StaticHandler()))

	s.httpSrv = &http.Server{
		Handler:           rootMux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return s.bgCtx
		},
	}

	if s.tryAdmitBG() {
		go func() {
			defer s.bgWG.Done()
			_ = s.httpSrv.Serve(ln)
		}()
	}
	if s.opts.AutoAttach && s.tryAdmitBG() {
		go s.runAutoAttachLoop(s.bgCtx)
	}

	addr := ln.Addr().String()
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "0.0.0.0" || host == "::" || host == "") {
		addr = net.JoinHostPort("127.0.0.1", port)
	}
	if s.remoteMode {
		return fmt.Sprintf("http://%s/", addr), nil
	}
	uiURL := fmt.Sprintf("http://%s/?token=%s", addr, s.token)
	s.uiURL = uiURL
	if s.opts.Paths != nil && s.opts.Paths.BaseDir != "" {
		_ = config.AtomicWriteFile(filepath.Join(s.opts.Paths.BaseDir, "ui.url"), []byte(uiURL), 0o600)
	}
	return uiURL, nil
}

// VerifyReady performs an active loopback HTTP GET /api/status with the server's session token
// to confirm the HTTP server is accepting and serving authenticated requests.
func (s *Server) VerifyReady(ctx context.Context, timeout time.Duration) error {
	if s == nil || s.ln == nil {
		return fmt.Errorf("api server listener not initialized")
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr := s.ln.Addr().String()
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "0.0.0.0" || host == "::" || host == "") {
		addr = net.JoinHostPort("127.0.0.1", port)
	}
	probeURL := fmt.Sprintf("http://%s/api/status", addr)
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, probeURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Agy-Token", s.token)

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("api health probe failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("api health probe returned HTTP %d", resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return fmt.Errorf("api health probe invalid JSON: %w", err)
	}
	return nil
}

func (s *Server) runAutoAttachLoop(ctx context.Context) {
	defer s.bgWG.Done()
	var limiter launcher.AutoAttachLimiter
	watchOpts := launcher.WatchOptions{
		Paths:         s.opts.Paths,
		PreferredPort: s.opts.PreferredPort,
		ExePath:       s.opts.ExePath,
	}
	step := func() {
		if launcher.IsWatchProcessRunning(s.opts.Paths) {
			return
		}
		if _, err := limiter.Step(ctx, watchOpts); err != nil && ctx.Err() == nil {
			config.DefaultLogger().Log("WARN", "antigravity", "auto-attach relaunch failed: %v", err)
		}
	}
	step()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			step()
		}
	}
}

// tryAdmitBG atomically checks shutdown state and registers a background goroutine
// with bgWG under bgMu so bgWG.Add never races with Server.Close's bgWG.Wait.
func (s *Server) tryAdmitBG() bool {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if s.bgClosed || s.bgCtx == nil || s.bgCtx.Err() != nil {
		return false
	}
	s.bgWG.Add(1)
	return true
}

// Close gracefully shuts down the HTTP server and background scan goroutines.
func (s *Server) Close(ctx context.Context) error {
	var err error
	s.closeOnce.Do(func() {
		if s.opts.Paths != nil && s.opts.Paths.BaseDir != "" && !s.remoteMode && s.uiURL != "" {
			uiPath := filepath.Join(s.opts.Paths.BaseDir, "ui.url")
			if raw, rErr := os.ReadFile(uiPath); rErr == nil && strings.TrimSpace(string(raw)) == s.uiURL {
				_ = os.Remove(uiPath)
			}
		}
		s.bgMu.Lock()
		s.bgClosed = true
		if s.bgCancel != nil {
			s.bgCancel()
		}
		s.bgMu.Unlock()
		if s.httpSrv != nil {
			err = s.httpSrv.Shutdown(ctx)
		}
		s.bgWG.Wait()
	})
	return err
}

// OpenBrowser opens rawURL in the user's default browser when not running headless.
func OpenBrowser(rawURL string) error {
	if config.IsHeadless() {
		return nil
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL).Start()
	case "darwin":
		return exec.Command("open", rawURL).Start()
	default:
		return exec.Command("xdg-open", rawURL).Start()
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	if status >= 400 {
		config.LogError("api", "HTTP %d: %s", status, msg)
	}
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func isStrictLoopback(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
