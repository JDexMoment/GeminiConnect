//go:build windows

package launcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"golang.org/x/sys/windows"
)

const (
	th32csSnapProcess              = 0x00000002
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259
	hkeyLocalMachine               = uintptr(0x80000002)
	hkeyCurrentUser                = uintptr(0x80000001)
	keyRead                        = 0x20019
)

var (
	k32                        = syscall.NewLazyDLL("kernel32.dll")
	advapi32                   = syscall.NewLazyDLL("advapi32.dll")
	procCreateToolhelpSnapshot = k32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW        = k32.NewProc("Process32FirstW")
	procProcess32NextW         = k32.NewProc("Process32NextW")
	procCloseHandle            = k32.NewProc("CloseHandle")
	procOpenProcess            = k32.NewProc("OpenProcess")
	procGetExitCodeProcess     = k32.NewProc("GetExitCodeProcess")
	procRegOpenKeyExW          = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW       = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey            = advapi32.NewProc("RegCloseKey")
)

type processEntry32W struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

var windowsAntigravityExeNames = []string{
	"Antigravity.exe",
	"Antigravity IDE.exe",
}

func isWindowsAntigravityExe(exe string) bool {
	for _, name := range windowsAntigravityExeNames {
		if strings.EqualFold(exe, name) {
			return true
		}
	}
	return false
}

// FindAntigravityApp locates Antigravity.exe or Antigravity IDE.exe on Windows.
func FindAntigravityApp() string {
	if env := strings.TrimSpace(os.Getenv("AGY_APP_PATH")); env != "" {
		if info, err := os.Stat(env); err == nil && !info.IsDir() {
			return env
		}
	}
	for _, exeName := range windowsAntigravityExeNames {
		if p, err := exec.LookPath(exeName); err == nil {
			return p
		}
	}
	var roots []string
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		roots = append(roots,
			filepath.Join(v, "Programs", "Antigravity"),
			filepath.Join(v, "Programs", "Antigravity IDE"),
		)
	}
	for _, envKey := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if v := os.Getenv(envKey); v != "" {
			roots = append(roots,
				filepath.Join(v, "Antigravity"),
				filepath.Join(v, "Antigravity IDE"),
			)
		}
	}
	for _, root := range roots {
		for _, exeName := range windowsAntigravityExeNames {
			c := filepath.Join(root, exeName)
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c
			}
		}
	}
	for _, hive := range []uintptr{hkeyCurrentUser, hkeyLocalMachine} {
		for _, exeName := range windowsAntigravityExeNames {
			if p := readRegAppPath(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exeName); p != "" {
				return p
			}
		}
	}
	return ""
}

func readRegAppPath(hive uintptr, subkey string) string {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return ""
	}
	var hKey uintptr
	r1, _, _ := procRegOpenKeyExW.Call(hive, uintptr(unsafe.Pointer(sk)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r1 != 0 || hKey == 0 {
		return ""
	}
	defer procRegCloseKey.Call(hKey)

	var buf [520]uint16
	bufBytes := uint32(len(buf) * 2)
	var typ uint32
	r2, _, _ := procRegQueryValueExW.Call(hKey, 0, 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bufBytes)))
	if r2 != 0 {
		return ""
	}
	p := strings.Trim(syscall.UTF16ToString(buf[:]), `" `)
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return p
	}
	return ""
}

// ListAntigravityProcessPairs returns [pid, ppid] pairs for all running Antigravity.exe processes.
func ListAntigravityProcessPairs() [][2]int {
	pairs, _ := listWindowsProcessSnapshot()
	return pairs
}

func listWindowsProcessSnapshot() ([][2]int, map[int]int) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil
	}
	snap, _, _ := procCreateToolhelpSnapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return nil, nil
	}
	defer procCloseHandle.Call(snap)

	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))
	r1, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	if r1 == 0 {
		return nil, nil
	}

	var pairs [][2]int
	parentOf := make(map[int]int)
	for {
		pid := int(pe.ProcessID)
		ppid := int(pe.ParentProcessID)
		if pid > 0 {
			parentOf[pid] = ppid
		}
		exe := strings.ToLower(syscall.UTF16ToString(pe.ExeFile[:]))
		if isWindowsAntigravityExe(exe) && windowsProcessOwnedBy(pe.ProcessID, user.User.Sid) {
			pairs = append(pairs, [2]int{pid, ppid})
		}
		pe.Size = uint32(unsafe.Sizeof(pe))
		r2, _, _ := procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&pe)))
		if r2 == 0 {
			break
		}
	}
	return pairs, parentOf
}

// ListAntigravityPIDs returns root PIDs for running Antigravity processes.
func ListAntigravityPIDs() []int {
	pairs := ListAntigravityProcessPairs()
	if len(pairs) == 0 {
		return nil
	}
	all := make(map[int]bool, len(pairs))
	for _, p := range pairs {
		all[p[0]] = true
	}
	var roots []int
	for _, p := range pairs {
		if !all[p[1]] {
			roots = append(roots, p[0])
		}
	}
	if len(roots) == 0 {
		for _, p := range pairs {
			roots = append(roots, p[0])
		}
	}
	return roots
}

// PIDAlive reports whether pid is currently running.
func PIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer procCloseHandle.Call(h)

	var code uint32
	r1, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
	return r1 != 0 && code == stillActive
}

