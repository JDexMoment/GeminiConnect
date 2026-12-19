package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/checker"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/sysproxy"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

// unlockConfig is the persisted one-click unlock configuration.
type unlockConfig struct {
	SubscriptionURL   string `json:"subscription_url"`
	RefreshNodes      bool   `json:"refresh_nodes"`
	CleanCookies      bool   `json:"clean_cookies"`
	SystemProxy       bool   `json:"system_proxy"`
	LaunchAntigravity bool   `json:"launch_antigravity"`
}

func defaultUnlockConfig() unlockConfig {
	return unlockConfig{
		CleanCookies:      true,
		SystemProxy:       true,
		LaunchAntigravity: true,
	}
}

// unlockStepKeys is the ordered list of unlock pipeline steps.
var unlockStepKeys = []string{"proxy", "vpn", "verify", "system_proxy", "clean", "open", "antigravity"}

type unlockStep struct {
	Key    string `json:"key"`
	Status string `json:"status"` // pending, running, ok, skipped, error
	Detail string `json:"detail,omitempty"`
}

type unlockRunState struct {
	mu        sync.Mutex
	State     string       `json:"state"` // idle, running, done, error
	Steps     []unlockStep `json:"steps"`
	Error     string       `json:"error,omitempty"`
	UpdatedAt time.Time    `json:"updated_at,omitempty"`
}

func newUnlockSteps() []unlockStep {
	steps := make([]unlockStep, len(unlockStepKeys))
	for i, k := range unlockStepKeys {
		steps[i] = unlockStep{Key: k, Status: "pending"}
	}
	return steps
}

func (s *Server) unlockConfigPath() string {
	if s.opts.Paths == nil {
		return ""
	}
	return filepath.Join(s.opts.Paths.BaseDir, "unlock_config.json")
}

// loadUnlockConfig reads the saved config, overlaying JSON fields onto the
// defaults so untouched booleans keep their default value.
func (s *Server) loadUnlockConfig() unlockConfig {
	cfg := defaultUnlockConfig()
	p := s.unlockConfigPath()
	if p == "" {
		return cfg
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	cfg.SubscriptionURL = strings.TrimSpace(cfg.SubscriptionURL)
	return cfg
}

func (s *Server) saveUnlockConfig(cfg unlockConfig) error {
	p := s.unlockConfigPath()
	if p == "" {
		return fmt.Errorf("paths not configured")
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return config.AtomicWriteFile(p, raw, 0o600)
}

// validateUnlockConfig normalizes and validates user-supplied config fields.
func validateUnlockConfig(cfg *unlockConfig) error {
	cfg.SubscriptionURL = strings.TrimSpace(cfg.SubscriptionURL)
	if cfg.SubscriptionURL != "" {
		if strings.ContainsAny(cfg.SubscriptionURL, " \t\r\n") || !checker.IsSubscriptionURL(cfg.SubscriptionURL) {
			return fmt.Errorf("invalid subscription URL %q (expected http:// or https:// link)", cfg.SubscriptionURL)
		}
	}
	return nil
}

func (s *Server) setUnlockStep(key, status, detail string) {
	s.unlock.mu.Lock()
	defer s.unlock.mu.Unlock()
	for i := range s.unlock.Steps {
		if s.unlock.Steps[i].Key == key {
			s.unlock.Steps[i].Status = status
			s.unlock.Steps[i].Detail = detail
		}
	}
	s.unlock.UpdatedAt = time.Now()
}

func (s *Server) finishUnlock(state, errMsg string) {
	s.unlock.mu.Lock()
	defer s.unlock.mu.Unlock()
	s.unlock.State = state
	s.unlock.Error = errMsg
	s.unlock.UpdatedAt = time.Now()
}

// skipUnlockRemaining marks all still-pending steps as skipped.
func (s *Server) skipUnlockRemaining() {
	s.unlock.mu.Lock()
	defer s.unlock.mu.Unlock()
	for i := range s.unlock.Steps {
		if s.unlock.Steps[i].Status == "pending" || s.unlock.Steps[i].Status == "running" {
			s.unlock.Steps[i].Status = "skipped"
		}
	}
	s.unlock.UpdatedAt = time.Now()
}

// handleUnlockConfig serves GET/POST /api/unlock/config.
func (s *Server) handleUnlockConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.loadUnlockConfig())
	case http.MethodPost:
		cfg := defaultUnlockConfig()
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		if err := validateUnlockConfig(&cfg); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.saveUnlockConfig(cfg); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": cfg})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleUnlockStatus serves GET /api/unlock/status.
func (s *Server) handleUnlockStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.unlock.mu.Lock()
	state := s.unlock.State
	if state == "" {
		state = "idle"
	}
	steps := append([]unlockStep(nil), s.unlock.Steps...)
	errMsg := s.unlock.Error
	updatedAt := s.unlock.UpdatedAt
	s.unlock.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"state":      state,
		"steps":      steps,
		"error":      errMsg,
		"updated_at": updatedAt,
	})
}

