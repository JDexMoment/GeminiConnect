//go:build windows

package launcher

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func startupVBSPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "AgyConnect Auto-Attach.vbs")
}

func legacyStartupCmdPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "AgyConnect Auto-Attach.cmd")
}

// ServiceStatus returns Windows Startup script status.
func ServiceStatus(_ *config.Paths) ServiceInfo {
	return serviceStatusWindows(startupVBSPath(), legacyStartupCmdPath())
}

func serviceMatchesExecutable(_ *config.Paths, exePath string) bool {
	if strings.TrimSpace(exePath) == "" {
		return true
	}
	vbsPath := startupVBSPath()
	if vbsPath == "" {
		return true
	}
	data, err := os.ReadFile(vbsPath)
	if err != nil {
		// If only legacy .cmd startup script exists, consider it outdated so EnableService migrates it.
		if leg := legacyStartupCmdPath(); leg != "" {
			if _, lErr := os.Stat(leg); lErr == nil {
				return false
			}
		}
		return true
	}
	text := decodeMaybeUTF16LE(data)
	return strings.Contains(strings.ToLower(text), strings.ToLower(exePath))
}

func decodeMaybeUTF16LE(data []byte) string {
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		body := data[2:]
		n := len(body) / 2
		u16 := make([]uint16, n)
		for i := 0; i < n; i++ {
			u16[i] = binary.LittleEndian.Uint16(body[i*2 : i*2+2])
		}
		return string(utf16.Decode(u16))
	}
	return string(data)
}

func serviceStatusWindows(vbsPath, legacyCmdPath string) ServiceInfo {
	if vbsPath == "" {
		return ServiceInfo{Kind: "windows-startup"}
	}
	if _, err := os.Stat(vbsPath); err == nil {
		return ServiceInfo{Kind: "windows-startup", Installed: true, Enabled: true}
	}
	if _, err := os.Stat(vbsPath + ".disabled"); err == nil {
		return ServiceInfo{Kind: "windows-startup", Installed: true, Enabled: false}
	}
	if legacyCmdPath != "" {
		if _, err := os.Stat(legacyCmdPath); err == nil {
			return ServiceInfo{Kind: "windows-startup", Installed: true, Enabled: true}
		}
	}
	return ServiceInfo{Kind: "windows-startup"}
}

// EnableService installs/enables a hidden Windows Startup VBScript launcher (no console flash)
// and starts the background watcher immediately.
func EnableService(paths *config.Paths, exePath string) error {
	if strings.TrimSpace(exePath) == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable path: %w", err)
		}
	}
	if err := enableServiceWindows(startupVBSPath(), legacyStartupCmdPath(), paths, exePath); err != nil {
		return err
	}
	startWatchDetached(paths, exePath)
	return nil
}

func startWatchDetached(paths *config.Paths, exePath string) {
	if paths != nil {
		watchPIDPath := filepath.Join(paths.BaseDir, "watch.pid")
		if pid := ReadPIDFile(watchPIDPath); pid > 0 && PIDAlive(pid) {
			return
		}
	}
	args := []string{"watch"}
	if paths != nil && paths.BaseDir != "" {
		args = append(args, "--dir", paths.BaseDir)
	}
	cmd := exec.Command(exePath, args...)
	configureDetachedDaemon(cmd)
	if paths != nil {
		cmd.Env = mergeEnv(os.Environ(), map[string]string{
			ManagedChildEnvKey: "1",
			"AGY_PROXY_DIR":    paths.BaseDir,
		})
	} else {
		cmd.Env = mergeEnv(os.Environ(), map[string]string{ManagedChildEnvKey: "1"})
	}
	if err := cmd.Start(); err == nil && cmd.Process != nil {
		_ = cmd.Process.Release()
	}
}

func encodeUTF16LEWithBOM(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	buf := make([]byte, 2+len(u16)*2)
	buf[0] = 0xFF
	buf[1] = 0xFE
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(buf[2+i*2:], v)
	}
	return buf
}

func enableServiceWindows(vbsPath, legacyCmdPath string, paths *config.Paths, exePath string) error {
	if vbsPath == "" {
		return fmt.Errorf("APPDATA not set")
	}
	if strings.TrimSpace(exePath) == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable path: %w", err)
		}
	}
	_ = os.Remove(vbsPath + ".disabled")
	if legacyCmdPath != "" {
		_ = os.Remove(legacyCmdPath)
		_ = os.Remove(legacyCmdPath + ".disabled")
	}

	escExe := strings.ReplaceAll(exePath, `"`, `""`)
	baseDir := ""
	if paths != nil {
		baseDir = strings.ReplaceAll(paths.BaseDir, `"`, `""`)
	}
	var cmdLine string
	if baseDir != "" {
		cmdLine = fmt.Sprintf(`""%s"" watch --dir ""%s""`, escExe, baseDir)
	} else {
		cmdLine = fmt.Sprintf(`""%s"" watch`, escExe)
	}
	content := fmt.Sprintf("Set WshShell = CreateObject(\"WScript.Shell\")\r\nWshShell.Run \"%s\", 0, False\r\n", cmdLine)
	return config.AtomicWriteFile(vbsPath, encodeUTF16LEWithBOM(content), 0o644)
}

// DisableService disables the Windows Startup script via .disabled marker and stops any running watcher.
func DisableService(paths *config.Paths) error {
	if err := disableServiceWindows(startupVBSPath(), legacyStartupCmdPath()); err != nil {
		return err
	}
	stopWatchProcess(paths)
	return nil
}

func disableServiceWindows(vbsPath, legacyCmdPath string) error {
	if legacyCmdPath != "" {
		_ = os.Remove(legacyCmdPath)
		_ = os.Remove(legacyCmdPath + ".disabled")
	}
	if vbsPath == "" {
		return nil
	}
	if _, err := os.Stat(vbsPath); err == nil {
		return os.Rename(vbsPath, vbsPath+".disabled")
	}
	return nil
}
