//go:build linux

package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

type linuxServicePathsConfig struct {
	isRoot        bool
	unitPath      string
	legacyUnit    string
	autostartPath string
}

func defaultLinuxServicePaths() linuxServicePathsConfig {
	if os.Geteuid() == 0 {
		return linuxServicePathsConfig{
			isRoot:   true,
			unitPath: "/etc/systemd/system/agyconnect.service",
		}
	}
	home, _ := os.UserHomeDir()
	return linuxServicePathsConfig{
		isRoot:        false,
		unitPath:      filepath.Join(home, ".config", "systemd", "user", "agy-proxy.service"),
		legacyUnit:    filepath.Join(home, ".config", "systemd", "user", "agy-proxy-watch.service"),
		autostartPath: filepath.Join(home, ".config", "autostart", "agyconnect.desktop"),
	}
}

// ServiceStatus returns Linux systemd (or XDG autostart) service status.
func ServiceStatus(_ *config.Paths) ServiceInfo {
	_, hasSystemctl := exec.LookPath("systemctl")
	return serviceStatusLinux(defaultLinuxServicePaths(), hasSystemctl == nil)
}

func serviceMatchesExecutable(_ *config.Paths, exePath string) bool {
	if strings.TrimSpace(exePath) == "" {
		return true
	}
	cfg := defaultLinuxServicePaths()
	_, hasSystemctl := exec.LookPath("systemctl")
	target := cfg.unitPath
	if !cfg.isRoot && hasSystemctl != nil && cfg.autostartPath != "" {
		target = cfg.autostartPath
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return true
	}
	return linuxServiceContentMatchesExe(string(data), exePath, !cfg.isRoot && hasSystemctl != nil)
}

func linuxServiceContentMatchesExe(content, exePath string, isDesktop bool) bool {
	key := "ExecStart="
	if isDesktop {
		key = "Exec="
	}
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, key) {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(line, key))
		if !isDesktop {
			val = strings.TrimLeft(val, "-@:+!")
		}
		tokens := splitCommandLine(val)
		if len(tokens) == 0 {
			continue
		}
		execToken := strings.ReplaceAll(tokens[0], "%%", "%")
		if execToken == exePath {
			return true
		}
	}
	return false
}

func serviceStatusLinux(cfg linuxServicePathsConfig, hasSystemctl bool) ServiceInfo {
	kind := "systemd-user"
	if cfg.isRoot {
		kind = "systemd-system"
	} else if !hasSystemctl && cfg.autostartPath != "" {
		kind = "xdg-autostart"
		_, ok := os.Stat(cfg.autostartPath)
		_, dis := os.Stat(cfg.autostartPath + ".disabled")
		return ServiceInfo{
			Kind:      kind,
			Installed: ok == nil || dis == nil,
			Enabled:   ok == nil,
		}
	}
	_, ok := os.Stat(cfg.unitPath)
	_, dis := os.Stat(cfg.unitPath + ".disabled")
	return ServiceInfo{
		Kind:      kind,
		Installed: ok == nil || dis == nil,
		Enabled:   ok == nil,
	}
}

// EnableService writes and enables the Linux auto-start service.
func EnableService(paths *config.Paths, exePath string) error {
	_, hasSystemctl := exec.LookPath("systemctl")
	return enableServiceLinux(defaultLinuxServicePaths(), paths, exePath, hasSystemctl == nil, func(args ...string) error {
		return exec.Command("systemctl", args...).Run()
	})
}