// handleUnlockRun serves POST /api/unlock/run: persists the config and starts
// the background unlock pipeline (proxy → VPN → verify → clean → open).
func (s *Server) handleUnlockRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg := defaultUnlockConfig()
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := validateUnlockConfig(&cfg); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.saveUnlockConfig(cfg); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.scanJob.mu.Lock()
	scanRunning := s.scanJob.State == "running"
	s.scanJob.mu.Unlock()
	if scanRunning {
		writeJSONError(w, http.StatusConflict, "a VPN scan is already running")
		return
	}

	release, err := s.opCoord.BeginOp(opKindUnlock)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	if !s.tryAdmitBG() {
		release()
		writeJSONError(w, http.StatusConflict, "server shutting down")
		return
	}

	// Atomically claim the run slot; this is the last check before the
	// goroutine starts, so two concurrent POSTs cannot both start a job.
	s.unlock.mu.Lock()
	if s.unlock.State == "running" {
		s.unlock.mu.Unlock()
		release()
		s.bgWG.Done() // paired with tryAdmitBG's Add
		writeJSONError(w, http.StatusConflict, "unlock already running")
		return
	}
	s.unlock.State = "running"
	s.unlock.Steps = newUnlockSteps()
	s.unlock.Error = ""
	s.unlock.UpdatedAt = time.Now()
	s.unlock.mu.Unlock()

	bgCtx := s.bgCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}
	go func() {
		defer s.bgWG.Done()
		defer release()
		s.runUnlockJob(bgCtx, cfg)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
}

