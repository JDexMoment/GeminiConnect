package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func (m *Manager) switchRollbackPath() string {
	return filepath.Join(m.Paths.AccountsDir(), rollbackFileName)
}

func (m *Manager) hasPendingSwitchRollback() bool {
	_, err := os.Stat(m.switchRollbackPath())
	return !errors.Is(err, os.ErrNotExist)
}

func (m *Manager) recoverPendingRollback() {
	if !m.hasPendingSwitchRollback() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return
	}
	defer unlock()
	if err := m.restorePendingSwitchLocked(); err != nil {
		config.DefaultLogger().Log("WARN", "accounts", "pending switch rollback: %v", err)
	}
}

func (m *Manager) restorePendingSwitchLocked() error {
	path := m.switchRollbackPath()
	prev, err := m.readEncryptedState(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		if !errors.As(err, &syntaxErr) && !errors.As(err, &typeErr) {
			return err
		}
		quarantine := fmt.Sprintf("%s.corrupt.%d", path, time.Now().UnixNano())
		return os.Rename(path, quarantine)
	}
	if m.App == nil || m.isAppRunning() {
		return fmt.Errorf("close Antigravity before restoring the previous session")
	}
	live, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return fmt.Errorf("check live session before recovery: %w", err)
	}
	target := m.installableState(stateWithoutCachedModelStatus(prev))
	if losesDesktopLogin(live, target) || (stateFingerprint(target) == "" && stateFingerprint(live) != "") {
		// A stale or incomplete snapshot must not turn a later login into a
		// sign-out. Keep the original file available for manual recovery.
		if err := os.Rename(path, fmt.Sprintf("%s.incomplete.%d", path, time.Now().UnixNano())); err != nil {
			return err
		}
		config.DefaultLogger().Log("WARN", "accounts", "incomplete rollback set aside to preserve live sign-in")
		return nil
	}
	if err := m.ApplyLiveState(prev, true); err != nil {
		return err
	}
	return os.Remove(path)
}
