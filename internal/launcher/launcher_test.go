package launcher

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/ca"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/proxy"
)

func TestPIDAliveAndAttachedPIDsRoundTrip(t *testing.T) {
	if !PIDAlive(os.Getpid()) {
		t.Fatal("expected PIDAlive(os.Getpid()) == true")
	}
	if PIDAlive(-1) {
		t.Fatal("expected PIDAlive(-1) == false")
	}

	paths, _ := config.ResolvePaths(t.TempDir())
	RecordAttachedPIDs(paths, []int{os.Getpid(), 99999999})
	got := ReadAttachedPIDs(paths)
	if !got[os.Getpid()] {
		t.Fatalf("expected current pid in attached.pids, got %v", got)
	}
	if got[99999999] {
		t.Fatalf("expected dead pid 99999999 to be pruned, got %v", got)
	}

	// AddAttachedPIDs must merge without dropping existing live PIDs.
	cmd := exec.Command("cmd", "/c", "ping -n 10 127.0.0.1 > nul")
	if runtime.GOOS != "windows" {
		cmd = exec.Command("sleep", "10")
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	otherPID := cmd.Process.Pid
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() {
		if PIDAlive(otherPID) {
			_ = StopProcessTree(otherPID)
		}
	})
	AddAttachedPIDs(paths, []int{otherPID})
	merged := ReadAttachedPIDs(paths)
	if !merged[os.Getpid()] || !merged[otherPID] {
		t.Fatalf("expected both %d and %d in merged attached.pids, got %v", os.Getpid(), otherPID, merged)
	}
}

func TestIsProxyHealthyFindPortAndStopCleanup(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	caMgr, err := ca.NewManager(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := caMgr.EnsureCA(); err != nil {
		t.Fatal(err)
	}

	srv, err := proxy.NewServer(caMgr, proxy.Options{
		Paths:         paths,
		PreferredPort: 19200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	if !IsProxyHealthy(srv.Port(), time.Second) {
		t.Fatalf("expected proxy on port %d to be healthy", srv.Port())
	}
	if ok, pid, hasCap, dirTag := probeProxyHealth(srv.Port(), time.Second); !ok || pid != os.Getpid() || !hasCap || dirTag != config.ProxyDirTag(paths.BaseDir) {
		t.Fatalf("probeProxyHealth = (%v, %d, %v, %q), want (true, %d, true, %q)", ok, pid, hasCap, dirTag, os.Getpid(), config.ProxyDirTag(paths.BaseDir))
	}
	if p := FindHealthyPort(srv.Port(), paths, false); p != srv.Port() {
		t.Fatalf("FindHealthyPort = %d, want %d", p, srv.Port())
	}

	// An alias should discover the same running profile without changing path spelling.
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(paths.BaseDir, alias); err == nil {
		aliasPaths, err := config.ResolvePaths(alias)
		if err != nil || aliasPaths.BaseDir != alias {
			t.Fatalf("ResolvePaths alias = %v, %v", aliasPaths, err)
		}
		if p := FindHealthyPort(srv.Port(), aliasPaths, false); p != srv.Port() {
			t.Errorf("FindHealthyPort via alias = %d, want %d", p, srv.Port())
		}
	} else if runtime.GOOS != "windows" {
		t.Fatal(err)
	}

	// Verify StopProxyDaemon cleans up proxy.pid, proxy.port, and proxy.token.
	_ = srv.Close()
	_ = os.WriteFile(paths.PIDFile(), []byte("99999999"), 0o644)
	_ = os.WriteFile(paths.PortFile(), []byte("19200"), 0o644)
	_ = os.WriteFile(paths.TokenFile(), []byte("tok"), 0o600)
	_ = os.WriteFile(filepath.Join(paths.BaseDir, "watch.pid"), []byte("99999999"), 0o644)

	if err := StopProxyDaemon(paths, 19200); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{paths.PIDFile(), paths.PortFile(), paths.TokenFile()} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed by StopProxyDaemon", f)
		}
	}
}

func TestWatchStepNoUnattachedApp(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	// When no Antigravity process is running, WatchStep returns (false, nil).
	if len(ListAntigravityPIDs()) == 0 {
		relaunched, err := WatchStep(context.Background(), WatchOptions{Paths: paths})
		if err != nil || relaunched {
			t.Fatalf("WatchStep = (%v, %v), want (false, nil)", relaunched, err)
		}
	}
}

func TestSingleInstanceTakeoverKillsPreviousAndCleansState(t *testing.T) {
	tmp := t.TempDir()
	paths, _ := config.ResolvePaths(filepath.Join(tmp, "state"))
	_ = config.EnsureDir(paths.BaseDir, 0o700)
	_ = os.WriteFile(paths.PIDFile(), []byte("99999999"), 0o644)
	_ = os.WriteFile(paths.PortFile(), []byte("19200"), 0o644)
	_ = os.WriteFile(paths.TokenFile(), []byte("tok"), 0o600)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 > nul")
	} else {
		cmd = exec.Command("sleep", "30")
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start dummy previous process: %v", err)
	}
	oldPID := cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		if PIDAlive(oldPID) {
			_ = StopProcessTree(oldPID)
		}
	})

	pidFile := filepath.Join(tmp, "agyconnect.instance.pid")
	lockFile := filepath.Join(tmp, "agyconnect.takeover.lock")
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(oldPID)), 0o644)

	err := acquireSingleInstanceWith(context.Background(), paths, 19200, pidFile, lockFile, func() []int {
		return []int{oldPID}
	}, false)
	if err != nil {
		t.Fatalf("acquireSingleInstanceWith: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("expected previous process %d to be terminated", oldPID)
	}
	if PIDAlive(oldPID) {
		t.Fatalf("expected PIDAlive(%d) == false after takeover", oldPID)
	}
	if got := ReadPIDFile(pidFile); got != os.Getpid() {
		t.Fatalf("instance pid = %d, want %d", got, os.Getpid())
	}
	for _, f := range []string{paths.PIDFile(), paths.PortFile(), paths.TokenFile()} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed during takeover", f)
		}
	}

	// Release should remove pidFile when it belongs to current process.
	releaseSingleInstanceWith(pidFile)
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed by releaseSingleInstanceWith", pidFile)
	}

	// Release must NOT remove pidFile if another instance owns it.
	_ = os.WriteFile(pidFile, []byte("99999998"), 0o644)
	releaseSingleInstanceWith(pidFile)
	if _, err := os.Stat(pidFile); err != nil {
		t.Fatalf("expected %s owned by another PID to remain, got err=%v", pidFile, err)
	}
}