// runUnlockJob executes the one-click unlock pipeline. Optional steps
// (system proxy, cookie clean, Antigravity launch) never abort the pipeline;
// only proxy/VPN/verify/open failures mark the run as failed.
func (s *Server) runUnlockJob(ctx context.Context, cfg unlockConfig) {
	defer func() {
		if rec := recover(); rec != nil {
			s.skipUnlockRemaining()
			s.finishUnlock("error", fmt.Sprintf("internal panic: %v", rec))
		}
	}()

	var criticalErr error
	failCritical := func(key, msg string) {
		s.setUnlockStep(key, "error", msg)
		if criticalErr == nil {
			criticalErr = fmt.Errorf("%s: %s", key, msg)
		}
	}
	warn := func(key, msg string) {
		s.setUnlockStep(key, "error", msg)
	}

	// ---- 1. Local MITM proxy (required for Antigravity unlock & browser routing)
	s.setUnlockStep("proxy", "running", "")
	port := launcher.FindHealthyPort(s.opts.PreferredPort, s.opts.Paths, true)
	if port <= 0 {
		p, err := launcher.StartProxyDaemon(ctx, s.opts.Paths, s.opts.PreferredPort, s.opts.ExePath)
		if err != nil {
			failCritical("proxy", err.Error())
			s.skipUnlockRemaining()
			s.finishUnlock("error", criticalErr.Error())
			return
		}
		port = p
	}
	proxyBase := fmt.Sprintf("http://127.0.0.1:%d", port)
	s.setUnlockStep("proxy", "ok", proxyBase)

	// ---- 2. VPN from the saved subscription / existing pool
	s.setUnlockStep("vpn", "running", "")
	status, detail := s.unlockEnsureVPN(ctx, cfg)
	s.setUnlockStep("vpn", status, detail)
	if status == "error" {
		failCritical("vpn", detail)
		s.skipUnlockRemaining()
		s.finishUnlock("error", criticalErr.Error())
		return
	}

	// ---- 3. Verify the exit IP is clean for Google/Gemini; switch nodes if dirty
	s.setUnlockStep("verify", "running", "")
	ok, verdict := s.unlockVerifyExit(ctx, 3)
	if !ok {
		failCritical("verify", verdict)
		s.skipUnlockRemaining()
		s.finishUnlock("error", criticalErr.Error())
		return
	}
	s.setUnlockStep("verify", "ok", verdict)

	// ---- 4. System proxy so the user's own browser also routes through the VPN
	s.setUnlockStep("system_proxy", "running", "")
	if !cfg.SystemProxy {
		s.setUnlockStep("system_proxy", "skipped", "disabled in options")
	} else if err := sysproxy.Enable(s.opts.Paths, "127.0.0.1", port); err != nil {
		warn("system_proxy", err.Error())
	} else {
		s.setUnlockStep("system_proxy", "ok", fmt.Sprintf("system traffic → 127.0.0.1:%d", port))
	}

	// ---- 5. Clear Gemini cookies & local site data in the managed browser
	s.setUnlockStep("clean", "running", "")
	if !cfg.CleanCookies {
		s.setUnlockStep("clean", "skipped", "disabled in options")
	} else {
		rep, err := checker.CleanGeminiSession(ctx, s.opts.Paths, proxyBase)
		switch {
		case errors.Is(err, checker.ErrBrowserUnavailable):
			s.setUnlockStep("clean", "skipped", err.Error())
		case err != nil:
			warn("clean", err.Error())
		default:
			s.setUnlockStep("clean", "ok",
				fmt.Sprintf("%d origins + cookies cleared — chat history stays on Google servers", len(rep.Origins)))
		}
	}

	// ---- 6. Open Gemini in the managed browser (forced proxy + hardened
	// language profile); fall back to the default browser only when the
	// managed browser is unavailable.
	s.setUnlockStep("open", "running", "")
	_, mErr := checker.OpenManagedURL(ctx, s.opts.Paths, proxyBase, checker.GeminiURL)
	switch {
	case mErr == nil:
		s.setUnlockStep("open", "ok", "Gemini opened in the clean managed browser")
	case config.IsHeadless():
		s.setUnlockStep("open", "skipped", "headless environment — open "+checker.GeminiURL+" manually")
	default:
		if oErr := OpenBrowser(checker.GeminiURL); oErr != nil {
			failCritical("open", oErr.Error())
		} else {
			s.setUnlockStep("open", "ok",
				"Gemini opened in the default browser (managed browser unavailable: "+mErr.Error()+")")
		}
	}

	// ---- 7. Launch Antigravity with the proxy attached
	s.setUnlockStep("antigravity", "running", "")
	if !cfg.LaunchAntigravity {
		s.setUnlockStep("antigravity", "skipped", "disabled in options")
	} else if len(launcher.ListAntigravityPIDs()) > 0 {
		s.setUnlockStep("antigravity", "ok", "already running")
	} else {
		msg := s.unlockLaunchAntigravity(ctx)
		if msg != "" {
			warn("antigravity", msg)
		} else {
			s.setUnlockStep("antigravity", "ok", "launched with proxy attached")
		}
	}

	if criticalErr != nil {
		s.finishUnlock("error", criticalErr.Error())
		return
	}
	s.finishUnlock("done", "")
}

