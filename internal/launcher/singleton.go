package launcher

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/sysproxy"
)

// ManagedChildEnvKey marks child processes spawned by an already-verified primary instance
// so they do not terminate their parent during startup.
const ManagedChildEnvKey = "AGY_MANAGED_CHILD"

// RestartParentPIDEnvKey carries the exiting parent PID across a Windows self-restart
// so the child waits for the parent to exit instead of running StopProcessTree on its own tree.
const RestartParentPIDEnvKey = "AGY_RESTART_PARENT_PID"

// IsManagedChild reports whether the current process was spawned as a managed child daemon.
func IsManagedChild() bool {
	return strings.TrimSpace(os.Getenv(ManagedChildEnvKey)) == "1"
}

var (
	instanceMu          sync.Mutex
	activeInstancePID   string
)

func instancePIDPath(paths *config.Paths) string {
	if paths != nil && paths.BaseDir != "" {
		_ = config.EnsureDir(paths.BaseDir, 0o700)
		return filepath.Join(paths.BaseDir, "instance.pid")
	}
	return filepath.Join(os.TempDir(), "agyconnect.instance.pid")
}

func takeoverLockPath(paths *config.Paths) string {
	if paths != nil && paths.BaseDir != "" {
		_ = config.EnsureDir(paths.BaseDir, 0o700)
		return filepath.Join(paths.BaseDir, "takeover.lock")
	}
	return filepath.Join(os.TempDir(), "agyconnect.takeover.lock")
}

// AcquireSingleInstance enforces a single running primary instance of AgyConnect.
// Any previously running persistent AgyConnect instances (older versions, duplicate UIs,
// web, menu, proxy, watch — including legacy TempDir instance.pid) are terminated and
// their runtime state is cleaned up before the current process registers itself.
// Short-lived CLI invocations (e.g. exec, status, shim, doctor) are left untouched.
func AcquireSingleInstance(ctx context.Context, paths *config.Paths, preferredPort int) error {
	pidPath := instancePIDPath(paths)
	lockPath := takeoverLockPath(paths)
	legacyPath := legacyGlobalInstancePIDPath()
	if legacyPath == pidPath {
		legacyPath = ""
	}
	if err := acquireSingleInstanceWith(ctx, paths, preferredPort, pidPath, lockPath, func() []int {
		return listTakeoverTargetPIDs(paths, legacyPath)
	}, false); err != nil {
		return err
	}
	if legacyPath != "" {
		if prev := ReadPIDFile(legacyPath); prev == 0 || !PIDAlive(prev) {
			_ = os.Remove(legacyPath)
		}
	}
	if paths != nil && ServiceStatus(paths).Enabled {
		if exeReal, _ := selfExecutableNames(); shouldRefreshEnabledService(paths, exeReal) {
			if err := EnableService(paths, exeReal); err != nil {
				config.LogInfo("launcher", "refresh auto-start service to %s failed: %v", exeReal, err)
			}
		} else if exeReal != "" && isDefaultProfilePaths(paths) {
			// On Windows, Startup VBS is one-shot (no service manager auto-restart), so
			// restart the enabled watcher after takeover even when the service definition matches.
			ensureWatchRunningAfterTakeover(paths, exeReal)
		}
	}
	instanceMu.Lock()
	activeInstancePID = pidPath
	instanceMu.Unlock()
	return nil
}

func shouldRefreshEnabledService(paths *config.Paths, exeReal string) bool {
	if !isDefaultProfilePaths(paths) || strings.TrimSpace(exeReal) == "" {
		return false
	}
	if runtime.GOOS == "darwin" && isTemporaryMountPath(exeReal) {
		return false
	}
	return !serviceMatchesExecutable(paths, exeReal)
}