func TestSingleInstancePreservesEnabledService(t *testing.T) {
	tmp := t.TempDir()
	paths, _ := config.ResolvePaths(filepath.Join(tmp, "state"))
	_ = config.EnsureDir(paths.BaseDir, 0o700)
	_ = os.WriteFile(paths.PortFile(), []byte("19200"), 0o644)
	_ = os.WriteFile(paths.TokenFile(), []byte("tok"), 0o600)

	startSleep := func() (*exec.Cmd, chan error) {
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 > nul")
		} else {
			cmd = exec.Command("sleep", "30")
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("start dummy process: %v", err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		t.Cleanup(func() {
			if PIDAlive(cmd.Process.Pid) {
				_ = StopProcessTree(cmd.Process.Pid)
			}
		})
		return cmd, done
	}

	watchCmd, _ := startSleep()
	proxyCmd, _ := startSleep()
	oldUICmd, oldUIDone := startSleep()

	_ = os.WriteFile(filepath.Join(paths.BaseDir, "watch.pid"), []byte(strconv.Itoa(watchCmd.Process.Pid)), 0o644)
	_ = os.WriteFile(paths.PIDFile(), []byte(strconv.Itoa(proxyCmd.Process.Pid)), 0o644)

	pidFile := filepath.Join(tmp, "agyconnect.instance.pid")
	lockFile := filepath.Join(tmp, "agyconnect.takeover.lock")
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(oldUICmd.Process.Pid)), 0o644)

	err := acquireSingleInstanceWith(context.Background(), paths, 19200, pidFile, lockFile, func() []int {
		return []int{watchCmd.Process.Pid, proxyCmd.Process.Pid, oldUICmd.Process.Pid}
	}, true)
	if err != nil {
		t.Fatalf("acquireSingleInstanceWith(preserveService=true): %v", err)
	}

	select {
	case <-oldUIDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("expected previous UI process %d to be terminated", oldUICmd.Process.Pid)
	}
	if !PIDAlive(watchCmd.Process.Pid) {
		t.Fatalf("expected watch process %d to remain alive when service is preserved", watchCmd.Process.Pid)
	}
	if !PIDAlive(proxyCmd.Process.Pid) {
		t.Fatalf("expected proxy process %d to remain alive when service is preserved", proxyCmd.Process.Pid)
	}
	for _, f := range []string{paths.PIDFile(), paths.PortFile(), paths.TokenFile()} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("expected %s to remain when service is preserved, got err=%v", f, err)
		}
	}
}

func TestIsManagedChildEnv(t *testing.T) {
	t.Setenv(ManagedChildEnvKey, "")
	if IsManagedChild() {
		t.Fatal("expected IsManagedChild() == false when unset")
	}
	t.Setenv(ManagedChildEnvKey, "1")
	if !IsManagedChild() {
		t.Fatal("expected IsManagedChild() == true when set to 1")
	}
}

func TestSingleInstanceSkipsRestartParentPID(t *testing.T) {
	tmp := t.TempDir()
	paths, _ := config.ResolvePaths(filepath.Join(tmp, "state"))
	_ = config.EnsureDir(paths.BaseDir, 0o700)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 > nul")
	} else {
		cmd = exec.Command("sleep", "30")
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start dummy parent: %v", err)
	}
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() {
		if PIDAlive(cmd.Process.Pid) {
			_ = StopProcessTree(cmd.Process.Pid)
		}
	})

	t.Setenv(RestartParentPIDEnvKey, strconv.Itoa(cmd.Process.Pid))
	pidFile := filepath.Join(tmp, "agyconnect.instance.pid")
	lockFile := filepath.Join(tmp, "agyconnect.takeover.lock")

	err := acquireSingleInstanceWith(context.Background(), paths, 19200, pidFile, lockFile, func() []int {
		return []int{cmd.Process.Pid}
	}, false)
	if err != nil {
		t.Fatalf("acquireSingleInstanceWith: %v", err)
	}
	if got := os.Getenv(RestartParentPIDEnvKey); got != "" {
		t.Fatalf("expected %s to be unset after acquisition, got %q", RestartParentPIDEnvKey, got)
	}
	if !PIDAlive(cmd.Process.Pid) {
		t.Fatalf("expected restart parent PID %d not to be killed via StopProcessTree", cmd.Process.Pid)
	}
}

