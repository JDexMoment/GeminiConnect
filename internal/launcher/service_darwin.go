//go:build darwin

package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func darwinLaunchAgentsDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents")
}

func darwinPlistPathsIn(dir string) (mainPlist, legacyWatchPlist string) {
	return filepath.Join(dir, "com.agy-proxy.plist"), filepath.Join(dir, "com.agy-proxy.watchdog.plist")
}

// ServiceStatus checks the macOS LaunchAgent status.
func ServiceStatus(_ *config.Paths) ServiceInfo {
	return serviceStatusDarwin(darwinLaunchAgentsDir())
}

func serviceMatchesExecutable(_ *config.Paths, exePath string) bool {
	if strings.TrimSpace(exePath) == "" {
		return true
	}
	p, _ := darwinPlistPathsIn(darwinLaunchAgentsDir())
	data, err := os.ReadFile(p)
	if err != nil {
		return true
	}
	want := "<string>" + xmlEscape(exePath) + "</string>"
	return strings.Contains(string(data), want)
}

func serviceStatusDarwin(dir string) ServiceInfo {
	p, _ := darwinPlistPathsIn(dir)
	_, pOK := os.Stat(p)
	_, pDis := os.Stat(p + ".disabled")
	installed := pOK == nil || pDis == nil
	enabled := pOK == nil
	return ServiceInfo{Kind: "launchd", Installed: installed, Enabled: enabled}
}

// EnableService installs and loads the com.agy-proxy LaunchAgent.
func EnableService(paths *config.Paths, exePath string) error {
	return enableServiceDarwin(darwinLaunchAgentsDir(), paths, exePath, func(args ...string) error {
		return exec.Command("launchctl", args...).Run()
	})
}

func enableServiceDarwin(dir string, paths *config.Paths, exePath string, runLaunchctl func(args ...string) error) error {
	if strings.TrimSpace(exePath) == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable path: %w", err)
		}
	}
	p, legacyWatch := darwinPlistPathsIn(dir)
	_ = os.Remove(p + ".disabled")
	if _, err := os.Stat(legacyWatch); err == nil {
		if runLaunchctl != nil {
			_ = runLaunchctl("unload", legacyWatch)
		}
		_ = os.Remove(legacyWatch)
	}
	_ = os.Remove(legacyWatch + ".disabled")

	content := renderDarwinPlist("com.agy-proxy", exePath, "watch", paths)
	if err := config.AtomicWriteFile(p, []byte(content), 0o644); err != nil {
		return err
	}
	if runLaunchctl != nil {
		domain := fmt.Sprintf("gui/%d", os.Getuid())
		_ = runLaunchctl("bootout", domain, p)
		_ = runLaunchctl("unload", p)
		if err := runLaunchctl("bootstrap", domain, p); err != nil {
			if loadErr := runLaunchctl("load", "-w", p); loadErr != nil {
				_ = os.Remove(p)
				return fmt.Errorf("launchctl bootstrap/load %s: %w", p, loadErr)
			}
		}
	}
	return nil
}

// DisableService unloads and marks the LaunchAgent as .disabled.
func DisableService(paths *config.Paths) error {
	if err := disableServiceDarwin(darwinLaunchAgentsDir(), func(args ...string) error {
		return exec.Command("launchctl", args...).Run()
	}); err != nil {
		return err
	}
	stopWatchProcess(paths)
	return nil
}

func disableServiceDarwin(dir string, runLaunchctl func(args ...string) error) error {
	p, legacyWatch := darwinPlistPathsIn(dir)
	if _, err := os.Stat(legacyWatch); err == nil {
		if runLaunchctl != nil {
			_ = runLaunchctl("unload", legacyWatch)
		}
		_ = os.Remove(legacyWatch)
	}
	_ = os.Remove(legacyWatch + ".disabled")

	if _, err := os.Stat(p); err == nil {
		if runLaunchctl != nil {
			domain := fmt.Sprintf("gui/%d", os.Getuid())
			_ = runLaunchctl("bootout", domain, p)
			_ = runLaunchctl("unload", "-w", p)
		}
		if err := os.Rename(p, p+".disabled"); err != nil {
			return err
		}
	}
	return nil
}

func renderDarwinPlist(label, exePath, subcmd string, paths *config.Paths) string {
	baseDir := ""
	if paths != nil {
		baseDir = paths.BaseDir
	}
	args := []string{exePath, subcmd}
	if baseDir != "" {
		args = append(args, "--dir", baseDir)
	}
	var argXML strings.Builder
	for _, a := range args {
		argXML.WriteString("<string>")
		argXML.WriteString(xmlEscape(a))
		argXML.WriteString("</string>")
	}
	var envEntries strings.Builder
	envEntries.WriteString("<key>PATH</key><string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>")
	if baseDir != "" {
		fmt.Fprintf(&envEntries, "<key>AGY_PROXY_DIR</key><string>%s</string>", xmlEscape(baseDir))
	}
	envBlock := fmt.Sprintf("<key>EnvironmentVariables</key><dict>%s</dict>\n", envEntries.String())
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array>%s</array>
%s<key>RunAtLoad</key><true/><key>KeepAlive</key><true/><key>ThrottleInterval</key><integer>10</integer>
</dict></plist>
`, xmlEscape(label), argXML.String(), envBlock)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}