// unlockEnsureVPN makes sure a usable VPN tunnel is up. It refreshes nodes
// from the subscription when configured (or when the pool is empty), otherwise
// it connects the saved pool. Returns (status, detail) with status in
// {ok, skipped, error}.
func (s *Server) unlockEnsureVPN(ctx context.Context, cfg unlockConfig) (string, string) {
	st, err := vpn.LoadVPNState(s.opts.Paths)
	if err != nil {
		return "error", err.Error()
	}
	rt, _ := vpn.LoadVPNRuntime(s.opts.Paths)
	haveNodes := len(st.Servers) > 0
	sub := strings.TrimSpace(cfg.SubscriptionURL)

	needRefresh := sub != "" && (cfg.RefreshNodes || !haveNodes)
	if !needRefresh && !haveNodes {
		return "skipped", "no subscription and empty pool — using direct connection"
	}

	if needRefresh {
		var fetchProxy *netutil.ProxyConfig
		if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
			fetchProxy, _ = netutil.ParseProxyURL(raw)
		}
		rawText, err := checker.LoadInputTextWithOptions(ctx, sub, "", "", fetchProxy, "", s.opts.Paths, false, s.remoteMode)
		if err != nil && fetchProxy != nil {
			rawText, err = checker.LoadInputTextWithOptions(ctx, sub, "", "", nil, "", s.opts.Paths, false, s.remoteMode)
		}
		if err != nil {
			return "error", "subscription fetch failed: " + err.Error()
		}
		links := checker.ExtractLinks(rawText, false, false)
		if len(links) == 0 {
			return "error", "subscription returned no config links"
		}
		needXray := false
		for _, l := range links {
			if linkNeedsXray(l) {
				needXray = true
				break
			}
		}
		xrayBin := checker.FindXrayBinary(s.opts.Paths)
		if needXray && xrayBin == "" {
			return "error", "xray-core is not installed — install it in the VPN tab first"
		}

		s.setUnlockStep("vpn", "running", fmt.Sprintf("scanning %d configs from subscription…", len(links)))
		var okCount atomic.Int64
		results, scanErr := checker.ScanConfigs(ctx, strings.Join(links, "\n"), checker.ScanOptions{
			Profile: &checker.AntiDpiProfile{
				Fingerprint: "chrome",
				ALPN:        []string{"h2", "http/1.1"},
				Finalmask:   checker.DefaultFinalmask,
			},
			XrayBin:     xrayBin,
			Concurrency: 10,
			Timeout:     10 * time.Second,
			MaxOK:       10,
			OnProgress: func(done, total int, res checker.ConfigResult) {
				if res.Status == "ok" {
					okCount.Add(1)
				}
				s.setUnlockStep("vpn", "running", fmt.Sprintf("scanning %d/%d — %d healthy", done, total, okCount.Load()))
			},
		})
		if ctx.Err() != nil {
			return "error", "cancelled"
		}
		if scanErr != nil {
			return "error", scanErr.Error()
		}
		var entries []vpn.ServerEntry
		for _, res := range results {
			if res.Status == "ok" {
				entries = append(entries, vpn.ResultToServerEntry(res))
			}
		}
		if len(entries) == 0 {
			return "error", "no healthy nodes found in subscription"
		}
		if len(entries) > 10 {
			entries = entries[:10]
		}

		s.setUnlockStep("vpn", "running", "speed-testing top nodes…")
		entries = vpn.BenchmarkTopServers(ctx, entries, vpn.BenchmarkOptions{
			Paths:   s.opts.Paths,
			AntiDPI: true,
			TopN:    3,
			MaxPool: 10,
		})

		s.vpnOpMu.Lock()
		actErr := vpn.ActivateVPNPool(ctx, s.opts.Paths, entries, "", true, true, s.daemonCtrl())
		s.vpnOpMu.Unlock()
		if actErr != nil {
			return "error", actErr.Error()
		}
		return "ok", fmt.Sprintf("%d nodes from subscription — connected to %s", len(entries), entries[0].Name)
	}

	if rt.Running {
		return "ok", fmt.Sprintf("already connected (%d nodes in pool)", len(st.Servers))
	}
	needsXray := false
	for _, srv := range st.Servers {
		if linkNeedsXray(srv.Link) {
			needsXray = true
			break
		}
	}
	if needsXray && checker.FindXrayBinary(s.opts.Paths) == "" {
		return "error", "xray-core is not installed — install it in the VPN tab first"
	}
	s.vpnOpMu.Lock()
	connErr := vpn.ConnectSavedVPNPool(ctx, s.opts.Paths, s.daemonCtrl(), s.opts.PreferredPort)
	s.vpnOpMu.Unlock()
	if connErr != nil {
		return "error", connErr.Error()
	}
	return "ok", fmt.Sprintf("connected to saved pool (%d nodes)", len(st.Servers))
}

