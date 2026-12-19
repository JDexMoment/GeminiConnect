package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Paths resolves all runtime directories and files under a single base directory.
type Paths struct {
	BaseDir string
}

// ResolvePaths determines the base directory from overrideDir, AGY_PROXY_DIR, or ~/.config/agy-proxy.
func ResolvePaths(overrideDir string) (*Paths, error) {
	dir := strings.TrimSpace(overrideDir)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("AGY_PROXY_DIR"))
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve user home dir: %w", err)
		}
		dir = filepath.Join(home, ".config", "agy-proxy")
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve absolute base dir %q: %w", dir, err)
	}
	return &Paths{BaseDir: abs}, nil
}

// CADir returns the directory storing CA and leaf certificates.
func (p *Paths) CADir() string { return filepath.Join(p.BaseDir, "ca") }

// CACert returns the path to the root CA certificate.
func (p *Paths) CACert() string { return filepath.Join(p.CADir(), "ca.crt") }

// CAKey returns the path to the root CA private key.
func (p *Paths) CAKey() string { return filepath.Join(p.CADir(), "ca.key") }

// CABundle returns the path to the combined CA bundle PEM.
func (p *Paths) CABundle() string { return filepath.Join(p.CADir(), "ca-bundle.pem") }

// LeafDir returns the directory for cached MITM leaf certificates.
func (p *Paths) LeafDir() string { return filepath.Join(p.CADir(), "leaves") }

// PortFile returns the path to the active proxy port file.
func (p *Paths) PortFile() string { return filepath.Join(p.BaseDir, "proxy.port") }

// PIDFile returns the path to the proxy PID file.
func (p *Paths) PIDFile() string { return filepath.Join(p.BaseDir, "proxy.pid") }

// TokenFile returns the path to the proxy control API token file.
func (p *Paths) TokenFile() string { return filepath.Join(p.BaseDir, "proxy.token") }

// LogFile returns the path to the proxy log file.
func (p *Paths) LogFile() string { return filepath.Join(p.BaseDir, "proxy.log") }

// TrafficLogFile returns the path to the Antigravity traffic capture JSONL file.
func (p *Paths) TrafficLogFile() string { return filepath.Join(p.BaseDir, "antigravity-traffic.jsonl") }

// TrafficPausedFile returns the marker file path indicating traffic capture is paused.
func (p *Paths) TrafficPausedFile() string { return filepath.Join(p.BaseDir, "traffic_paused") }

// ProxyDirTag returns a short deterministic tag for baseDir so proxy health checks
// can distinguish daemons belonging to separate state directories.
func ProxyDirTag(baseDir string) string {
	clean := filepath.Clean(strings.TrimSpace(baseDir))
	if clean == "" || clean == "." {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		clean = resolved
	}
	sum := sha256.Sum256([]byte(clean))
	return hex.EncodeToString(sum[:6])
}

// AccountsDir returns the directory storing persisted account snapshots.
func (p *Paths) AccountsDir() string { return filepath.Join(p.BaseDir, "accounts") }

// VPNStateFile returns the path to the persisted VPN state file.
func (p *Paths) VPNStateFile() string { return filepath.Join(p.BaseDir, "vpn_state.json") }

// VPNRuntimeFile returns the path to the active VPN runtime state file.
func (p *Paths) VPNRuntimeFile() string { return filepath.Join(p.BaseDir, "vpn_runtime.json") }

// XrayBinDir returns the directory storing downloaded xray binaries.
func (p *Paths) XrayBinDir() string { return filepath.Join(p.BaseDir, "bin") }

// ShimsDir returns the directory storing transparent CLI wrapper shims (e.g. agy).
func (p *Paths) ShimsDir() string { return filepath.Join(p.BaseDir, "shims") }

// ShimPath returns the path to the agy CLI shim inside ShimsDir.
func (p *Paths) ShimPath() string {
	name := "agy"
	if runtime.GOOS == "windows" {
		name = "agy.exe"
	}
	return filepath.Join(p.ShimsDir(), name)
}

// ShimDisabledFile returns the marker file indicating the user uninstalled the agy shim.
func (p *Paths) ShimDisabledFile() string { return filepath.Join(p.BaseDir, ".shim_disabled") }

// ConfigsFile returns the path to the saved proxy/VPN configs file.
func (p *Paths) ConfigsFile() string { return filepath.Join(p.BaseDir, "configs.txt") }

// EnsureDir creates path and any missing parents with perm.
func EnsureDir(path string, perm os.FileMode) error {
	if err := os.MkdirAll(path, perm); err != nil {
		return fmt.Errorf("create directory %q: %w", path, err)
	}
	return nil
}

// AtomicWriteFile writes data to a temporary file in the same directory, sets perm, and renames it into place.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("atomic write: empty path")
	}
	if strings.Contains(path, "..") {
		return fmt.Errorf("atomic write: path traversal not allowed in %q", path)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve path %q: %w", path, err)
	}
	if strings.Contains(absPath, "..") {
		return fmt.Errorf("atomic write: path traversal not allowed in %q", absPath)
	}
	dir := filepath.Dir(absPath)
	if err := EnsureDir(dir, 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %q: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file %q: %w", tmpName, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file %q: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file %q: %w", tmpName, err)
	}
	if err := replaceFile(tmpName, absPath); err != nil {
		return fmt.Errorf("rename %q to %q: %w", tmpName, absPath, err)
	}
	cleanup = false
	return nil
}

func replaceFile(tmpName, destPath string) error {
	if strings.Contains(destPath, "..") {
		return fmt.Errorf("invalid destination path %q", destPath)
	}
	if runtime.GOOS != "windows" {
		return os.Rename(tmpName, destPath)
	}

	backoffs := []time.Duration{
		100 * time.Millisecond,
		200 * time.Millisecond,
		400 * time.Millisecond,
		600 * time.Millisecond,
		800 * time.Millisecond,
		1000 * time.Millisecond,
	}
	var lastErr error
	for _, wait := range backoffs {
		if err := os.Rename(tmpName, destPath); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(wait)
	}

	if _, statErr := os.Stat(destPath); statErr == nil {
		_ = os.Chmod(destPath, 0o666)
		oldTmp, tmpErr := os.CreateTemp(filepath.Dir(destPath), ".old-*")
		if tmpErr == nil {
			oldPath := oldTmp.Name()
			_ = oldTmp.Close()
			_ = os.Remove(oldPath)
			if err := os.Rename(destPath, oldPath); err == nil {
				if err := os.Rename(tmpName, destPath); err == nil {
					_ = os.Remove(oldPath)
					return nil
				} else {
					lastErr = err
					_ = os.Rename(oldPath, destPath)
				}
			}
		}
	}
	return lastErr
}

// IsHeadless reports whether the current environment has no interactive desktop session.
func IsHeadless() bool {
	if strings.TrimSpace(os.Getenv("AGY_HEADLESS")) == "1" {
		return true
	}
	if runtime.GOOS != "windows" {
		if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
			return true
		}
	}
	if runtime.GOOS == "linux" {
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return true
		}
	}
	return false
}
