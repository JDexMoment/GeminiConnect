package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/checker"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/sysproxy"
	"github.com/javadSharifi/AgyConnect/v2/internal/updater"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

func (s *Server) invalidateAccountsCache() {
	s.acctCacheMu.Lock()
	s.acctCachedAt = time.Time{}
	s.acctCacheMu.Unlock()
}

func (s *Server) getCachedAccountsSummary() (accounts.ActiveStatus, int) {
	s.acctCacheMu.Lock()
	if !s.acctCachedAt.IsZero() && time.Since(s.acctCachedAt) < 20*time.Second {
		active, count := s.acctActive, s.acctCount
		s.acctCacheMu.Unlock()
		return active, count
	}
	s.acctCacheMu.Unlock()

	active, acctList, _ := s.accounts.ListAccounts()
	count := len(acctList)

	s.acctCacheMu.Lock()
	s.acctActive = active
	s.acctCount = count
	s.acctCachedAt = time.Now()
	s.acctCacheMu.Unlock()
	return active, count
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	port := launcher.FindHealthyPort(s.opts.PreferredPort, s.opts.Paths, true)
	caReady := false
	if s.opts.Paths != nil {
		_, err := os.Stat(filepath.Join(s.opts.Paths.CADir(), "ca.pem"))
		caReady = err == nil
	}
	vpnState, _ := vpn.LoadVPNState(s.opts.Paths)
	vpnRT, _ := vpn.LoadVPNRuntime(s.opts.Paths)
	activeAcct, savedCount := s.getCachedAccountsSummary()
	xrayPath := checker.FindXrayBinary(s.opts.Paths)
	xrayAsset := checker.XrayReleaseAsset(runtime.GOOS, runtime.GOARCH)
	xrayBinDir := ""
	if s.opts.Paths != nil {
		xrayBinDir = s.opts.Paths.XrayBinDir()
	}
	xrayExeBinDir := ""
	exePath := s.opts.ExePath
	if exePath == "" {
		if exe, err := os.Executable(); err == nil {
			exePath = exe
		}
	}
	if exePath != "" {
		xrayExeBinDir = filepath.Join(filepath.Dir(exePath), "bin")
	}
	diags := launcher.RunDiagnosticsWithPort(s.opts.Paths, s.opts.PreferredPort, port)
	diags = append(diags, launcher.DiagnosticCheck{
		Name:    "xray",
		OK:      xrayPath != "",
		Summary: xrayPath,
		Code:    "XRAY_MISSING",
	})

	appPIDs := launcher.ListAntigravityPIDs()
	unattachedPIDs := launcher.FindUnattachedAntigravity(s.opts.Paths)

	writeJSON(w, http.StatusOK, map[string]any{
		"version":           config.Version,
		"server_boot_id":    s.bootID,
		"proxy_healthy":     port > 0,
		"proxy_port":        port,
		"ca_ready":          caReady,
		"xray_installed":    xrayPath != "",
		"xray_path":         xrayPath,
		"xray_bin_dir":      xrayBinDir,
		"xray_exe_bin_dir":  xrayExeBinDir,
		"xray_asset":        xrayAsset,
		"xray_download_url": "https://github.com/XTLS/Xray-core/releases/latest/download/" + xrayAsset,
		"xray_install":      s.getXrayInstallState(),
		"service":           launcher.ServiceStatus(s.opts.Paths),
		"app_pids":          appPIDs,
		"unattached_pids":   unattachedPIDs,
		"app_attached":      len(appPIDs) > 0 && len(unattachedPIDs) == 0,
		"vpn_state":         vpnState,
		"vpn_runtime":       vpnRT,
		"active_account":    activeAcct,
		"saved_accounts":    savedCount,
		"system_proxy":      sysproxy.Status(s.opts.Paths, port),
		"cli_shim":          launcher.ShimStatus(s.opts.Paths),
		"cli_exec_cmd":      cliExecFallbackCmd(exePath),
		"cli_exec_cmd_ps":   cliExecPowerShellCmdForOS(exePath, runtime.GOOS, exec.LookPath),
		"diagnostics":       diags,
		"star_prompt": map[string]any{
			"show":         updater.ShouldShowStarPrompt(s.opts.Paths, time.Now()),
			"github_url":   updater.GitHubRepoURL(),
			"telegram_url": updater.TelegramGroupURL,
		},
	})
}