func enableServiceLinux(
	cfg linuxServicePathsConfig,
	paths *config.Paths,
	exePath string,
	hasSystemctl bool,
	runSystemctl func(args ...string) error,
) error {
	if strings.TrimSpace(exePath) == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable path: %w", err)
		}
	}
	if cfg.isRoot {
		sudoUser := strings.TrimSpace(os.Getenv("SUDO_USER"))
		if sudoUser == "" || sudoUser == "root" {
			return fmt.Errorf("refusing to install desktop service as root without SUDO_USER; run as your normal user")
		}
	}
	baseDir := ""
	if paths != nil {
		baseDir = paths.BaseDir
	}

	if !cfg.isRoot && !hasSystemctl && cfg.autostartPath != "" {
		_ = os.Remove(cfg.autostartPath + ".disabled")
		execLine := quoteDesktopExec(exePath, baseDir)
		desktop := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=AgyConnect\nComment=AgyConnect Proxy & Auto-Attach Watcher\nExec=%s\nTerminal=false\nX-GNOME-Autostart-enabled=true\n", execLine)
		return config.AtomicWriteFile(cfg.autostartPath, []byte(desktop), 0o644)
	}

	_ = os.Remove(cfg.unitPath + ".disabled")
	if cfg.legacyUnit != "" {
		if hasSystemctl && runSystemctl != nil {
			_ = runSystemctl("--user", "disable", "--now", filepath.Base(cfg.legacyUnit))
		}
		_ = os.Remove(cfg.legacyUnit)
		_ = os.Remove(cfg.legacyUnit + ".disabled")
	}

	systemdEsc := func(s string) string {
		return strings.ReplaceAll(s, "%", "%%")
	}
	execStart := fmt.Sprintf("%q watch", systemdEsc(exePath))
	if baseDir != "" {
		execStart = fmt.Sprintf("%q watch --dir %q", systemdEsc(exePath), systemdEsc(baseDir))
	}
	envLine := ""
	if baseDir != "" {
		envLine = fmt.Sprintf("Environment=AGY_PROXY_DIR=%q\n", systemdEsc(baseDir))
	}
	userLine := ""
	wantedBy := "default.target"
	if cfg.isRoot {
		wantedBy = "multi-user.target"
		if sudoUser := strings.TrimSpace(os.Getenv("SUDO_USER")); sudoUser != "" && sudoUser != "root" {
			userLine = fmt.Sprintf("User=%s\n", sudoUser)
		}
	}
	unitText := fmt.Sprintf("[Unit]\nDescription=AgyConnect Service\nAfter=network.target\n\n[Service]\n%s%sExecStart=%s\nRestart=always\nRestartSec=3\n\n[Install]\nWantedBy=%s\n",
		userLine, envLine, execStart, wantedBy)
	if err := config.AtomicWriteFile(cfg.unitPath, []byte(unitText), 0o644); err != nil {
		return err
	}
	if hasSystemctl && runSystemctl != nil {
		unitName := filepath.Base(cfg.unitPath)
		var reloadArgs, enableArgs []string
		if cfg.isRoot {
			reloadArgs = []string{"daemon-reload"}
			enableArgs = []string{"enable", "--now", unitName}
		} else {
			reloadArgs = []string{"--user", "daemon-reload"}
			enableArgs = []string{"--user", "enable", "--now", unitName}
		}
		if err := runSystemctl(reloadArgs...); err != nil {
			_ = os.Remove(cfg.unitPath)
			return fmt.Errorf("systemctl %s: %w", strings.Join(reloadArgs, " "), err)
		}
		if err := runSystemctl(enableArgs...); err != nil {
			_ = os.Remove(cfg.unitPath)
			return fmt.Errorf("systemctl %s: %w", strings.Join(enableArgs, " "), err)
		}
	}
	return nil
}

// DisableService stops/disables the Linux auto-start service and marks it .disabled.
func DisableService(paths *config.Paths) error {
	_, hasSystemctl := exec.LookPath("systemctl")
	if err := disableServiceLinux(defaultLinuxServicePaths(), hasSystemctl == nil, func(args ...string) error {
		return exec.Command("systemctl", args...).Run()
	}); err != nil {
		return err
	}
	stopWatchProcess(paths)
	return nil
}

func disableServiceLinux(
	cfg linuxServicePathsConfig,
	hasSystemctl bool,
	runSystemctl func(args ...string) error,
) error {
	if hasSystemctl && runSystemctl != nil {
		unitName := filepath.Base(cfg.unitPath)
		if cfg.isRoot {
			_ = runSystemctl("disable", "--now", unitName)
		} else {
			_ = runSystemctl("--user", "disable", "--now", unitName)
			if cfg.legacyUnit != "" {
				_ = runSystemctl("--user", "disable", "--now", filepath.Base(cfg.legacyUnit))
			}
		}
	}
	if cfg.legacyUnit != "" {
		_ = os.Remove(cfg.legacyUnit)
		_ = os.Remove(cfg.legacyUnit + ".disabled")
	}
	if _, err := os.Stat(cfg.unitPath); err == nil {
		if err := os.Rename(cfg.unitPath, cfg.unitPath+".disabled"); err != nil {
			return err
		}
		if hasSystemctl && runSystemctl != nil {
			if cfg.isRoot {
				_ = runSystemctl("daemon-reload")
			} else {
				_ = runSystemctl("--user", "daemon-reload")
			}
		}
	}
	if cfg.autostartPath != "" {
		if _, err := os.Stat(cfg.autostartPath); err == nil {
			if err := os.Rename(cfg.autostartPath, cfg.autostartPath+".disabled"); err != nil {
				return err
			}
		}
	}
	return nil
}

func quoteDesktopExec(exePath, baseDir string) string {
	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		s = strings.ReplaceAll(s, `%`, `%%`)
		return `"` + s + `"`
	}
	if baseDir != "" {
		return esc(exePath) + " watch --dir " + esc(baseDir)
	}
	return esc(exePath) + " watch"
}