func isTemporaryMountPath(p string) bool {
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p), `\`, `/`))
	return strings.HasPrefix(norm, "/volumes/") || strings.HasPrefix(norm, "/private/var/folders/")
}

func legacyGlobalInstancePIDPath() string {
	return filepath.Join(os.TempDir(), "agyconnect.instance.pid")
}

func listTakeoverTargetPIDs(paths *config.Paths, legacyPath string) []int {
	overlapping := ListOverlappingInstancePIDs()
	overlappingSet := make(map[int]bool, len(overlapping))
	for _, pid := range overlapping {
		overlappingSet[pid] = true
	}
	var pids []int
	if legacyPath != "" {
		// Only terminate a legacy PID if it still identifies a persistent AgyConnect process,
		// preventing termination of an unrelated process that reused the PID after a crash.
		if pid := ReadPIDFile(legacyPath); pid > 0 && overlappingSet[pid] {
			pids = append(pids, pid)
		}
	}
	if paths != nil && paths.BaseDir != "" {
		for _, p := range []string{
			filepath.Join(paths.BaseDir, "watch.pid"),
			paths.PIDFile(),
		} {
			if pid := ReadPIDFile(p); pid > 0 {
				pids = append(pids, pid)
			}
		}
	}
	pids = append(pids, overlapping...)
	return pids
}

func acquireSingleInstanceWith(
	ctx context.Context,
	paths *config.Paths,
	preferredPort int,
	pidFilePath string,
	lockFilePath string,
	listSelfPIDs func() []int,
	preserveService bool,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	restartParentPID := 0
	if raw := strings.TrimSpace(os.Getenv(RestartParentPIDEnvKey)); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 && p != os.Getpid() {
			restartParentPID = p
		}
		_ = os.Unsetenv(RestartParentPIDEnvKey)
	}
	parentWaiting := strings.TrimSpace(os.Getenv("AGY_RESTART_PARENT_WAITING")) == "1"
	_ = os.Unsetenv("AGY_RESTART_PARENT_WAITING")
	if restartParentPID > 0 && !parentWaiting {
		waitCtx, cancelWait := context.WithTimeout(ctx, 2*time.Second)
		for PIDAlive(restartParentPID) && waitCtx.Err() == nil {
			time.Sleep(25 * time.Millisecond)
		}
		cancelWait()
	}

	lockCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	unlock, err := acquireGlobalTakeoverLock(lockCtx, lockFilePath)
	if err != nil {
		return err
	}
	defer unlock()

	if paths != nil && !preserveService {
		_ = sysproxy.DisableIfActive(paths)
		_ = StopProxyDaemon(paths, preferredPort)
	}

	protectedPIDs := make(map[int]bool)
	if restartParentPID > 0 {
		protectedPIDs[restartParentPID] = true
	}
	if paths != nil && preserveService {
		for _, p := range []string{
			filepath.Join(paths.BaseDir, "watch.pid"),
			paths.PIDFile(),
		} {
			if pid := ReadPIDFile(p); pid > 0 {
				protectedPIDs[pid] = true
			}
		}
	}

	selfPID := os.Getpid()
	seen := make(map[int]bool)
	var targets []int
	addTarget := func(pid int) {
		if pid <= 0 || pid == selfPID || seen[pid] || protectedPIDs[pid] {
			return
		}
		seen[pid] = true
		targets = append(targets, pid)
	}

	if prevPID := ReadPIDFile(pidFilePath); prevPID > 0 {
		addTarget(prevPID)
	}
	if listSelfPIDs != nil {
		for _, pid := range listSelfPIDs() {
			addTarget(pid)
		}
	}

	if len(targets) > 0 {
		stopPIDs(ctx, targets)
	}

	if paths != nil && !preserveService {
		_ = StopProxyDaemon(paths, preferredPort)
	}

	return config.AtomicWriteFile(pidFilePath, []byte(strconv.Itoa(selfPID)), 0o644)
}

// ReleaseSingleInstance removes the instance PID file if it still belongs to this process.
func ReleaseSingleInstance() {
	instanceMu.Lock()
	p := activeInstancePID
	instanceMu.Unlock()
	if p == "" {
		p = instancePIDPath(nil)
	}
	releaseSingleInstanceWith(p)
}

func releaseSingleInstanceWith(pidFilePath string) {
	if ReadPIDFile(pidFilePath) == os.Getpid() {
		_ = os.Remove(pidFilePath)
	}
}

func selfExecutableNames() (exeReal, exeBase string) {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "", ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		exeReal = resolved
	} else {
		exeReal = exe
	}
	base := filepath.Base(exeReal)
	// Never match Go test binaries as generic agyconnect instances.
	if strings.HasSuffix(strings.ToLower(base), ".test") || strings.HasSuffix(strings.ToLower(base), ".test.exe") {
		return "", ""
	}
	return exeReal, base
}

func isSelfBinaryPath(exePath, exeReal, exeBase string) bool {
	cleaned := strings.TrimSpace(exePath)
	if cleaned == "" {
		return false
	}
	base := filepath.Base(strings.ReplaceAll(cleaned, `\`, `/`))
	baseLower := strings.ToLower(base)
	if strings.HasSuffix(baseLower, ".test") || strings.HasSuffix(baseLower, ".test.exe") {
		return false
	}
	if baseLower == "agyconnect" || baseLower == "agyconnect.exe" {
		return true
	}
	normLower := strings.ToLower(strings.ReplaceAll(cleaned, `\`, `/`))
	if strings.Contains(normLower, "agyconnect.app/contents/macos/") && !strings.HasSuffix(baseLower, "launcher") {
		return true
	}
	if exeReal != "" && (cleaned == exeReal || strings.EqualFold(cleaned, exeReal)) {
		return true
	}
	if exeBase != "" && (base == exeBase || strings.EqualFold(base, exeBase)) {
		return true
	}
	return false
}

// isPersistentAgyConnectArgs reports whether argv (excluding argv[0]) belongs to a
// long-running AgyConnect instance (default UI, web, menu, proxy, watch) rather than
// a short-lived CLI invocation (e.g. exec, status, shim, doctor).
func isPersistentAgyConnectArgs(args []string) bool {
	i := 0
	for i < len(args) {
		tok := strings.TrimSpace(args[i])
		if tok == "" {
			i++
			continue
		}
		if tok == "--self-test" || tok == "--help" || tok == "-h" || tok == "--version" || tok == "-v" {
			return false
		}
		if tok == "--port" || tok == "--dir" {
			i += 2
			continue
		}
		if strings.HasPrefix(tok, "--port=") || strings.HasPrefix(tok, "--dir=") {
			i++
			continue
		}
		if strings.HasPrefix(tok, "-") {
			i++
			continue
		}
		switch strings.ToLower(tok) {
		case "web", "menu", "proxy", "watch":
			return true
		default:
			return false
		}
	}
	return true
}

// extractArgsAfterExe strips a known executable path prefix (handling spaces) from a command line.
func extractArgsAfterExe(cmdLine, knownExe string) []string {
	s := strings.TrimSpace(cmdLine)
	if s == "" {
		return nil
	}
	if s[0] == '"' {
		tokens := splitCommandLine(s)
		if len(tokens) > 0 {
			return tokens[1:]
		}
		return nil
	}
	if knownExe != "" {
		if len(s) >= len(knownExe) && strings.EqualFold(s[:len(knownExe)], knownExe) {
			rest := s[len(knownExe):]
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
				return splitCommandLine(strings.TrimSpace(rest))
			}
		}
	}
	tokens := splitCommandLine(s)
	if len(tokens) > 1 {
		return tokens[1:]
	}
	return nil
}

func splitCommandLine(s string) []string {
	var out []string
	var cur strings.Builder
	inDoubleQuote := false
	inToken := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inDoubleQuote {
			if c == '"' {
				inDoubleQuote = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if c == '"' {
			inDoubleQuote = true
			inToken = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			if inToken {
				out = append(out, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		cur.WriteByte(c)
		inToken = true
	}
	if inToken {
		out = append(out, cur.String())
	}
	return out
}