func (s *Server) handleProxyEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Launch bool `json:"launch"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	_ = json.NewDecoder(r.Body).Decode(&req)

	port, err := launcher.StartProxyDaemon(r.Context(), s.opts.Paths, s.opts.PreferredPort, s.opts.ExePath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := map[string]any{"ok": true, "port": port}
	if req.Launch {
		if s.accounts != nil {
			if active, err := s.accounts.GetActiveStatus(); err != nil || !active.SignedIn {
				config.DefaultLogger().Log("WARN", "antigravity", "launching Antigravity while no active signed-in account is present (signed_in=%v)", active.SignedIn)
			}
		}
		appPath := launcher.FindAntigravityApp()
		if appPath == "" {
			resp["launched"] = false
			resp["launch_error"] = "Antigravity executable not found"
		} else {
			var certFile string
			if s.opts.Paths != nil {
				certFile = s.opts.Paths.CABundle()
			}
			if launchErr := launcher.LaunchAntigravity(appPath, launcher.ProxyEnvForPort(port, false, certFile), s.opts.Paths); launchErr != nil {
				resp["launched"] = false
				resp["launch_error"] = launchErr.Error()
			} else {
				resp["launched"] = true
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleProxyDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	_ = sysproxy.DisableIfActive(s.opts.Paths)
	_ = launcher.SetProxyPaused(s.opts.Paths, true)
	if err := launcher.StopProxyDaemon(s.opts.Paths, s.opts.PreferredPort); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSystemProxyEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	port := launcher.FindHealthyPort(s.opts.PreferredPort, s.opts.Paths, true)
	if port <= 0 {
		var err error
		port, err = launcher.StartProxyDaemon(r.Context(), s.opts.Paths, s.opts.PreferredPort, s.opts.ExePath)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := sysproxy.Enable(s.opts.Paths, "127.0.0.1", port); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"port":         port,
		"system_proxy": sysproxy.Status(s.opts.Paths, port),
	})
}

func (s *Server) handleSystemProxyDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := sysproxy.Disable(s.opts.Paths); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	port := launcher.FindHealthyPort(s.opts.PreferredPort, s.opts.Paths, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"system_proxy": sysproxy.Status(s.opts.Paths, port),
	})
}

func (s *Server) handleServiceEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	exe := s.opts.ExePath
	if exe == "" {
		exe, _ = os.Executable()
	}
	if err := launcher.EnableService(s.opts.Paths, exe); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": launcher.ServiceStatus(s.opts.Paths),
	})
}

func (s *Server) handleServiceDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := launcher.DisableService(s.opts.Paths); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": launcher.ServiceStatus(s.opts.Paths),
	})
}

func (s *Server) handleAppLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	release, err := s.opCoord.BeginOp(opKindAccount)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	defer release()
	if s.opts.Paths != nil {
		unlock, lErr := accounts.AcquireSwitchLock(r.Context(), s.opts.Paths.AccountsDir())
		if lErr != nil {
			writeJSONError(w, http.StatusConflict, lErr.Error())
			return
		}
		defer unlock()
	}
	ctrl := &launcher.AppControllerAdapter{
		Paths:         s.opts.Paths,
		PreferredPort: s.opts.PreferredPort,
		ExePath:       s.opts.ExePath,
	}
	if err := ctrl.Relaunch(true); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleIPCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var proxyCfg *netutil.ProxyConfig
	if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
		proxyCfg, _ = netutil.ParseProxyURL(raw)
	}
	res := checker.CheckConnection(r.Context(), proxyCfg, checker.ScanOptions{Timeout: 10 * time.Second})
	writeJSON(w, http.StatusOK, res)
}

type xrayInstallState struct {
	Active          bool   `json:"active"`
	Stage           string `json:"stage"`
	DownloadedBytes int64  `json:"downloaded_bytes"`
	TotalBytes      int64  `json:"total_bytes"`
	Percent         int    `json:"percent"`
	Path            string `json:"path,omitempty"`
	Error           string `json:"error,omitempty"`
}

func (s *Server) getXrayInstallState() xrayInstallState {
	s.xrayMu.Lock()
	defer s.xrayMu.Unlock()
	return s.xrayInstall
}

func (s *Server) setXrayInstallState(st xrayInstallState) {
	s.xrayMu.Lock()
	s.xrayInstall = st
	s.xrayMu.Unlock()
}

func (s *Server) handleXrayStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.getXrayInstallState())
}

func (s *Server) tryBeginXrayInstall(stage string) bool {
	s.xrayMu.Lock()
	defer s.xrayMu.Unlock()
	if s.xrayInstall.Active {
		return false
	}
	s.xrayInstall = xrayInstallState{Active: true, Stage: stage}
	return true
}

func (s *Server) handleInstallXray(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	release, err := s.opCoord.BeginOp(opKindXrayInstall)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	defer release()
	if !s.tryBeginXrayInstall("downloading") {
		writeJSONError(w, http.StatusConflict, "xray install or upload already in progress")
		return
	}
	var proxyCfg *netutil.ProxyConfig
	if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
		proxyCfg, _ = netutil.ParseProxyURL(raw)
	}
	bgParent := s.bgCtx
	if bgParent == nil {
		bgParent = context.Background()
	}
	dlCtx, cancel := context.WithTimeout(bgParent, 5*time.Minute)
	defer cancel()
	p, err := checker.InstallXrayWithProgress(dlCtx, s.opts.Paths, proxyCfg, "", func(stage string, downloaded, total int64) {
		pct := 0
		if total > 0 {
			pct = int((downloaded * 100) / total)
			if pct > 100 {
				pct = 100
			}
		} else if stage == "verifying" || stage == "extracting" {
			pct = 100
		}
		s.setXrayInstallState(xrayInstallState{
			Active:          true,
			Stage:           stage,
			DownloadedBytes: downloaded,
			TotalBytes:      total,
			Percent:         pct,
		})
	})
	if err != nil {
		s.setXrayInstallState(xrayInstallState{
			Active: false,
			Stage:  "error",
			Error:  err.Error(),
		})
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.setXrayInstallState(xrayInstallState{
		Active:  false,
		Stage:   "done",
		Percent: 100,
		Path:    p,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": p})
}

func (s *Server) handleUploadXray(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.remoteMode {
		writeJSONError(w, http.StatusForbidden, "xray binary upload is disabled in remote mode; use automatic install instead")
		return
	}
	release, err := s.opCoord.BeginOp(opKindXrayInstall)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	defer release()
	if !s.tryBeginXrayInstall("extracting") {
		writeJSONError(w, http.StatusConflict, "xray install or upload already in progress")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 110*1024*1024)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: err.Error()})
		writeJSONError(w, http.StatusBadRequest, "failed to parse upload: "+err.Error())
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	file, header, err := r.FormFile("file")
	if err != nil {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: err.Error()})
		writeJSONError(w, http.StatusBadRequest, "missing 'file' field: "+err.Error())
		return
	}
	defer file.Close()

	const maxUploadBytes = 105 * 1024 * 1024
	tmpFile, err := os.CreateTemp("", "agy-xray-upload-*")
	if err != nil {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: err.Error()})
		writeJSONError(w, http.StatusInternalServerError, "stage uploaded file: "+err.Error())
		return
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	written, copyErr := io.CopyN(tmpFile, file, maxUploadBytes+1)
	closeErr := tmpFile.Close()
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: copyErr.Error()})
		writeJSONError(w, http.StatusBadRequest, "read uploaded file: "+copyErr.Error())
		return
	}
	if closeErr != nil {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: closeErr.Error()})
		writeJSONError(w, http.StatusInternalServerError, "flush uploaded file: "+closeErr.Error())
		return
	}
	if written > maxUploadBytes {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: "uploaded file exceeds 105MB limit"})
		writeJSONError(w, http.StatusRequestEntityTooLarge, "uploaded file exceeds 105MB limit")
		return
	}

	p, err := checker.InstallXrayFromFile(s.opts.Paths, header.Filename, tmpPath)
	if err != nil {
		s.setXrayInstallState(xrayInstallState{Active: false, Stage: "error", Error: err.Error()})
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.setXrayInstallState(xrayInstallState{
		Active:  false,
		Stage:   "done",
		Percent: 100,
		Path:    p,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": p})
}

func (s *Server) handleResolveUnlockers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := launcher.ResolveConflictingUnlockers(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	port := launcher.FindHealthyPort(s.opts.PreferredPort, s.opts.Paths, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"diagnostics": launcher.RunDiagnosticsWithPort(s.opts.Paths, s.opts.PreferredPort, port),
	})
}

var logTokenRedactor = regexp.MustCompile(
	`(?i)(bearer\s+\S+|ya29\.[A-Za-z0-9._-]+|1//[A-Za-z0-9._-]+|GOCSPX-[A-Za-z0-9_-]+|go-keyring-base64:[A-Za-z0-9+/=]+|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}|"(?:access_?token|refresh_?token|id_?token|client_?secret|x-agy-token)"\s*:\s*"(?:\\.|[^"\\])*"|(?:x-agy-token|client_secret)\s*[:=]\s*[^\s"',;]+|[?&]token=[^&\s"']+)`,
)

