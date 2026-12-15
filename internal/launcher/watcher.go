package launcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

// WatchOptions configures the auto-attach background watcher.
type WatchOptions struct {
	Paths               *config.Paths
	PreferredPort       int
	ExePath             string
	StartProxy          bool
	PollInterval        time.Duration
	AccountSyncInterval time.Duration
	OnAccountSync       func(context.Context)
	// OnWebChannelRecovery reconnects Antigravity without replacing its credentials.
	OnWebChannelRecovery func(context.Context) error
}

const (
	lsLogCheckInterval         = 15 * time.Second
	webChannelDropWindow       = 3 * time.Minute
	webChannelRecoveryCooldown = 10 * time.Minute
	webChannelDropThreshold    = 3
)

// webChannelMonitor tracks unrecovered WebChannel drops via incremental log offset
// and rate-limits automatic session recovery.
type webChannelMonitor struct {
	offsetInitialized bool
	logPath           string
	offset            int64
	drops             []time.Time
	cooldown          time.Time
}

func (m *webChannelMonitor) ensureOffset(logPath string) {
	if !m.offsetInitialized || m.logPath != logPath {
		m.offset = -1
		m.logPath = logPath
		m.offsetInitialized = true
	}
}

// observeEvents records newly seen drops, resets pending drops when WebChannel
// reconnects on its own, and prunes drops outside webChannelDropWindow.
func (m *webChannelMonitor) observeEvents(newDrops int, reconnected bool, now time.Time) int {
	for i := 0; i < newDrops; i++ {
		m.drops = append(m.drops, now)
	}
	if reconnected {
		m.drops = nil
		return newDrops
	}
	m.drops = pruneOldTimes(m.drops, now.Add(-webChannelDropWindow))
	return newDrops
}

// due reports whether repeated drops justify an automatic recovery now.
func (m *webChannelMonitor) due(now time.Time) bool {
	return len(m.drops) >= webChannelDropThreshold && !now.Before(m.cooldown)
}

// recovered starts the cooldown after a recovery attempt.
func (m *webChannelMonitor) recovered(now time.Time) {
	m.cooldown = now.Add(webChannelRecoveryCooldown)
	m.drops = nil
}

// WatchStep checks for unattached Antigravity processes and relaunches them with proxy env.
func WatchStep(ctx context.Context, opts WatchOptions) (bool, error) {
	if opts.Paths == nil || IsProxyPaused(opts.Paths) {
		return false, nil
	}
	lockCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	unlock, err := accounts.AcquireSwitchLock(lockCtx, opts.Paths.AccountsDir())
	if errors.Is(err, context.DeadlineExceeded) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer unlock()
	if hasAccountRollbackMarker(opts.Paths) {
		return false, nil
	}
	unattached := findUnattachedAntigravity(opts.Paths, true)
	if len(unattached) == 0 {
		return false, nil
	}
	appPath := FindAntigravityApp()
	if appPath == "" {
		return false, fmt.Errorf("antigravity executable not found")
	}

	port, err := StartProxyDaemon(ctx, opts.Paths, opts.PreferredPort, opts.ExePath)
	if err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	var certFile string
	if opts.Paths != nil {
		certFile = opts.Paths.CABundle()
	}
	env := ProxyEnvForPort(port, false, certFile)

	if !QuitAntigravity(5 * time.Second) {
		return false, fmt.Errorf("failed to quit Antigravity cleanly before relaunch")
	}
	if err := LaunchAntigravity(appPath, env, opts.Paths); err != nil {
		return false, err
	}
	config.DefaultLogger().Log("INFO", "antigravity", "auto-attached unattached Antigravity instance to AgyConnect proxy port=%d", port)
	return true, nil
}

// IsWatchProcessRunning reports whether another standalone watcher process holds watch.pid.
func IsWatchProcessRunning(paths *config.Paths) bool {
	if paths == nil || paths.BaseDir == "" {
		return false
	}
	watchPIDPath := filepath.Join(paths.BaseDir, "watch.pid")
	existing := ReadPIDFile(watchPIDPath)
	return existing > 0 && existing != os.Getpid() && PIDAlive(existing)
}

// AutoAttachLimiter rate-limits repeated WatchStep relaunches across background loops.
type AutoAttachLimiter struct {
	recentRelaunches []time.Time
	cooldownUntil    time.Time
}

// Step runs WatchStep unless inside a relaunch cooldown window.
func (l *AutoAttachLimiter) Step(ctx context.Context, opts WatchOptions) (bool, error) {
	now := time.Now()
	if now.Before(l.cooldownUntil) {
		return false, nil
	}
	relaunched, err := WatchStep(ctx, opts)
	if err != nil || !relaunched {
		return relaunched, err
	}
	now = time.Now()
	l.recentRelaunches = append(pruneOldTimes(l.recentRelaunches, now.Add(-60*time.Second)), now)
	if len(l.recentRelaunches) >= 3 {
		l.cooldownUntil = now.Add(60 * time.Second)
	} else {
		l.cooldownUntil = now.Add(6 * time.Second)
	}
	return true, nil
}