func TestIsPersistentAgyConnectArgs(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"--port", "19200"}, true},
		{[]string{"--dir=/tmp/state", "--port=19201"}, true},
		{[]string{"web", "--no-browser"}, true},
		{[]string{"proxy", "--port", "19200"}, true},
		{[]string{"watch"}, true},
		{[]string{"menu"}, true},
		{[]string{"exec", "--", "agy"}, false},
		{[]string{"shim", "status"}, false},
		{[]string{"status"}, false},
		{[]string{"doctor"}, false},
		{[]string{"update"}, false},
		{[]string{"--self-test"}, false},
		{[]string{"--help"}, false},
		{[]string{"--version"}, false},
	}
	for _, tc := range cases {
		if got := isPersistentAgyConnectArgs(tc.args); got != tc.want {
			t.Errorf("isPersistentAgyConnectArgs(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestExtractArgsAfterExeAndSelfBinaryPath(t *testing.T) {
	macPath := "/Applications/AgyConnect Old.app/Contents/MacOS/agyconnect"
	if !isSelfBinaryPath(macPath, "", "") {
		t.Fatalf("expected macOS app bundle binary to match self")
	}
	if isSelfBinaryPath("/Applications/AgyConnect.app/Contents/MacOS/AgyConnectLauncher", "", "") {
		t.Fatalf("launcher shell script should not match agyconnect binary")
	}
	if isSelfBinaryPath("/Users/test/.config/agy-proxy/shims/agy", "", "") {
		t.Fatalf("agy shim should not match agyconnect binary")
	}
	args := extractArgsAfterExe(macPath+" proxy --port 19200", macPath)
	if !isPersistentAgyConnectArgs(args) || len(args) != 3 || args[0] != "proxy" {
		t.Fatalf("unexpected extracted macOS args: %v", args)
	}
	winCmd := `"C:\Program Files\AgyConnect\agyconnect.exe" exec -- agy`
	winArgs := extractArgsAfterExe(winCmd, `C:\Program Files\AgyConnect\agyconnect.exe`)
	if isPersistentAgyConnectArgs(winArgs) || len(winArgs) != 3 || winArgs[0] != "exec" {
		t.Fatalf("unexpected extracted Windows args: %v", winArgs)
	}
}

func TestListTakeoverTargetPIDsIncludesLegacyAndDaemonPIDs(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	paths, _ := config.ResolvePaths(filepath.Join(tmp, "state"))
	_ = config.EnsureDir(paths.BaseDir, 0o700)

	legacyPID := legacyGlobalInstancePIDPath()
	_ = os.WriteFile(legacyPID, []byte("11111"), 0o644)
	_ = os.WriteFile(filepath.Join(paths.BaseDir, "watch.pid"), []byte("22222"), 0o644)
	_ = os.WriteFile(paths.PIDFile(), []byte("33333"), 0o644)

	targets := listTakeoverTargetPIDs(paths, legacyPID)
	found := make(map[int]bool, len(targets))
	for _, pid := range targets {
		found[pid] = true
	}
	if found[11111] {
		t.Errorf("expected unverified legacy PID 11111 to be skipped, got %v", targets)
	}
	for _, pid := range []int{22222, 33333} {
		if !found[pid] {
			t.Errorf("expected daemon PID %d in takeover targets, got %v", pid, targets)
		}
	}
	if _, err := os.Stat(legacyPID); err != nil {
		t.Fatalf("expected legacy PID file %s to remain until stopPIDs completes, err=%v", legacyPID, err)
	}
}

func TestIsTemporaryMountPathAndNonDefaultProfileGuard(t *testing.T) {
	if !isTemporaryMountPath("/Volumes/AgyConnect/AgyConnect.app/Contents/MacOS/agyconnect") {
		t.Fatal("expected /Volumes path to be treated as temporary mount")
	}
	if !isTemporaryMountPath("/private/var/folders/ab/cd/T/AppTranslocation/agyconnect") {
		t.Fatal("expected AppTranslocation temp path to be treated as temporary mount")
	}
	if isTemporaryMountPath("/Applications/AgyConnect.app/Contents/MacOS/agyconnect") {
		t.Fatal("expected /Applications path not to be treated as temporary mount")
	}

	customPaths, _ := config.ResolvePaths(t.TempDir())
	if shouldRefreshEnabledService(customPaths, "/Applications/AgyConnect.app/Contents/MacOS/agyconnect") {
		t.Fatal("expected non-default profile not to refresh global OS service")
	}
}

func TestSplitCommandLineAndApostropheArgs(t *testing.T) {
	winCmd := `agyconnect --dir C:\Users\O'Brien\state exec -- agy chat`
	args := extractArgsAfterExe(winCmd, "agyconnect")
	if isPersistentAgyConnectArgs(args) {
		t.Fatalf("expected unquoted apostrophe exec command not to be persistent: %v", args)
	}
	quoted := `"C:\Program Files\AgyConnect\agyconnect.exe" --dir "C:\Users\O'Brien\state" exec -- agy chat`
	qArgs := extractArgsAfterExe(quoted, `C:\Program Files\AgyConnect\agyconnect.exe`)
	if isPersistentAgyConnectArgs(qArgs) || len(qArgs) != 6 || qArgs[1] != `C:\Users\O'Brien\state` {
		t.Fatalf("unexpected double-quoted apostrophe args: %v", qArgs)
	}
}

func TestSingleInstancePathsIsolatedByBaseDir(t *testing.T) {
	tmp := t.TempDir()
	p1, _ := config.ResolvePaths(filepath.Join(tmp, "dir1"))
	p2, _ := config.ResolvePaths(filepath.Join(tmp, "dir2"))
	if instancePIDPath(p1) == instancePIDPath(p2) {
		t.Fatalf("expected distinct instance.pid paths, got %s", instancePIDPath(p1))
	}
	if takeoverLockPath(p1) == takeoverLockPath(p2) {
		t.Fatalf("expected distinct takeover.lock paths, got %s", takeoverLockPath(p1))
	}
}

func TestWatchStepSkipsWhenProxyPaused(t *testing.T) {
	tmp := t.TempDir()
	paths, _ := config.ResolvePaths(filepath.Join(tmp, "state"))
	_ = config.EnsureDir(paths.BaseDir, 0o700)
	if err := SetProxyPaused(paths, true); err != nil {
		t.Fatal(err)
	}
	if !IsProxyPaused(paths) {
		t.Fatal("expected IsProxyPaused to be true")
	}
	relaunched, err := WatchStep(context.Background(), WatchOptions{Paths: paths})
	if err != nil || relaunched {
		t.Fatalf("WatchStep when paused = (%v, %v), want (false, nil)", relaunched, err)
	}
	if err := SetProxyPaused(paths, false); err != nil {
		t.Fatal(err)
	}
	if IsProxyPaused(paths) {
		t.Fatal("expected IsProxyPaused to be false after clearing")
	}
}

func TestAnalyzeAntigravityLSLog_AndTail(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "language_server.log")
	content := strings.Join([]string{
		"I1209 12:06:32.000 Shutting down language server",
		"E1209 12:06:37.527 Failed to poll ListExperiments: error getting token source: You are not logged into Antigravity.",
		`E1209 12:06:38.000 Post "https://oauth2.googleapis.com/token": dial tcp 209.85.233.95:443: connectex: An attempt was made to access a socket in a way forbidden by its access permissions.`,
	}, "\n")
	if err := os.WriteFile(logPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, err := TailAntigravityLSLog(logPath, 10)
	if err != nil {
		t.Fatalf("TailAntigravityLSLog: %v", err)
	}
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	sum := AnalyzeAntigravityLSLog(lines)
	if !sum.Found || !sum.NotLoggedIn || !sum.SocketBlocked10013 || sum.RestartCount != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	if sum.IssueCode != "SOCKET_ACCESS_DENIED" {
		t.Fatalf("expected SOCKET_ACCESS_DENIED, got %q", sum.IssueCode)
	}

	wcSum := AnalyzeAntigravityLSLog([]string{
		"W1209 13:06:44.394 WebChannel: XMLHTTP Bad status 0 (rpc)",
		"E1209 13:06:54.077 WebChannel error callback triggered: 1",
	})
	if wcSum.WebChannelDrops != 2 || wcSum.WebChannelUnrecovered != 2 || wcSum.IssueCode != "WEBCHANNEL_DISCONNECT" {
		t.Fatalf("unexpected WebChannel summary: %+v", wcSum)
	}

	wcRecovered := AnalyzeAntigravityLSLog([]string{
		"W1209 13:06:44.394 WebChannel: XMLHTTP Bad status 0 (rpc)",
		"I1209 13:06:54.553 Connection status: Connected",
	})
	if wcRecovered.WebChannelDrops != 1 || wcRecovered.WebChannelUnrecovered != 0 || !wcRecovered.WebChannelReconnected || wcRecovered.IssueCode != "" {
		t.Fatalf("expected self-recovered WebChannel to clear issue, got %+v", wcRecovered)
	}
}

func TestAnalyzeAntigravityLSLogAuthenticationTransitions(t *testing.T) {
	lines := []string{
		"I1210 11:49:31.110232 auth_status_telemetry.go:58] [auth-status] rpc=has_auth_token has_token=false",
		"E1210 11:49:31.591892 errorreport.go:282] failed to construct executor: unknown model key MODEL_PLACEHOLDER_M526: model not found",
	}
	if sum := AnalyzeAntigravityLSLog(lines); sum.IssueCode != "AUTH_NOT_LOGGED_IN" || !sum.NotLoggedIn {
		t.Fatalf("missing-token telemetry did not explain the agent failure: %+v", sum)
	}
	if sum := AnalyzeAntigravityLSLog(lines[1:]); sum.IssueCode != "MODEL_NOT_FOUND" {
		t.Fatalf("model failure was not recognized: %+v", sum)
	}
	lines = append(lines,
		"W1210 11:49:35.069863 cache.go:269] error getting token source: You are not logged into Antigravity.",
		"I1210 11:50:04.015646 server.go:5714] Auth succeeded, refreshing features and managers",
	)
	if sum := AnalyzeAntigravityLSLog(lines); sum.IssueCode != "" || sum.NotLoggedIn {
		t.Fatalf("historical outage still shown after successful login: %+v", sum)
	}
}

func TestWebChannelMonitorAndIncrementalRead(t *testing.T) {
	var m webChannelMonitor
	now := time.Now()

	if m.observeEvents(2, false, now) != 2 || m.due(now) {
		t.Fatalf("expected 2 drops below threshold, monitor=%+v", m)
	}
	// Self-recovery clears pending drops so healthy reconnects do not restart IDE.
	m.observeEvents(0, true, now)
	if len(m.drops) != 0 || m.due(now) {
		t.Fatalf("expected reconnect to clear drops, monitor=%+v", m)
	}

	if m.observeEvents(3, false, now) != 3 || !m.due(now) {
		t.Fatalf("expected threshold reached after 3 unrecovered drops, monitor=%+v", m)
	}
	m.recovered(now)
	if m.due(now) {
		t.Fatal("expected cooldown to suppress recovery")
	}

	later := now.Add(webChannelRecoveryCooldown + time.Minute)
	m.observeEvents(2, false, later)
	if m.due(later) {
		t.Fatal("expected 2 drops after cooldown not to trigger")
	}
	m.observeEvents(1, false, later)
	if !m.due(later) {
		t.Fatalf("expected 3 drops after cooldown to trigger, monitor=%+v", m)
	}

	// Verify ReadAppendedAntigravityLSLog starts at EOF, reads only appended lines, and handles truncation.
	tmp := t.TempDir()
	p := filepath.Join(tmp, "ls.log")
	if err := os.WriteFile(p, []byte("old line 1\nold line 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	offset := int64(-1)
	lines, err := ReadAppendedAntigravityLSLog(p, &offset)
	if err != nil || len(lines) != 0 {
		t.Fatalf("initial read = (%v, %v), want empty", lines, err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("new drop 1\nnew drop 2\n")
	_ = f.Close()

	lines, err = ReadAppendedAntigravityLSLog(p, &offset)
	if err != nil || len(lines) != 2 || lines[0] != "new drop 1" {
		t.Fatalf("appended read = (%v, %v), want 2 new lines", lines, err)
	}
	// Truncate and write 1 line -> offset must reset cleanly.
	if err := os.WriteFile(p, []byte("rotated line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, err = ReadAppendedAntigravityLSLog(p, &offset)
	if err != nil || len(lines) != 1 || lines[0] != "rotated line" {
		t.Fatalf("truncated read = (%v, %v), want rotated line", lines, err)
	}
}

func TestIsAccountOperationActive_DetectsRollbackMarker(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	if err := config.EnsureDir(paths.AccountsDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if isAccountOperationActive(paths) {
		t.Fatal("expected isAccountOperationActive=false initially")
	}
	rbPath := filepath.Join(paths.AccountsDir(), ".rollback.json")
	if err := os.WriteFile(rbPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !isAccountOperationActive(paths) {
		t.Fatal("expected isAccountOperationActive=true when .rollback.json exists")
	}
	_ = os.Remove(rbPath)
	if isAccountOperationActive(paths) {
		t.Fatal("expected isAccountOperationActive=false after .rollback.json removed")
	}
}

func TestAddAttachedPIDsWaitsForProfileFileLock(t *testing.T) {
	paths, _ := config.ResolvePaths(t.TempDir())
	unlock, err := acquireGlobalTakeoverLock(context.Background(), filepath.Join(paths.BaseDir, "attached.pids.lock"))
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		AddAttachedPIDs(paths, []int{os.Getpid()})
		close(done)
	}()
	select {
	case <-done:
		t.Error("attachment merge completed while another writer held the profile lock")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	<-done
	if !ReadAttachedPIDs(paths)[os.Getpid()] {
		t.Fatal("attachment was not recorded after releasing the profile lock")
	}
}

func TestAnalyzeAntigravityLSLogGoogleBackendAndLocationErrors(t *testing.T) {
	t.Run("not_found_404_and_answer_reset", func(t *testing.T) {
		lines := []string{
			"E1214 10:00:00.000 client.go:1] Run: NOT_FOUND (code 404): Requested entity was not found.",
		}
		sum := AnalyzeAntigravityLSLog(lines)
		if !sum.NotFound404 || sum.IssueCode != "GOOGLE_NOT_FOUND_404" {
			t.Fatalf("expected GOOGLE_NOT_FOUND_404, got %+v", sum)
		}
		lines = append(lines, "I1214 10:00:05.000 client.go:2] Post https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent?alt=sse Trace: 0x1 ResponseID: resp-1")
		cleared := AnalyzeAntigravityLSLog(lines)
		if cleared.NotFound404 || cleared.IssueCode != "" {
			t.Fatalf("expected successful answer to clear 404, got %+v", cleared)
		}
	})

	t.Run("safety_filter", func(t *testing.T) {
		for _, line := range []string{
			"W1214 10:01:00.000 stream.go:1] The response was blocked by content safety filters.",
			"W1214 10:01:01.000 stream.go:2] finishReason: FINISH_REASON_PROHIBITED_CONTENT",
			`W1214 10:01:02.000 stream.go:3] {"finishReason": "SAFETY"}`,
			`W1214 10:01:03.000 stream.go:4] {"finishReason":"SAFETY"}`,
			`W1214 10:01:04.000 stream.go:5] {"blockReason":"PROHIBITED_CONTENT"}`,
			`W1214 10:01:05.000 client.go:6] streamGenerateContent ResponseID: resp-safety {"finishReason":"SAFETY"}`,
		} {
			sum := AnalyzeAntigravityLSLog([]string{line})
			if !sum.SafetyFiltered || sum.IssueCode != "GOOGLE_SAFETY_FILTER" {
				t.Fatalf("line %q -> expected GOOGLE_SAFETY_FILTER, got %+v", line, sum)
			}
		}

		multilineSafety := AnalyzeAntigravityLSLog([]string{
			`W1214 10:01:06.000 stream.go:7] {`,
			`  "finishReason":`,
			`  "SAFETY"`,
			`}`,
		})
		if !multilineSafety.SafetyFiltered || multilineSafety.IssueCode != "GOOGLE_SAFETY_FILTER" {
			t.Fatalf("expected multiline finishReason SAFETY to be detected, got %+v", multilineSafety)
		}

		// Separate timestamped records must not pair finishReason key with next record's value.
		splitRecordsSafety := AnalyzeAntigravityLSLog([]string{
			`W1214 10:01:07.000 stream.go:8] "finishReason":`,
			`I1214 10:01:08.000 other.go:9] "SAFETY"`,
		})
		if splitRecordsSafety.SafetyFiltered {
			t.Fatalf("expected separate timestamped records not to pair safety marker, got %+v", splitRecordsSafety)
		}
	})

	t.Run("most_recent_backend_error_wins", func(t *testing.T) {
		sum := AnalyzeAntigravityLSLog([]string{
			`W1214 10:01:02.000 stream.go:3] {"finishReason": "SAFETY"}`,
			`E1214 10:02:02.000 RESOURCE_EXHAUSTED (code 429): quota exceeded`,
		})
		if !sum.SafetyFiltered || !sum.Quota429 || sum.IssueCode != "GOOGLE_QUOTA_429" {
			t.Fatalf("expected latest backend error GOOGLE_QUOTA_429, got %+v", sum)
		}

		sum2 := AnalyzeAntigravityLSLog([]string{
			`E1214 10:02:02.000 RESOURCE_EXHAUSTED (code 429): quota exceeded`,
			`E1214 10:02:03.000 INTERNAL (code 500): backend failure`,
		})
		if sum2.IssueCode != "GOOGLE_INTERNAL_500" {
			t.Fatalf("expected latest backend error GOOGLE_INTERNAL_500, got %+v", sum2)
		}
	})

	t.Run("overload_503_quota_429_internal_500", func(t *testing.T) {
		s503 := AnalyzeAntigravityLSLog([]string{"E1214 10:02:00.000 UNAVAILABLE (code 503): No capacity available for model gemini-2.5-pro"})
		if !s503.Overloaded503 || s503.IssueCode != "GOOGLE_OVERLOAD_503" {
			t.Fatalf("expected GOOGLE_OVERLOAD_503, got %+v", s503)
		}
		sTraffic := AnalyzeAntigravityLSLog([]string{"W1214 10:02:01.000 Model is experiencing high traffic"})
		if !sTraffic.Overloaded503 || sTraffic.IssueCode != "GOOGLE_OVERLOAD_503" {
			t.Fatalf("expected GOOGLE_OVERLOAD_503 for high traffic, got %+v", sTraffic)
		}
		s429 := AnalyzeAntigravityLSLog([]string{"E1214 10:02:02.000 RESOURCE_EXHAUSTED (code 429): quota exceeded"})
		if !s429.Quota429 || s429.IssueCode != "GOOGLE_QUOTA_429" {
			t.Fatalf("expected GOOGLE_QUOTA_429, got %+v", s429)
		}
		s500 := AnalyzeAntigravityLSLog([]string{"E1214 10:02:03.000 INTERNAL (code 500): backend failure"})
		if !s500.ServerError500 || s500.IssueCode != "GOOGLE_INTERNAL_500" {
			t.Fatalf("expected GOOGLE_INTERNAL_500, got %+v", s500)
		}
	})

	t.Run("aicode_and_individual_account_location", func(t *testing.T) {
		aicode := AnalyzeAntigravityLSLog([]string{
			"E1214 10:03:00.000 aicode_fallback.go:44] 403 PERMISSION_DENIED: Your location is not eligible for this service at this time.",
		})
		if !aicode.UnsupportedLocation || aicode.IssueCode != "UNSUPPORTED_LOCATION" {
			t.Fatalf("expected UNSUPPORTED_LOCATION for aicode 403, got %+v", aicode)
		}

		splitAccount := AnalyzeAntigravityLSLog([]string{
			`E1214 10:03:10.000 onboard.go:90] "message": "Your current account is not eligible for Gemini Code Assist for individuals.`,
			`Gemini Code Assist for individuals is not currently available in your location."`,
		})
		if !splitAccount.AccountLocationRestricted || splitAccount.IssueCode != "ACCOUNT_LOCATION_RESTRICTED" {
			t.Fatalf("expected ACCOUNT_LOCATION_RESTRICTED for split JSON error, got %+v", splitAccount)
		}

		splitWithReason := AnalyzeAntigravityLSLog([]string{
			`E1214 10:03:11.000 onboard.go:90] "message": "Your current account is not eligible for Gemini Code Assist for individuals.`,
			`"reason": "UNSUPPORTED_LOCATION",`,
			`Gemini Code Assist for individuals is not currently available in your location."`,
		})
		if !splitWithReason.AccountLocationRestricted || splitWithReason.UnsupportedLocation || splitWithReason.IssueCode != "ACCOUNT_LOCATION_RESTRICTED" {
			t.Fatalf("expected ACCOUNT_LOCATION_RESTRICTED without UnsupportedLocation for split JSON block, got %+v", splitWithReason)
		}

		reasonBeforeMessage := AnalyzeAntigravityLSLog([]string{
			`E1214 10:03:11.500 onboard.go:90] "reason": "UNSUPPORTED_LOCATION",`,
			`"message": "Your current account is not eligible for Gemini Code Assist for individuals.`,
			`Gemini Code Assist for individuals is not currently available in your location."`,
		})
		if !reasonBeforeMessage.AccountLocationRestricted || reasonBeforeMessage.UnsupportedLocation || reasonBeforeMessage.IssueCode != "ACCOUNT_LOCATION_RESTRICTED" {
			t.Fatalf("expected ACCOUNT_LOCATION_RESTRICTED without UnsupportedLocation when reason precedes message, got %+v", reasonBeforeMessage)
		}

		// Separate timestamped records must not pair indivAccountMarker with another record's location marker.
		separateRecords := AnalyzeAntigravityLSLog([]string{
			`E1214 10:03:12.000 onboard.go:90] Your current account is not eligible for Gemini Code Assist for individuals.`,
			`E1214 10:03:13.000 other.go:10] Another feature is not currently available in your location.`,
		})
		if separateRecords.AccountLocationRestricted {
			t.Fatalf("expected separate timestamped records not to pair into ACCOUNT_LOCATION_RESTRICTED, got %+v", separateRecords)
		}

		// A separate location denial after account restriction must survive if login clears the account restriction.
		separateThenLogin := AnalyzeAntigravityLSLog([]string{
			`E1214 10:03:14.000 onboard.go:90] Your current account is not eligible for Gemini Code Assist for individuals. It is not currently available in your location.`,
			`E1214 10:03:15.000 aicode.go:44] Your location is not eligible for this service.`,
			`I1214 10:03:16.000 server.go:1] Auth succeeded, refreshing features and managers`,
		})
		if separateThenLogin.AccountLocationRestricted || !separateThenLogin.UnsupportedLocation || separateThenLogin.IssueCode != "UNSUPPORTED_LOCATION" {
			t.Fatalf("expected separate UNSUPPORTED_LOCATION to survive login clearing account restriction, got %+v", separateThenLogin)
		}

		singleLine := AnalyzeAntigravityLSLog([]string{
			`E1214 10:03:12.000 API Error: {error:{message:Your current account is not eligible for Gemini Code Assist for individuals. It is not currently available in your location. reason:UNSUPPORTED_LOCATION}}`,
		})
		if !singleLine.AccountLocationRestricted || singleLine.IssueCode != "ACCOUNT_LOCATION_RESTRICTED" {
			t.Fatalf("expected ACCOUNT_LOCATION_RESTRICTED for single-line API error, got %+v", singleLine)
		}
	})
}

func TestDetectForeignAntigravitySettingsProxy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	var profileBase string
	switch runtime.GOOS {
	case "windows":
		profileBase = home
	case "darwin":
		profileBase = filepath.Join(home, "Library", "Application Support")
	default:
		profileBase = home
	}

	settingsPath := filepath.Join(profileBase, "Antigravity - Insiders", "User", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		t.Fatal(err)
	}

	// Comment-only settings without an active http.proxy must be ignored.
	commentOnly := "{\n  // \"http.proxy\": \"http://127.0.0.1:8047\",\n  \"editor.fontSize\": 14, // \"http.proxy\": \"http://127.0.0.1:8047\"\n  /* \"http.proxy\": \"http://127.0.0.1:8047\" */\n}\n"
	if err := os.WriteFile(settingsPath, []byte(commentOnly), 0o600); err != nil {
		t.Fatal(err)
	}
	if fp := DetectForeignAntigravitySettingsProxy(8899, 8899); fp != nil {
		t.Fatalf("expected comment-only http.proxy to be ignored, got %+v", fp)
	}

	// Cleared http.proxy must also be ignored.
	cleared := "{\n  \"http.proxy\": \"\"\n}\n"
	if err := os.WriteFile(settingsPath, []byte(cleared), 0o600); err != nil {
		t.Fatal(err)
	}
	if fp := DetectForeignAntigravitySettingsProxy(8899, 8899); fp != nil {
		t.Fatalf("expected empty http.proxy to be ignored, got %+v", fp)
	}

	// Unrelated directories sorted before Antigravity must not exhaust the scan cap.
	for i := 0; i < maxAntigravityProfileScan+10; i++ {
		if err := os.MkdirAll(filepath.Join(profileBase, "000-unrelated-"+strconv.Itoa(i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	// AgyConnect's own loopback port (including JSON slash-escaped URLs) must not be flagged as foreign.
	for _, ours := range []string{
		"{\n  \"http.proxy\": \"http://127.0.0.1:8899\"\n}\n",
		"{\n  \"http.proxy\": \"http:\\/\\/127.0.0.1:8899\"\n}\n",
	} {
		if err := os.WriteFile(settingsPath, []byte(ours), 0o600); err != nil {
			t.Fatal(err)
		}
		if fp := DetectForeignAntigravitySettingsProxy(8899, 8899); fp != nil {
			t.Fatalf("expected AgyConnect's own proxy port not to be flagged (%s), got %+v", ours, fp)
		}
	}

	// Credentials in foreign http.proxy must be redacted before surfacing or logging.
	withCreds := "{\n  \"http.proxy\": \"http://alice:supersecret@127.0.0.1:8047\"\n}\n"
	if err := os.WriteFile(settingsPath, []byte(withCreds), 0o600); err != nil {
		t.Fatal(err)
	}
	fpCreds := DetectForeignAntigravitySettingsProxy(8899, 8899)
	if fpCreds == nil || strings.Contains(fpCreds.Value, "supersecret") || fpCreds.Value != "http://alice:***@127.0.0.1:8047" {
		t.Fatalf("expected redacted foreign proxy value, got %+v", fpCreds)
	}

	// Malformed URLs with credentials (including slashes in password) must still be redacted by fallback logic.
	for _, tc := range []struct {
		raw        string
		secret     string
		wantSubstr string
	}{
		{"socks5h://alice:supersecret@127.0.0.1:badport", "supersecret", "alice:***@"},
		{"alice:supersecret@127.0.0.1:badport", "supersecret", "alice:***@"},
		{"http://alice:sec/ret@127.0.0.1:badport", "sec/ret", "http://***@127.0.0.1:badport"},
	} {
		redacted := redactSettingsProxyValue(tc.raw)
		if strings.Contains(redacted, tc.secret) || !strings.Contains(redacted, tc.wantSubstr) {
			t.Fatalf("redactSettingsProxyValue(%q) = %q, expected %q without %q", tc.raw, redacted, tc.wantSubstr, tc.secret)
		}
	}

	// Non-HTTP scheme or mismatching active port must still be flagged as foreign.
	socksOwnPort := "{\n  \"http.proxy\": \"socks5://127.0.0.1:8899\"\n}\n"
	if err := os.WriteFile(settingsPath, []byte(socksOwnPort), 0o600); err != nil {
		t.Fatal(err)
	}
	if fp := DetectForeignAntigravitySettingsProxy(8899, 8899); fp == nil {
		t.Fatal("expected socks5://127.0.0.1:8899 to be flagged as foreign")
	}

	mismatchActive := "{\n  \"http.proxy\": \"http://127.0.0.1:8899\"\n}\n"
	if err := os.WriteFile(settingsPath, []byte(mismatchActive), 0o600); err != nil {
		t.Fatal(err)
	}
	if fp := DetectForeignAntigravitySettingsProxy(8899, 9000); fp == nil {
		t.Fatal("expected http://127.0.0.1:8899 to be flagged when activePort=9000")
	}

	// Later null setting overrides earlier http.proxy string.
	overriddenNull := "{\n  \"http.proxy\": \"http://127.0.0.1:8047\",\n  \"http.proxy\": null\n}\n"
	if err := os.WriteFile(settingsPath, []byte(overriddenNull), 0o600); err != nil {
		t.Fatal(err)
	}
	if fp := DetectForeignAntigravitySettingsProxy(8899, 8899); fp != nil {
		t.Fatalf("expected http.proxy overridden by null to be ignored, got %+v", fp)
	}

	// A foreign proxy in settings.json must be reported and surfaced in diagnostics.
	foreign := "{\n  \"editor.fontSize\": 14,\n  \"http.proxy\": \"http://127.0.0.1:8047\"\n}\n"
	if err := os.WriteFile(settingsPath, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	fp := DetectForeignAntigravitySettingsProxy(8899, 8899)
	if fp == nil || fp.Value != "http://127.0.0.1:8047" || fp.Path != settingsPath {
		t.Fatalf("expected foreign settings proxy to be detected, got %+v", fp)
	}

	paths, _ := config.ResolvePaths(t.TempDir())
	checks := RunDiagnosticsWithPort(paths, 8899, 8899)
	var found bool
	for _, c := range checks {
		if c.Name == "antigravity_settings_proxy" {
			found = true
			if c.OK || c.Code != "FOREIGN_SETTINGS_PROXY" || !strings.Contains(c.Summary, "127.0.0.1:8047") {
				t.Fatalf("unexpected diagnostic check: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("antigravity_settings_proxy check missing from RunDiagnosticsWithPort")
	}
}
