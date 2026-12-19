//go:build windows

package launcher

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

const (
	winLockfileFailImmediately = 0x1
	winLockfileExclusiveLock   = 0x2
)

var (
	procWinLockFileEx   = k32.NewProc("LockFileEx")
	procWinUnlockFileEx = k32.NewProc("UnlockFileEx")
)

func acquireGlobalTakeoverLock(ctx context.Context, lockPath string) (func(), error) {
	if err := config.EnsureDir(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open takeover lock %q: %w", lockPath, err)
	}

	for {
		var ov syscall.Overlapped
		r1, _, _ := procWinLockFileEx.Call(
			f.Fd(),
			uintptr(winLockfileExclusiveLock|winLockfileFailImmediately),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&ov)),
		)
		if r1 != 0 {
			return func() {
				var uov syscall.Overlapped
				_, _, _ = procWinUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&uov)))
				_ = f.Close()
			}, nil
		}
		if ctx.Err() != nil {
			_ = f.Close()
			return nil, fmt.Errorf("acquire takeover lock: %w", ctx.Err())
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, fmt.Errorf("acquire takeover lock: %w", ctx.Err())
		case <-time.After(40 * time.Millisecond):
		}
	}
}

func stopPIDs(_ context.Context, pids []int) {
	for _, pid := range pids {
		if PIDAlive(pid) {
			_ = StopProcessTree(pid)
		}
	}
}

// ListOverlappingInstancePIDs returns PIDs of other running persistent AgyConnect instances on Windows
// (default UI, web, menu, proxy, watch), excluding short-lived CLI commands such as exec or shim.
func ListOverlappingInstancePIDs() []int {
	self := os.Getpid()
	exeReal, exeBase := selfExecutableNames()
	filterName := "agyconnect.exe"
	wqlEscape := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `'`, `\'`)
		return s
	}
	psFilter := "Name='agyconnect.exe'"
	if exeBase != "" && !strings.EqualFold(exeBase, filterName) {
		psFilter = fmt.Sprintf("Name='agyconnect.exe' OR Name='%s'", wqlEscape(exeBase))
	}
	psSingleQuote := func(s string) string {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	script := fmt.Sprintf(`Get-CimInstance Win32_Process -Filter %s | ForEach-Object { "$($_.ProcessId)|$($_.ExecutablePath)|$($_.CommandLine)" }`, psSingleQuote(psFilter))
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		// Do not blindly kill all agyconnect.exe processes (which could include `exec` or `update`)
		// when PowerShell/CIM times out or is unavailable; PID files are still handled directly.
		config.LogInfo("launcher", "overlapping instance scan skipped: %v", err)
		return nil
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 3 {
			continue
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(parts[0]))
		if convErr != nil || pid <= 0 || pid == self {
			continue
		}
		exePath := strings.TrimSpace(parts[1])
		cmdLine := strings.TrimSpace(parts[2])
		if exePath != "" && !isSelfBinaryPath(exePath, exeReal, exeBase) {
			continue
		}
		if cmdLine == "" {
			pids = append(pids, pid)
			continue
		}
		args := extractArgsAfterExe(cmdLine, exePath)
		if isPersistentAgyConnectArgs(args) {
			pids = append(pids, pid)
		}
	}
	return pids
}

func ensureWatchRunningAfterTakeover(paths *config.Paths, exePath string) {
	startWatchDetached(paths, exePath)
}

// ListSelfBinaryPIDs returns PIDs of all other running AgyConnect processes on Windows.
func ListSelfBinaryPIDs() []int {
	snap, _, _ := procCreateToolhelpSnapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return nil
	}
	defer procCloseHandle.Call(snap)

	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))
	r1, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	if r1 == 0 {
		return nil
	}

	self := os.Getpid()
	_, exeBase := selfExecutableNames()
	exeBaseLower := strings.ToLower(exeBase)
	var pids []int
	for {
		pid := int(pe.ProcessID)
		if pid > 0 && pid != self {
			name := strings.ToLower(syscall.UTF16ToString(pe.ExeFile[:]))
			if name == "agyconnect.exe" || (exeBaseLower != "" && name == exeBaseLower) {
				pids = append(pids, pid)
			}
		}
		r2, _, _ := procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&pe)))
		if r2 == 0 {
			break
		}
	}
	return pids
}
