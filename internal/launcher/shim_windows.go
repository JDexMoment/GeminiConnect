//go:build windows

package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
)

const (
	hwndBroadcast  = uintptr(0xffff)
	wmSettingChange = uintptr(0x001A)
	smtoAbortIfHung = uintptr(0x0002)
)

func installShimBinary(exePath, shimPath string) error {
	srcInfo, err := os.Stat(exePath)
	if err != nil {
		return fmt.Errorf("stat %q: %w", exePath, err)
	}
	if dstInfo, dstErr := os.Stat(shimPath); dstErr == nil {
		if os.SameFile(srcInfo, dstInfo) || (srcInfo.Size() == dstInfo.Size() && srcInfo.ModTime().Equal(dstInfo.ModTime())) {
			return nil
		}
	}
	// Replace existing file atomically via copy (or hardlink when no file exists yet).
	if _, err := os.Stat(shimPath); os.IsNotExist(err) {
		if linkErr := os.Link(exePath, shimPath); linkErr == nil {
			return nil
		}
	}
	return copyExecutableAtomic(exePath, shimPath)
}

func ensureShimPathInShell(shimsDir string) ([]string, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer k.Close()

	cur, valType, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return nil, fmt.Errorf("read HKCU\\Environment\\Path: %w", err)
	}
	if valType == 0 {
		valType = registry.EXPAND_SZ
	}
	parts := splitWinPath(cur)
	if len(parts) > 0 && isSameDir(parts[0], shimsDir) {
		return nil, nil
	}
	filtered := make([]string, 0, len(parts)+1)
	filtered = append(filtered, filepath.Clean(shimsDir))
	for _, p := range parts {
		if !isSameDir(p, shimsDir) {
			filtered = append(filtered, p)
		}
	}
	next := strings.Join(filtered, ";")
	if err := setWinEnvString(k, "Path", next, valType); err != nil {
		return nil, err
	}
	broadcastWinEnvChange()
	return []string{`HKCU\Environment\Path`}, nil
}

func removeShimPathFromShell(shimsDir string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer k.Close()

	cur, valType, err := k.GetStringValue("Path")
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return fmt.Errorf("read HKCU\\Environment\\Path: %w", err)
	}
	parts := splitWinPath(cur)
	filtered := make([]string, 0, len(parts))
	changed := false
	for _, p := range parts {
		if isSameDir(p, shimsDir) {
			changed = true
			continue
		}
		filtered = append(filtered, p)
	}
	if !changed {
		return nil
	}
	if err := setWinEnvString(k, "Path", strings.Join(filtered, ";"), valType); err != nil {
		return err
	}
	broadcastWinEnvChange()
	return nil
}

func splitWinPath(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ";") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func setWinEnvString(k registry.Key, name, val string, valType uint32) error {
	if valType == registry.SZ {
		return k.SetStringValue(name, val)
	}
	return k.SetExpandStringValue(name, val)
}

func broadcastWinEnvChange() {
	envPtr, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeoutW.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		2000,
		uintptr(unsafe.Pointer(&result)),
	)
}