func redactLogLines(lines []string) []string {
	if len(lines) == 0 {
		return lines
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = logTokenRedactor.ReplaceAllStringFunc(line, func(m string) string {
			lower := strings.ToLower(m)
			switch {
			case strings.HasPrefix(lower, "bearer"):
				return "Bearer [REDACTED]"
			case strings.HasPrefix(lower, "?token=") || strings.HasPrefix(lower, "&token="):
				return m[:7] + "[REDACTED]"
			case strings.HasPrefix(m, "\""):
				if idx := strings.Index(m, ":"); idx >= 0 {
					return m[:idx+1] + ` "[REDACTED]"`
				}
				return `"[REDACTED]"`
			case strings.HasPrefix(lower, "x-agy-token") || strings.HasPrefix(lower, "client_secret"):
				if idx := strings.IndexAny(m, ":="); idx >= 0 {
					if m[idx] == ':' {
						return m[:idx+1] + " [REDACTED]"
					}
					return m[:idx+1] + "[REDACTED]"
				}
				return "[REDACTED]"
			default:
				return "[REDACTED]"
			}
		})
	}
	return out
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	logger := config.DefaultLogger()
	if r.Method == http.MethodDelete {
		if err := logger.Clear(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	if category == "" {
		category = "all"
	}
	if category == "antigravity_ls" {
		lsPath := launcher.FindAntigravityLSLogPath()
		lsLines, _ := launcher.TailAntigravityLSLog(lsPath, 250)
		writeJSON(w, http.StatusOK, map[string]any{
			"path":     lsPath,
			"category": category,
			"lines":    redactLogLines(lsLines),
		})
		return
	}
	lines := redactLogLines(logger.Tail(300))
	if category != "all" {
		lines = filterLogLines(lines, category)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     logger.Path(),
		"category": category,
		"lines":    lines,
	})
}

func filterLogLines(lines []string, category string) []string {
	var out []string
	for _, line := range lines {
		switch category {
		case "route":
			if strings.Contains(line, "[route]") || strings.Contains(line, "[vpn]") || strings.Contains(line, "[proxy]") {
				out = append(out, line)
			}
		case "antigravity":
			if strings.Contains(line, "[antigravity]") || strings.Contains(line, "[launcher]") || strings.Contains(line, "[accounts]") {
				out = append(out, line)
			}
		case "probe":
			if strings.Contains(line, "[probe]") {
				out = append(out, line)
			}
		case "errors":
			if strings.Contains(line, "[ERROR]") || strings.Contains(line, "[WARN]") {
				out = append(out, line)
			}
		default:
			out = append(out, line)
		}
	}
	return out
}

func (s *Server) sanitizeUpdateErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if s.opts.Paths != nil && s.opts.Paths.BaseDir != "" {
		msg = strings.ReplaceAll(msg, s.opts.Paths.BaseDir, "<state_dir>")
	}
	if s.opts.ExePath != "" {
		msg = strings.ReplaceAll(msg, s.opts.ExePath, "<executable>")
	}
	if s.token != "" {
		msg = strings.ReplaceAll(msg, s.token, "[REDACTED]")
	}
	return msg
}

