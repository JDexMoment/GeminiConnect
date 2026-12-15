package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

var (
	diagLogMu   sync.Mutex
	lastDiagLog = make(map[string]string)
)

func logDiagnosticTransitions(checks []DiagnosticCheck) {
	diagLogMu.Lock()
	defer diagLogMu.Unlock()
	for _, c := range checks {
		if !c.OK {
			state := c.Code + ":" + c.Summary
			if lastDiagLog[c.Name] == state {
				continue
			}
			lastDiagLog[c.Name] = state
			comp := "antigravity"
			if c.Name == "tun_conflict" {
				comp = "route"
			}
			config.DefaultLogger().Log("WARN", comp, "diagnostic check failed name=%s code=%s summary=%q", c.Name, c.Code, c.Summary)
		} else {
			delete(lastDiagLog, c.Name)
		}
	}
}

// RunDiagnostics runs environment and daemon health checks.
func RunDiagnostics(paths *config.Paths, preferredPort int) []DiagnosticCheck {
	return RunDiagnosticsWithPort(paths, preferredPort, -1)
}

// RunDiagnosticsWithPort runs environment and daemon health checks, reusing knownPort if >= 0.
func RunDiagnosticsWithPort(paths *config.Paths, preferredPort, knownPort int) []DiagnosticCheck {
	var checks []DiagnosticCheck

	port := knownPort
	if port < 0 {
		port = FindHealthyPort(preferredPort, paths, true)
	}
	checks = append(checks, DiagnosticCheck{
		Name:    "proxy",
		OK:      port > 0,
		Summary: fmt.Sprintf("port=%d", port),
		Code:    "PROXY_DOWN",
		Hint:    "Run 'agyconnect up' to start the proxy daemon.",
	})

	caOK := false
	if paths != nil {
		_, e1 := os.Stat(filepath.Join(paths.CADir(), "ca.pem"))
		_, e2 := os.Stat(paths.CABundle())
		caOK = e1 == nil && e2 == nil
	}
	checks = append(checks, DiagnosticCheck{
		Name:    "ca",
		OK:      caOK,
		Summary: fmt.Sprintf("ready=%v", caOK),
		Code:    "CA_MISSING",
	})

	appPath := FindAntigravityApp()
	checks = append(checks, DiagnosticCheck{
		Name:    "antigravity_app",
		OK:      appPath != "",
		Summary: appPath,
		Code:    "APP_NOT_FOUND",
	})

	conflicts := DetectConflictingUnlockers(preferredPort, paths)
	checks = append(checks, DiagnosticCheck{
		Name:    "unlockers",
		OK:      len(conflicts) == 0,
		Summary: strings.Join(conflicts, ", "),
		Code:    "CONFLICTING_UNLOCKER",
	})

	foreignSettings := DetectForeignAntigravitySettingsProxy(preferredPort, port)
	settingsOK := foreignSettings == nil
	settingsSummary := "none"
	if foreignSettings != nil {
		settingsSummary = fmt.Sprintf("http.proxy=%s in %s", foreignSettings.Value, foreignSettings.Path)
	}
	checks = append(checks, DiagnosticCheck{
		Name:    "antigravity_settings_proxy",
		OK:      settingsOK,
		Summary: settingsSummary,
		Code:    "FOREIGN_SETTINGS_PROXY",
		Hint:    "Remove or clear http.proxy in Antigravity settings.json so it does not override AgyConnect's proxy.",
	})

	tunIP := netutil.DetectTUNConflict()
	vpnState, _ := vpn.LoadVPNState(paths)
	vpnRT, _ := vpn.LoadVPNRuntime(paths)
	builtInVPN := vpnState.Enabled || vpnRT.Running
	tunOK := tunIP == "" || !builtInVPN
	tunSummary := ""
	if tunIP != "" {
		if builtInVPN {
			tunSummary = fmt.Sprintf("%s (conflicts with built-in VPN)", tunIP)
		} else {
			tunSummary = fmt.Sprintf("External VPN active (%s)", tunIP)
		}
	}
	checks = append(checks, DiagnosticCheck{
		Name:    "tun_conflict",
		OK:      tunOK,
		Summary: tunSummary,
		Code:    "TUN_CONFLICT",
		Hint:    "Disable external TUN/VPN (e.g. NordVPN) while using AgyConnect's built-in VPN.",
	})

	svc := ServiceStatus(paths)
	checks = append(checks, DiagnosticCheck{
		Name:    "service",
		OK:      true,
		Summary: fmt.Sprintf("%s installed=%v enabled=%v", svc.Kind, svc.Installed, svc.Enabled),
	})

	logDiagnosticTransitions(checks)
	return checks
}
