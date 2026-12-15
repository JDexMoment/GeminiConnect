package accounts

import (
	"context"
	"errors"
	"time"
)

var errIncompleteDesktopLogin = errors.New("profile is missing desktop sign-in credentials; sign in through Antigravity and save the account again")

// A CLI token may still be present during a desktop sign-out or token rotation.
// Never use it to replace a working desktop sign-in, even for the same email.
func losesDesktopLogin(before, next LiveState) bool {
	if HasUsableToken(before.UnifiedKeyring) || HasUsableToken(before.Keyring) {
		return !HasUsableToken(next.UnifiedKeyring) && !HasUsableToken(next.Keyring)
	}
	return hasDesktopLogin(before) && !hasDesktopLogin(next)
}

func hasDesktopLogin(st LiveState) bool {
	if HasUsableToken(st.UnifiedKeyring) || HasUsableToken(st.Keyring) || HasUsableToken(st.Files["standaloneToken"]) {
		return true
	}
	for _, db := range st.DBs {
		if HasUsableToken(db["antigravityUnifiedStateSync.oauthToken"]) || HasUsableToken(db["google.google-antigravity"]) {
			return true
		}
	}
	return false
}

// Only stores installed on this machine can carry the replacement session.
func (m *Manager) installableState(target LiveState) LiveState {
	out := LiveState{Files: target.Files}
	if m.Keyring != nil && m.Keyring.Available() {
		out.Keyring = target.Keyring
		out.UnifiedKeyring = target.UnifiedKeyring
	}
	if len(target.DBs) > 0 {
		out.DBs = make(map[string]map[string]string)
		for _, path := range m.Locator.DBPaths() {
			out.DBs[path] = lookupMapCaseOrLogical(target.DBs, path, logicalDBKey(path))
		}
	}
	return out
}

// ReapplyActiveAccount restarts the running app with its own session. Network
// recovery must never replay a saved profile or clear any credential store.
func (m *Manager) ReapplyActiveAccount(ctx context.Context, attachProxy bool) error {
	lockCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	unlock, err := AcquireSwitchLock(lockCtx, m.Paths.AccountsDir())
	if err != nil {
		return err
	}
	defer unlock()
	live, active, profile, err := m.captureSessionLocked()
	if err != nil {
		return err
	}
	if !active.SignedIn || profile == nil || !hasDesktopLogin(live) || losesDesktopLogin(profile.State, live) {
		return errors.New("no complete active account session for automatic recovery")
	}
	if !m.isAppRunning() {
		return errors.New("Antigravity is no longer running")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.App.Quit(10 * time.Second) {
		return errors.New("failed to quit Antigravity for connection recovery")
	}
	return m.App.Relaunch(attachProxy)
}