func (s *Server) busyOperationReason() string {
	s.scanJob.mu.Lock()
	scanRunning := s.scanJob.State == "running"
	s.scanJob.mu.Unlock()
	if scanRunning {
		return "vpn_scan"
	}
	if s.getXrayInstallState().Active {
		return "xray_install"
	}
	if s.accounts != nil && s.accounts.HasPendingAdd() {
		return "account_add"
	}
	return ""
}

func (s *Server) tryBeginUpdateOp(state, version string) (string, context.Context, bool) {
	opID := fmt.Sprintf("upd-%d", time.Now().UnixNano())
	opCtx, ok := s.tryBeginUpdateOpWithID(opID, state, version)
	if !ok {
		return "", nil, false
	}
	return opID, opCtx, true
}

func (s *Server) tryBeginUpdateOpWithID(opID, state, version string) (context.Context, bool) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if !isTerminalUpdateState(s.updateOp.status.State) {
		return nil, false
	}
	parent := s.bgCtx
	if parent == nil {
		parent = context.Background()
	}
	opCtx, cancel := context.WithCancel(parent)
	s.updateOp = updateOpRecord{
		status: updateOpStatus{
			OperationID: opID,
			State:       state,
			Stage:       state,
			Version:     version,
		},
		cancel: cancel,
	}
	return opCtx, true
}