// StopProcessTree terminates pid and its child processes.
func StopProcessTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func findUnattachedAntigravity(paths *config.Paths, persist bool) []int {
	pairs, parentOf := listWindowsProcessSnapshot()
	if len(pairs) == 0 {
		return nil
	}
	attached := ReadAttachedPIDs(paths)
	unattached, updatedAttached, changed := findUnattachedFromSnapshot(pairs, parentOf, attached)
	if persist && changed {
		var list []int
		for pid := range updatedAttached {
			if !attached[pid] {
				list = append(list, pid)
			}
		}
		AddAttachedPIDs(paths, list)
	}
	return unattached
}

func findUnattachedFromSnapshot(pairs [][2]int, parentOf map[int]int, attached map[int]bool) ([]int, map[int]bool, bool) {
	att := make(map[int]bool, len(attached))
	for pid, ok := range attached {
		if ok {
			att[pid] = true
		}
	}
	changed := false

	// Walk full OS ancestor chains (e.g. Antigravity.exe -> language_server.exe -> cmd.exe -> Antigravity.exe)
	// so sidecar/helper Antigravity.exe descendants inherit attachment from the attached root.
	for _, p := range pairs {
		pid := p[0]
		if att[pid] {
			continue
		}
		cur := p[1]
		visited := map[int]bool{pid: true}
		for steps := 0; steps < 32 && cur > 0 && !visited[cur]; steps++ {
			visited[cur] = true
			if att[cur] {
				att[pid] = true
				changed = true
				break
			}
			next, ok := parentOf[cur]
			if !ok {
				break
			}
			cur = next
		}
	}

	all := make(map[int]bool, len(pairs))
	for _, p := range pairs {
		all[p[0]] = true
	}
	var unattached []int
	for _, p := range pairs {
		if !all[p[1]] && !att[p[0]] {
			unattached = append(unattached, p[0])
		}
	}
	return unattached, att, changed
}

// QuitAntigravity stops all running Antigravity process trees within timeout.
func QuitAntigravity(timeout time.Duration) bool {
	pids := ListAntigravityPIDs()
	for _, pid := range pids {
		cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Run()
	}
	gracefulWait := timeout / 2
	if gracefulWait > 2500*time.Millisecond {
		gracefulWait = 2500 * time.Millisecond
	}
	graceDeadline := time.Now().Add(gracefulWait)
	for time.Now().Before(graceDeadline) {
		if len(ListAntigravityPIDs()) == 0 {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	for _, pid := range ListAntigravityPIDs() {
		_ = StopProcessTree(pid)
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(ListAntigravityPIDs()) == 0 {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return len(ListAntigravityPIDs()) == 0
}

// LaunchAntigravity starts Antigravity detached with env and records its live Electron PID tree.
func LaunchAntigravity(appPath string, env map[string]string, paths *config.Paths) error {
	cmd := exec.Command(appPath)
	cmd.Env = mergeEnv(os.Environ(), env)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	rootPID := cmd.Process.Pid
	_ = cmd.Process.Release()

	if len(env) > 0 && paths != nil {
		// Record rootPID immediately so background auto-attach does not treat the
		// newly launched process as unattached while Electron spawns child processes.
		AddAttachedPIDs(paths, []int{rootPID})
		seen := map[int]bool{rootPID: true}
		attached := []int{rootPID}
		deadline := time.Now().Add(8 * time.Second)
		stablePolls := 0
		for time.Now().Before(deadline) {
			pairs, parentOf := listWindowsProcessSnapshot()
			descendants := collectDescendantPIDsFromSnapshot(rootPID, pairs, parentOf)
			added := false
			for _, pid := range descendants {
				if !seen[pid] {
					seen[pid] = true
					attached = append(attached, pid)
					added = true
				}
			}
			if len(descendants) > 0 && !added {
				stablePolls++
				if stablePolls >= 3 {
					break
				}
			} else {
				stablePolls = 0
			}
			time.Sleep(250 * time.Millisecond)
		}
		AddAttachedPIDs(paths, attached)
	}
	return nil
}

func collectDescendantPIDsFromSnapshot(rootPID int, pairs [][2]int, parentOf map[int]int) []int {
	if rootPID <= 0 {
		return nil
	}
	descendant := map[int]bool{rootPID: true}
	for {
		added := false
		for _, p := range pairs {
			pid, ppid := p[0], p[1]
			if pid <= 0 || descendant[pid] {
				continue
			}
			if descendant[ppid] {
				descendant[pid] = true
				added = true
				continue
			}
			cur := ppid
			visited := map[int]bool{pid: true}
			for steps := 0; steps < 32 && cur > 0 && !visited[cur]; steps++ {
				if descendant[cur] {
					descendant[pid] = true
					added = true
					break
				}
				visited[cur] = true
				next, ok := parentOf[cur]
				if !ok {
					break
				}
				cur = next
			}
		}
		if !added {
			break
		}
	}
	var out []int
	for _, p := range pairs {
		if descendant[p[0]] {
			out = append(out, p[0])
		}
	}
	return out
}

// DetectConflictingUnlockers checks for conflicting proxy/unlocker env vars.
func DetectConflictingUnlockers(_ int, _ *config.Paths) []string {
	if v := strings.TrimSpace(os.Getenv("AG_LS_PROXY")); v != "" {
		return []string{"AG_LS_PROXY=" + v}
	}
	return nil
}

// ResolveConflictingUnlockers clears conflicting unlocker env vars in the current process.
func ResolveConflictingUnlockers() error {
	return os.Unsetenv("AG_LS_PROXY")
}