// unlockVerifyExit checks the current exit path through Google. When the exit
// is dirty it switches to the next pool node and re-checks, up to maxAttempts.
func (s *Server) unlockVerifyExit(ctx context.Context, maxAttempts int) (bool, string) {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	proxyCfg := activeUnlockProxy(s.opts.Paths)
	var res checker.ConfigResult
	var clean bool
	var verdict string
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			st, _ := vpn.LoadVPNState(s.opts.Paths)
			rt, _ := vpn.LoadVPNRuntime(s.opts.Paths)
			if len(st.Servers) < 2 || !rt.Running {
				break
			}
			next := (rt.ActiveIndex + 1) % len(st.Servers)
			s.setUnlockStep("verify", "running",
				fmt.Sprintf("exit is dirty (%s) — switching to node %d/%d…", verdict, next+1, len(st.Servers)))
			s.vpnOpMu.Lock()
			switchErr := vpn.SwitchVPNServer(ctx, s.opts.Paths, next, s.daemonCtrl())
			s.vpnOpMu.Unlock()
			if switchErr != nil {
				verdict = "node switch failed: " + switchErr.Error()
				break
			}
			proxyCfg = activeUnlockProxy(s.opts.Paths)
		}
		res = checker.CheckConnection(ctx, proxyCfg, checker.ScanOptions{Timeout: 12 * time.Second})
		clean, verdict = unlockVerdict(res)
		if clean {
			return true, verdict
		}
		if ctx.Err() != nil {
			return false, "cancelled"
		}
	}
	return false, verdict
}

// activeUnlockProxy parses the live VPN proxy URL (nil when VPN is off).
func activeUnlockProxy(paths *config.Paths) *netutil.ProxyConfig {
	raw := vpn.GetActiveProxyURL(paths)
	if raw == "" {
		return nil
	}
	cfg, err := netutil.ParseProxyURL(raw)
	if err != nil {
		return nil
	}
	return cfg
}

// unlockVerdict classifies a CheckConnection result for the unlock flow.
func unlockVerdict(res checker.ConfigResult) (bool, string) {
	geo := ""
	ip := ""
	if res.Geo != nil {
		ip = res.Geo.IP
		if res.Geo.CountryCode != "" {
			geo = " (" + res.Geo.CountryCode + ")"
		}
		if res.Geo.IsRestricted {
			return false, fmt.Sprintf("restricted exit %s%s", ip, geo)
		}
	}
	switch res.Status {
	case "ok", "reachable":
		return true, fmt.Sprintf("clean exit %s%s — %s", ip, geo, res.Status)
	case "blocked":
		return false, fmt.Sprintf("blocked by Google (HTTP %d)%s", res.ReachStatus, geo)
	default:
		msg := res.Err
		if msg == "" {
			msg = "unknown probe failure"
		}
		return false, "Google edge unreachable: " + msg
	}
}

// unlockLaunchAntigravity starts the Antigravity app with the proxy env
// attached, returning an error message ("" on success).
func (s *Server) unlockLaunchAntigravity(ctx context.Context) string {
	if s.opts.Paths != nil {
		unlock, lErr := accounts.AcquireSwitchLock(ctx, s.opts.Paths.AccountsDir())
		if lErr != nil {
			return lErr.Error()
		}
		defer unlock()
	}
	ctrl := &launcher.AppControllerAdapter{
		Paths:         s.opts.Paths,
		PreferredPort: s.opts.PreferredPort,
		ExePath:       s.opts.ExePath,
	}
	if err := ctrl.Relaunch(true); err != nil {
		return err.Error()
	}
	return ""
}