func (s *Server) updateOpProgress(opID, stage string, downloaded, total int64) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if s.updateOp.status.OperationID != opID {
		return
	}
	if s.bgCtx != nil && s.bgCtx.Err() != nil {
		return
	}
	if stage != "" {
		s.updateOp.status.State = stage
		s.updateOp.status.Stage = stage
	}
	s.updateOp.status.DownloadedBytes = downloaded
	s.updateOp.status.TotalBytes = total
	if total > 0 {
		pct := int((downloaded * 100) / total)
		if pct > 100 {
			pct = 100
		}
		s.updateOp.status.Percent = pct
	}
	if stage == updateStateStaging || stage == updateStateValidating || stage == updateStateApplying {
		s.updateOp.status.SHA256Verified = true
	}
}

func (s *Server) finishUpdateOp(opID, finalState string, sigVerified, shaVerified bool, err error) updateOpStatus {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if s.updateOp.status.OperationID != opID {
		return s.updateOp.status
	}
	if s.updateOp.cancel != nil {
		s.updateOp.cancel()
		s.updateOp.cancel = nil
	}
	s.updateOp.status.State = finalState
	s.updateOp.status.Stage = finalState
	if sigVerified {
		s.updateOp.status.SignatureVerified = true
	}
	if shaVerified {
		s.updateOp.status.SHA256Verified = true
	}
	if finalState == updateStateCompleted {
		s.updateOp.status.Percent = 100
		s.updateOp.status.Error = ""
	} else if err != nil {
		s.updateOp.status.Error = s.sanitizeUpdateErr(err)
	}
	return s.updateOp.status
}

func (s *Server) getUpdateOpStatus() updateOpStatus {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	return s.updateOp.status
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.getUpdateOpStatus())
}

