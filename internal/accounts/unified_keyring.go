package accounts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

const userScopeFileName = "credential-user-scope"

func (m *Manager) dualKeyring() DualKeyringStore {
	if m == nil || m.Keyring == nil {
		return nil
	}
	dk, _ := m.Keyring.(DualKeyringStore)
	return dk
}

func (m *Manager) readUnifiedKeyring() (string, error) {
	dk := m.dualKeyring()
	if dk == nil || !dk.Available() {
		return "", nil
	}
	return dk.ReadUnified()
}

func (m *Manager) writeUnifiedKeyring(secret string) error {
	dk := m.dualKeyring()
	if dk == nil || !dk.Available() {
		return nil
	}
	return dk.WriteUnified(secret)
}

func (m *Manager) deleteUnifiedKeyring() error {
	dk := m.dualKeyring()
	if dk == nil || !dk.Available() {
		return nil
	}
	return dk.DeleteUnified()
}

func (m *Manager) syncUnifiedSessionMarker(state LiveState, clearMissing bool) error {
	if m == nil || m.Locator == nil {
		return nil
	}
	flagPath := m.Locator.UnifiedSessionFlagPath()
	if flagPath == "" {
		return nil
	}
	if state.UnifiedKeyring != "" {
		if _, err := os.Stat(flagPath); err == nil {
			return nil
		}
		return config.AtomicWriteFile(flagPath, nil, 0o600)
	}
	if clearMissing {
		if err := os.Remove(flagPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove unified session marker: %w", err)
		}
	}
	return nil
}

func (m *Manager) captureUserScopes() (map[string]string, error) {
	if m == nil || m.Locator == nil {
		return nil, nil
	}
	out := make(map[string]string)
	var errs []error
	for _, scopePath := range m.Locator.UserScopePaths() {
		raw, err := os.ReadFile(scopePath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("read %s: %w", userScopeFileName, err))
			continue
		}
		if scope := strings.TrimSpace(string(raw)); scope != "" {
			out[logicalAppStorageKey(scopePath)] = scope
		}
	}
	if len(out) == 0 {
		return nil, errors.Join(errs...)
	}
	return out, errors.Join(errs...)
}

func (m *Manager) applyUserScopes(scopes map[string]string, clearMissing bool) error {
	if m == nil || m.Locator == nil {
		return nil
	}
	for _, dir := range m.Locator.ExistingAppDataDirs() {
		scopePath := filepath.Join(dir, userScopeFileName)
		scope := strings.TrimSpace(lookupMapCaseOrLogical(scopes, scopePath, logicalAppStorageKey(scopePath)))
		if scope != "" {
			if err := config.AtomicWriteFile(scopePath, []byte(scope), 0o600); err != nil {
				return fmt.Errorf("write %s %q: %w", userScopeFileName, scopePath, err)
			}
			continue
		}
		if clearMissing {
			if err := os.Remove(scopePath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove %s %q: %w", userScopeFileName, scopePath, err)
			}
		}
	}
	return nil
}

// sanitizeUnifiedSnapshot drops a stale legacy keyring token from a unified profile snapshot
// when the legacy slot carries a different account's credentials.
func sanitizeUnifiedSnapshot(st LiveState) LiveState {
	if !HasUsableToken(st.UnifiedKeyring) || !HasUsableToken(st.Keyring) {
		return st
	}
	unifiedEmail := ExtractEmail(st.UnifiedKeyring)
	legacyEmail := ExtractEmail(st.Keyring)
	unifiedFP := TokenFingerprint(st.UnifiedKeyring)
	legacyFP := TokenFingerprint(st.Keyring)
	conflict := (unifiedEmail != "" && legacyEmail != "" && unifiedEmail != legacyEmail) ||
		(unifiedEmail != "" && legacyEmail == "" && legacyFP != "" && legacyFP != unifiedFP) ||
		(unifiedEmail == "" && legacyEmail != "")
	if !conflict {
		return st
	}
	out := st
	out.Keyring = ""
	return out
}

func hasAuthoritativeUnifiedSession(identities []StoreIdentity) bool {
	for _, id := range identities {
		if id.Store == "keyring:unified" && id.HasToken {
			return true
		}
	}
	return false
}