func isAccountOperationActive(paths *config.Paths) bool {
	if paths == nil || paths.BaseDir == "" {
		return false
	}
	return hasAccountRollbackMarker(paths) || isSwitchLockHeld(paths.AccountsDir())
}

func hasAccountRollbackMarker(paths *config.Paths) bool {
	for _, marker := range []string{".pending_add_rollback.json", ".rollback.json"} {
		if _, err := os.Stat(filepath.Join(paths.AccountsDir(), marker)); err == nil {
			return true
		}
	}
	return false
}

// checkWebChannelRecovery requests a restart after repeated unrecovered WebChannel drops.
func checkWebChannelRecovery(ctx context.Context, opts WatchOptions, m *webChannelMonitor) {
	if opts.OnWebChannelRecovery == nil || IsProxyPaused(opts.Paths) || isAccountOperationActive(opts.Paths) {
		return
	}
	logPath := FindAntigravityLSLogPath()
	if logPath == "" {
		return
	}
	m.ensureOffset(logPath)
	lines, err := ReadAppendedAntigravityLSLog(logPath, &m.offset)
	if err != nil || len(lines) == 0 {
		return
	}
	sum := AnalyzeAntigravityLSLog(lines)
	now := time.Now()
	if sum.WebChannelDrops > 0 {
		config.DefaultLogger().Log("WARN", "antigravity", "webchannel disconnect detected new=%d unrecovered=%d reconnected=%v", sum.WebChannelDrops, sum.WebChannelUnrecovered, sum.WebChannelReconnected)
	}
	m.observeEvents(sum.WebChannelDrops, sum.WebChannelReconnected, now)
	if !m.due(now) || len(ListAntigravityPIDs()) == 0 {
		return
	}
	config.DefaultLogger().Log("WARN", "antigravity", "repeated unrecovered webchannel drops; auto-recovering Antigravity session")
	if err := opts.OnWebChannelRecovery(ctx); err != nil {
		config.DefaultLogger().Log("ERROR", "antigravity", "auto-recovery failed: %v", err)
	} else {
		config.DefaultLogger().Log("INFO", "antigravity", "auto-recovery finished; Antigravity relaunched with its existing session")
	}
	m.recovered(now)
}

// RunWatch runs the auto-attach watcher loop until ctx is canceled.
func RunWatch(ctx context.Context, opts WatchOptions) error {
	if opts.Paths == nil {
		return fmt.Errorf("RunWatch requires non-nil paths")
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 2 * time.Second
	}
	if opts.AccountSyncInterval <= 0 {
		opts.AccountSyncInterval = 10 * time.Second
	}

	watchPIDPath := filepath.Join(opts.Paths.BaseDir, "watch.pid")
	if existing := ReadPIDFile(watchPIDPath); existing > 0 && existing != os.Getpid() && PIDAlive(existing) {
		return fmt.Errorf("watcher already running (pid %d)", existing)
	}
	if err := config.AtomicWriteFile(watchPIDPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		return err
	}
	defer func() {
		if ReadPIDFile(watchPIDPath) == os.Getpid() {
			_ = os.Remove(watchPIDPath)
		}
		if opts.StartProxy && !ServiceStatus(opts.Paths).Enabled {
			_ = StopProxyDaemon(opts.Paths, opts.PreferredPort)
		}
	}()

	if opts.StartProxy && !IsProxyPaused(opts.Paths) {
		_, _ = StartProxyDaemon(ctx, opts.Paths, opts.PreferredPort, opts.ExePath)
	}

	pollTicker := time.NewTicker(opts.PollInterval)
	defer pollTicker.Stop()
	syncTicker := time.NewTicker(opts.AccountSyncInterval)
	defer syncTicker.Stop()
	lsTicker := time.NewTicker(lsLogCheckInterval)
	defer lsTicker.Stop()

	var limiter AutoAttachLimiter
	var wcMonitor webChannelMonitor

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-syncTicker.C:
			if opts.OnAccountSync != nil {
				opts.OnAccountSync(ctx)
			}
		case <-lsTicker.C:
			checkWebChannelRecovery(ctx, opts, &wcMonitor)
		case <-pollTicker.C:
			if opts.StartProxy && !IsProxyPaused(opts.Paths) && FindHealthyPort(opts.PreferredPort, opts.Paths, true) == 0 {
				_, _ = StartProxyDaemon(ctx, opts.Paths, opts.PreferredPort, opts.ExePath)
			}
			_, _ = limiter.Step(ctx, opts)
		}
	}
}

func stopWatchProcess(paths *config.Paths) {
	if paths == nil {
		return
	}
	watchPIDPath := filepath.Join(paths.BaseDir, "watch.pid")
	if pid := ReadPIDFile(watchPIDPath); pid > 0 && PIDAlive(pid) {
		_ = StopProcessTree(pid)
	}
	_ = os.Remove(watchPIDPath)
}

func pruneOldTimes(times []time.Time, cutoff time.Time) []time.Time {
	var out []time.Time
	for _, t := range times {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}