func (s *Server) handleUpdateCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.updateMu.Lock()
	st := s.updateOp.status.State
	if !isCancellableUpdateState(st) {
		s.updateMu.Unlock()
		if st == updateStateValidating || st == updateStateApplying || st == updateStateRestartPending || st == updateStateRestarting {
			writeJSONError(w, http.StatusConflict, "cannot cancel update during validation, binary replacement, or restart")
			return
		}
		writeJSONError(w, http.StatusConflict, "no cancellable update operation in progress")
		return
	}
	cancel := s.updateOp.cancel
	s.updateOp.status.State = updateStateCancelled
	s.updateOp.status.Stage = updateStateCancelled
	s.updateOp.status.Error = "update cancelled"
	s.updateOp.cancel = nil
	out := s.updateOp.status
	s.updateMu.Unlock()

	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	opID, opCtx, ok := s.tryBeginUpdateOp(updateStateChecking, "")
	if !ok {
		writeJSONError(w, http.StatusConflict, "another update operation is already in progress")
		return
	}

	var proxyCfg *netutil.ProxyConfig
	if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
		proxyCfg, _ = netutil.ParseProxyURL(raw)
	}
	info := updater.CheckForUpdates(opCtx, updater.CheckOptions{
		Paths:      s.opts.Paths,
		Proxy:      proxyCfg,
		Force:      true,
		PublicKeys: s.opts.UpdatePublicKeys,
	})
	if info.UpdateAvailable {
		_, info.Staged = updater.GetStagedUpdate(s.opts.Paths, info.Latest)
	}
	if errors.Is(opCtx.Err(), context.Canceled) {
		s.finishUpdateOp(opID, updateStateCancelled, info.SignatureVerified, false, opCtx.Err())
		writeJSONError(w, http.StatusConflict, "update check cancelled")
		return
	}

	s.updateMu.Lock()
	stillActive := s.updateOp.status.OperationID == opID && s.updateOp.status.State == updateStateChecking && opCtx.Err() == nil
	if !stillActive {
		s.updateMu.Unlock()
		writeJSONError(w, http.StatusConflict, "update check cancelled or superseded")
		return
	}
	cp := info
	s.latestUpdate = &cp
	s.updateOp.status.Version = info.Latest
	s.updateOp.status.SignatureVerified = info.SignatureVerified
	s.updateMu.Unlock()

	if info.Status == "error" {
		s.finishUpdateOp(opID, updateStateFailed, info.SignatureVerified, false, errors.New(info.Error))
	} else {
		s.finishUpdateOp(opID, updateStateCompleted, info.SignatureVerified, false, nil)
	}
	writeJSON(w, http.StatusOK, info)
}

func isTrustedGitHubURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com", "api.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	default:
		return strings.HasSuffix(host, ".githubusercontent.com")
	}
}

func (s *Server) resolveTrustedUpdate(req updater.UpdateInfo) (updater.UpdateInfo, error) {
	s.updateMu.Lock()
	cached := s.latestUpdate
	s.updateMu.Unlock()

	if cached == nil {
		if req.AssetURL != "" || req.ChecksumURL != "" {
			if !isTrustedGitHubURL(req.AssetURL) || !isTrustedGitHubURL(req.ChecksumURL) {
				return updater.UpdateInfo{}, fmt.Errorf("untrusted update URL host")
			}
		}
		return updater.UpdateInfo{}, fmt.Errorf("no server-verified update available; run update check first")
	}
	if cached.Status != "ok" || !cached.SignatureVerified || !cached.UpdateAvailable || len(cached.ManifestRaw) == 0 || cached.ManifestSig == "" {
		return updater.UpdateInfo{}, fmt.Errorf("no verified update available")
	}
	if req.Latest != "" && req.Latest != cached.Latest {
		return updater.UpdateInfo{}, fmt.Errorf("requested version does not match server-verified update")
	}
	if req.AssetURL != "" && req.AssetURL != cached.AssetURL {
		return updater.UpdateInfo{}, fmt.Errorf("untrusted asset_url")
	}
	if req.ChecksumURL != "" && req.ChecksumURL != cached.ChecksumURL {
		return updater.UpdateInfo{}, fmt.Errorf("untrusted checksum_url")
	}
	if req.ExpectedSHA256 != "" && !strings.EqualFold(req.ExpectedSHA256, cached.ExpectedSHA256) {
		return updater.UpdateInfo{}, fmt.Errorf("untrusted expected_sha256")
	}
	if req.ManifestSig != "" && req.ManifestSig != cached.ManifestSig {
		return updater.UpdateInfo{}, fmt.Errorf("untrusted manifest_sig")
	}
	return *cached, nil
}

