//go:build !windows

package launcher

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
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
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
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

func stopPIDs(ctx context.Context, pids []int) {
	for _, pid := range pids {
		if PIDAlive(pid) {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
	if waitDead(ctx, pids, 600*time.Millisecond) {
		return
	}
	for _, pid := range pids {
		if PIDAlive(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	waitDead(ctx, pids, 500*time.Millisecond)
}

func waitDead(ctx context.Context, pids []int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		anyAlive := false
		for _, pid := range pids {
			if PIDAlive(pid) {
				anyAlive = true
				break
			}
		}
		if !anyAlive {
			return true
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return false
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func ensureWatchRunningAfterTakeover(_ *config.Paths, _ string) {}
