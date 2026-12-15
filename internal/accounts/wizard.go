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

// BeginAddAccount snapshots the current session to a saved profile + .pending_add_rollback.json and clears stores.
func (m *Manager) BeginAddAccount(ctx context.Context, attachProxy bool) error {
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return err
	}
	defer unlock()

	// Reopening the dialog resumes the existing flow, even if the user
	// has already signed in and has yet to click Finish.
	rbPath := filepath.Join(m.Paths.AccountsDir(), pendingAddRollbackFileName)
	if _, err := m.readEncryptedState(rbPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read pending-add rollback: %w", err)
	}

	if access := m.CheckStoreAccess(); !access.Accessible {
		first := access.Issues[0]
		return fmt.Errorf("cannot access Antigravity profile files (%s): %s", first.Path, first.Error)
	}

	wasRunning := false
	if m.App != nil && m.App.IsRunning() {
		wasRunning = true
		if !m.App.Quit(10 * time.Second) {
			return fmt.Errorf("failed to quit Antigravity before adding account")
		}
	}

	relaunchIfNeeded := func() {
		if wasRunning && m.App != nil {
			_ = m.App.Relaunch(attachProxy)
		}
	}
	if err := m.restorePendingSwitchLocked(); err != nil {
		return fmt.Errorf("recover previous account switch: %w", err)
	}

	prev, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		relaunchIfNeeded()
		return fmt.Errorf("capture current session before add: %w", err)
	}
	if _, _, fp, _ := inspectLiveState(prev); fp != "" {
		if _, err := m.saveStateAsProfileLocked(prev, "", true); err != nil {
			relaunchIfNeeded()
			return fmt.Errorf("auto-save current account before add: %w", err)
		}
	}

	if err := m.writeEncryptedState(rbPath, prev); err != nil {
		relaunchIfNeeded()
		return fmt.Errorf("save pending-add rollback: %w", err)
	}

	restoreAfterFailure := func(cause error, relaunch bool) error {
		if m.isAppRunning() && !m.App.Quit(10*time.Second) {
			return errors.Join(cause, errors.New("could not quit Antigravity for rollback"))
		}
		if err := m.ApplyLiveState(prev, true); err != nil {
			return errors.Join(cause, fmt.Errorf("restore previous account session: %w", err))
		}
		if err := os.Remove(rbPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(cause, fmt.Errorf("clear pending-add rollback: %w", err))
		}
		if relaunch {
			relaunchIfNeeded()
		}
		return cause
	}

	config.DefaultLogger().Log("INFO", "accounts", "clearing live credentials for add-account sign-in")
	if err := m.ClearActiveSession(); err != nil {
		return restoreAfterFailure(fmt.Errorf("clear session for add account: %w", err), true)
	}
	if m.App != nil {
		if err := m.App.Relaunch(attachProxy); err != nil {
			return restoreAfterFailure(fmt.Errorf("relaunch Antigravity for sign-in: %w", err), false)
		}
	}
	return nil
}

// HasPendingAdd reports whether an add-account flow is currently in progress.
func (m *Manager) HasPendingAdd() bool {
	if m == nil || m.Paths == nil {
		return false
	}
	_, err := os.Stat(filepath.Join(m.Paths.AccountsDir(), pendingAddRollbackFileName))
	return err == nil
}

// FinishAddAccount saves the newly signed-in session and removes .pending_add_rollback.json.
func (m *Manager) FinishAddAccount(ctx context.Context, name string) (*Profile, error) {
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return nil, err
	}
	defer unlock()

	st, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return nil, fmt.Errorf("capture live state: %w", err)
	}
	prof, err := m.saveStateAsProfileLocked(st, name, true)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(filepath.Join(m.Paths.AccountsDir(), pendingAddRollbackFileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("clear pending-add rollback: %w", err)
	}
	return prof, nil
}

// CancelAddAccount restores the session saved by BeginAddAccount and cleans up the rollback file.
func (m *Manager) CancelAddAccount(ctx context.Context, attachProxy bool, restart bool) error {
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return err
	}
	defer unlock()

	rbPath := filepath.Join(m.Paths.AccountsDir(), pendingAddRollbackFileName)
	prev, err := m.readEncryptedState(rbPath)
	if err != nil {
		return fmt.Errorf("read pending-add rollback: %w", err)
	}
	if m.isAppRunning() {
		if !restart {
			return errors.New("close Antigravity before restoring the previous account without a restart")
		}
		if !m.App.Quit(10 * time.Second) {
			return fmt.Errorf("failed to quit Antigravity before restoring account")
		}
	}
	if err := m.ApplyLiveState(prev, true); err != nil {
		return fmt.Errorf("restore pending-add rollback: %w", err)
	}
	config.DefaultLogger().Log("INFO", "accounts", "previous credentials restored after canceling add-account")
	if err := os.Remove(rbPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear pending-add rollback: %w", err)
	}
	if restart && m.App != nil {
		return m.App.Relaunch(attachProxy)
	}
	return nil
}

func (m *Manager) writeEncryptedState(path string, st LiveState) error {
	if err := config.EnsureDir(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	protected, err := ProtectState(st)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(protected, "", "  ")
	if err != nil {
		return err
	}
	return config.AtomicWriteFile(path, data, 0o600)
}

func (m *Manager) readEncryptedState(path string) (LiveState, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return LiveState{}, err
	}
	var st LiveState
	if err := json.Unmarshal(raw, &st); err != nil {
		return LiveState{}, err
	}
	return UnprotectState(st)
}