func (s *Server) handleUpdateStage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req updater.UpdateInfo
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := s.resolveTrustedUpdate(req)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	opID, opCtx, ok := s.tryBeginUpdateOp(updateStateDownloading, info.Latest)
	if !ok {
		writeJSONError(w, http.StatusConflict, "another update operation is already in progress")
		return
	}
	s.updateMu.Lock()
	if s.updateOp.status.OperationID == opID {
		s.updateOp.status.SignatureVerified = info.SignatureVerified
	}
	stOut := s.updateOp.status
	s.updateMu.Unlock()

	var proxyCfg *netutil.ProxyConfig
	if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
		proxyCfg, _ = netutil.ParseProxyURL(raw)
	}

	if !s.tryAdmitBG() {
		s.finishUpdateOp(opID, updateStateCancelled, info.SignatureVerified, false, errors.New("server shutting down"))
		writeJSONError(w, http.StatusConflict, "server shutting down")
		return
	}
	go func() {
		defer s.bgWG.Done()
		_, err := updater.StageUpdateWithProgress(opCtx, s.opts.Paths, info, proxyCfg, s.opts.UpdatePublicKeys, func(stage string, downloaded, total int64) {
			s.updateOpProgress(opID, stage, downloaded, total)
		})
		if s.bgCtx != nil && s.bgCtx.Err() != nil {
			s.finishUpdateOp(opID, updateStateCancelled, info.SignatureVerified, false, s.bgCtx.Err())
			return
		}
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(opCtx.Err(), context.Canceled) {
				s.finishUpdateOp(opID, updateStateCancelled, info.SignatureVerified, false, err)
				return
			}
			s.finishUpdateOp(opID, updateStateFailed, info.SignatureVerified, false, err)
			return
		}
		s.finishUpdateOp(opID, updateStateCompleted, true, true, nil)
	}()

	writeJSON(w, http.StatusAccepted, stOut)
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req updater.UpdateInfo
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := s.resolveTrustedUpdate(req)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}

	opID := fmt.Sprintf("upd-%d", time.Now().UnixNano())
	if err := s.opCoord.TryReserveRestart(opID, s.busyOperationReason); err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	opCtx, ok := s.tryBeginUpdateOpWithID(opID, updateStateValidating, info.Latest)
	if !ok {
		s.opCoord.ReleaseRestartReservation(opID)
		writeJSONError(w, http.StatusConflict, "another update operation is already in progress")
		return
	}
	restarting := s.opts.RestartCh != nil
	restartHandedOff := false
	if restarting {
		if !s.tryAdmitBG() {
			s.opCoord.ReleaseRestartReservation(opID)
			s.finishUpdateOp(opID, updateStateFailed, info.SignatureVerified, false, fmt.Errorf("server is shutting down"))
			writeJSONError(w, http.StatusConflict, "server is shutting down")
			return
		}
		defer func() {
			if !restartHandedOff {
				s.bgWG.Done()
			}
		}()
	}

	exe := s.opts.ExePath
	if exe == "" {
		exe, _ = os.Executable()
	}
	var proxyCfg *netutil.ProxyConfig
	if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
		proxyCfg, _ = netutil.ParseProxyURL(raw)
	}

	if err := updater.InstallStagedOrDownload(opCtx, s.opts.Paths, updater.ApplyOptions{
		Paths:             s.opts.Paths,
		AssetURL:          info.AssetURL,
		ChecksumURL:       info.ChecksumURL,
		AssetName:         info.AssetName,
		CurrentExe:        exe,
		TargetVersion:     info.Latest,
		Channel:           info.Channel,
		ExpectedSHA256:    info.ExpectedSHA256,
		ExpectedSizeBytes: info.SizeBytes,
		Format:            info.Format,
		ManifestRaw:       info.ManifestRaw,
		ManifestSig:       info.ManifestSig,
		PublicKeys:        s.opts.UpdatePublicKeys,
		Proxy:             proxyCfg,
		RunSelfTest:       true,
		SelfTestFn:        s.opts.UpdateSelfTestFn,
		ProgressFn: func(stage string, downloaded, total int64) {
			s.updateOpProgress(opID, stage, downloaded, total)
		},
	}, info.Latest); err != nil {
		s.opCoord.ReleaseRestartReservation(opID)
		s.finishUpdateOp(opID, updateStateFailed, info.SignatureVerified, false, err)
		writeJSONError(w, http.StatusInternalServerError, s.sanitizeUpdateErr(err))
		return
	}

	if restarting && opCtx.Err() == nil {
		s.updateMu.Lock()
		if s.updateOp.status.OperationID == opID {
			s.updateOp.status.SHA256Verified = true
			s.updateOp.status.SignatureVerified = true
			s.updateOp.status.Percent = 100
		}
		s.updateMu.Unlock()
		s.updateOpProgress(opID, updateStateRestartPending, 0, 0)

		handlerDone := make(chan struct{})
		defer close(handlerDone)
		restartHandedOff = true
		go func() {
			defer s.bgWG.Done()
			select {
			case <-handlerDone:
			case <-s.bgCtx.Done():
				return
			}
			s.updateOpProgress(opID, updateStateRestarting, 0, 0)
			select {
			case s.opts.RestartCh <- struct{}{}:
			case <-s.bgCtx.Done():
			}
		}()

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"installed":    true,
			"restarting":   true,
			"operation_id": opID,
			"state":        updateStateRestartPending,
		})
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		return
	}

	s.opCoord.ReleaseRestartReservation(opID)
	s.finishUpdateOp(opID, updateStateCompleted, true, true, nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"installed":    true,
		"restarting":   false,
		"operation_id": opID,
		"state":        updateStateCompleted,
	})
}

func (s *Server) handleStarPromptComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := updater.MarkStarPromptCompleted(s.opts.Paths, req.Action, time.Now()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	_ = sysproxy.DisableIfActive(s.opts.Paths)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	if s.opts.ShutdownCh != nil {
		select {
		case s.opts.ShutdownCh <- struct{}{}:
		default:
		}
	}
}

func cliExecFallbackCmd(exePath string) string {
	return cliExecFallbackCmdForOS(exePath, runtime.GOOS, exec.LookPath)
}

func cliExecFallbackCmdForOS(exePath, goos string, lookPath func(string) (string, error)) string {
	if lookPath != nil {
		if _, err := lookPath("agyconnect"); err == nil {
			return "agyconnect exec -- agy"
		}
	}
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		return "agyconnect exec -- agy"
	}
	if goos == "windows" {
		if strings.ContainsAny(exePath, " \t&()[]{}^=;!'+,`~") {
			return `"` + exePath + `" exec -- agy`
		}
		return exePath + " exec -- agy"
	}
	if strings.ContainsAny(exePath, " \t'\"\\$`!&();<>|*?[]{}~#") {
		return "'" + strings.ReplaceAll(exePath, "'", `'\''`) + "' exec -- agy"
	}
	return exePath + " exec -- agy"
}

func cliExecPowerShellCmdForOS(exePath, goos string, lookPath func(string) (string, error)) string {
	cmd := cliExecFallbackCmdForOS(exePath, goos, lookPath)
	if goos == "windows" && strings.HasPrefix(cmd, `"`) {
		return "& " + cmd
	}
	return cmd
}
