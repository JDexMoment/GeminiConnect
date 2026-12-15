package accounts

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

const (
	rollbackFileName           = ".rollback.json"
	pendingAddRollbackFileName = ".pending_add_rollback.json"
)

// Manager orchestrates account snapshots, switching, rollback, and store sync.
type Manager struct {
	Paths          *config.Paths
	Locator        *StoreLocator
	Keyring        KeyringStore
	App            AppController
	quotaRefreshMu sync.Mutex
	fileMu         sync.RWMutex
}

// NewManager creates an account Manager.
func NewManager(paths *config.Paths, locator *StoreLocator, kr KeyringStore, app AppController) (*Manager, error) {
	if paths == nil {
		return nil, fmt.Errorf("accounts manager requires non-nil paths")
	}
	if locator == nil {
		locator = NewStoreLocator("")
	}
	if kr == nil {
		kr = NewOSKeyring()
	}
	mgr := &Manager{
		Paths:   paths,
		Locator: locator,
		Keyring: kr,
		App:     app,
	}
	// Status readers have no way to confirm that the app has closed.
	if app != nil {
		mgr.recoverPendingRollback()
	}
	return mgr, nil
}

func (m *Manager) isAppRunning() bool {
	return m != nil && m.App != nil && m.App.IsRunning()
}

func stateWithoutCachedModelStatus(in LiveState) LiveState {
	out := in
	if len(in.DBs) == 0 {
		return out
	}
	out.DBs = make(map[string]map[string]string, len(in.DBs))
	for dbKey, kvs := range in.DBs {
		next := make(map[string]string, len(kvs))
		for k, v := range kvs {
			if k == "antigravityUnifiedStateSync.userStatus" || k == "antigravityUnifiedStateSync.modelCredits" {
				continue
			}
			next[k] = v
		}
		out.DBs[dbKey] = next
	}
	return out
}

func logicalDBKey(dbPath string) string {
	slash := filepath.ToSlash(dbPath)
	low := strings.ToLower(slash)
	if idx := strings.Index(low, "/user/globalstorage/"); idx >= 0 {
		appDir := filepath.Base(slash[:idx])
		if appDir != "" && appDir != "." && appDir != "/" {
			return appDir + "/globalStorage/" + filepath.Base(dbPath)
		}
	}
	if strings.Contains(low, "/globalstorage/") {
		return "globalStorage/" + filepath.Base(dbPath)
	}
	return filepath.Base(dbPath)
}

func logicalAppStorageKey(appPath string) string {
	parent := filepath.Base(filepath.Dir(appPath))
	if parent != "" && parent != "." && parent != "/" {
		return parent + "/" + filepath.Base(appPath)
	}
	return filepath.Base(appPath)
}

func legacyLogicalKey(logicalKey string) string {
	low := strings.ToLower(logicalKey)
	if idx := strings.Index(low, "/globalstorage/"); idx >= 0 {
		return "globalStorage/" + filepath.Base(logicalKey)
	}
	return filepath.Base(logicalKey)
}

func lookupMapCaseOrLogical[V any](m map[string]V, absPath, logicalKey string) V {
	var zero V
	if m == nil {
		return zero
	}
	if v, ok := m[logicalKey]; ok {
		return v
	}
	if v, ok := m[absPath]; ok {
		return v
	}
	normAbs := strings.ToLower(filepath.Clean(absPath))
	for k, v := range m {
		if strings.ToLower(filepath.Clean(k)) == normAbs || strings.EqualFold(k, logicalKey) {
			return v
		}
	}
	legacyKey := legacyLogicalKey(logicalKey)
	if legacyKey != "" && legacyKey != logicalKey {
		if v, ok := m[legacyKey]; ok {
			return v
		}
		for k, v := range m {
			if strings.EqualFold(k, legacyKey) {
				return v
			}
		}
	}
	return zero
}

// CaptureLiveStateWithErrors reads the current credentials across all 4 stores,
// returning an error if any existing store fails to read.
func (m *Manager) CaptureLiveStateWithErrors() (LiveState, error) {
	st := LiveState{
		Files:      make(map[string]string),
		DBs:        make(map[string]map[string]string),
		AppStorage: make(map[string]map[string]any),
	}
	var errs []error

	if m.Keyring != nil && m.Keyring.Available() {
		secret, err := m.Keyring.Read()
		if err != nil {
			errs = append(errs, fmt.Errorf("read keyring: %w", err))
		} else if secret != "" {
			st.Keyring = secret
		}
		unified, err := m.readUnifiedKeyring()
		if err != nil {
			errs = append(errs, fmt.Errorf("read unified keyring: %w", err))
		} else if unified != "" {
			st.UnifiedKeyring = unified
		}
	}

	for name, path := range m.Locator.TokenFilePaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("read token file %s: %w", name, err))
			continue
		}
		if len(data) > 0 {
			st.Files[name] = string(data)
		}
	}

	for _, dbPath := range m.Locator.DBPaths() {
		kvs, err := ReadDBAuth(dbPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("read db %s: %w", filepath.Base(dbPath), err))
			continue
		}
		if len(kvs) > 0 {
			st.DBs[logicalDBKey(dbPath)] = kvs
		}
	}

	for _, appPath := range m.Locator.AppStoragePaths() {
		kvs, err := ReadAppStorageKeys(appPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("read app storage %s: %w", filepath.Base(appPath), err))
			continue
		}
		if len(kvs) > 0 {
			st.AppStorage[logicalAppStorageKey(appPath)] = kvs
		}
	}
	if scopes, err := m.captureUserScopes(); err != nil {
		errs = append(errs, err)
	} else if len(scopes) > 0 {
		st.UserScopes = scopes
	}
	return st, errors.Join(errs...)
}

// CaptureLiveState reads the current credentials across all 4 stores.
func (m *Manager) CaptureLiveState() LiveState {
	st, _ := m.CaptureLiveStateWithErrors()
	return st
}

// ApplyLiveState writes state to all 4 stores, clearing missing keys when clearMissing is true.
func (m *Manager) ApplyLiveState(state LiveState, clearMissing bool) error {
	if m.Keyring != nil && m.Keyring.Available() {
		if state.Keyring != "" {
			if err := m.Keyring.Write(state.Keyring); err != nil {
				return fmt.Errorf("write keyring: %w", err)
			}
		} else if clearMissing {
			if err := m.Keyring.Delete(); err != nil {
				return fmt.Errorf("delete keyring: %w", err)
			}
		}
		if state.UnifiedKeyring != "" {
			if err := m.writeUnifiedKeyring(state.UnifiedKeyring); err != nil {
				return fmt.Errorf("write unified keyring: %w", err)
			}
		} else if clearMissing {
			if err := m.deleteUnifiedKeyring(); err != nil {
				return fmt.Errorf("delete unified keyring: %w", err)
			}
		}
	}
	if err := m.syncUnifiedSessionMarker(state, clearMissing); err != nil {
		return err
	}

	for name, path := range m.Locator.TokenFilePaths() {
		if content, ok := state.Files[name]; ok && content != "" {
			if err := config.AtomicWriteFile(path, []byte(content), 0o600); err != nil {
				return fmt.Errorf("write token file %s: %w", name, err)
			}
		} else if clearMissing {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove token file %s: %w", name, err)
			}
		}
	}

	for _, dbPath := range m.Locator.DBPaths() {
		kvs := lookupMapCaseOrLogical(state.DBs, dbPath, logicalDBKey(dbPath))
		if err := WriteDBAuth(dbPath, kvs, clearMissing); err != nil {
			return fmt.Errorf("sync db %q: %w", dbPath, err)
		}
	}

	for _, appPath := range m.Locator.AppStoragePaths() {
		kvs := lookupMapCaseOrLogical(state.AppStorage, appPath, logicalAppStorageKey(appPath))
		if err := WriteAppStorageKeys(appPath, kvs, clearMissing); err != nil {
			return fmt.Errorf("sync app_storage %q: %w", appPath, err)
		}
	}
	return m.applyUserScopes(state.UserScopes, clearMissing)
}

// ClearActiveSession removes credentials from all 4 stores.
func (m *Manager) ClearActiveSession() error {
	return m.ApplyLiveState(LiveState{}, true)
}

// VerifyLiveState checks that the live stores match expectedEmail and expectedFP without conflicts.
func (m *Manager) VerifyLiveState(expectedEmail, expectedFP string) error {
	return m.verifyLiveStateAgainst(nil, expectedEmail, expectedFP)
}

func (m *Manager) verifyLiveStateAgainst(expectedState *LiveState, expectedEmail, expectedFP string) error {
	st, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return fmt.Errorf("verify live state capture failed: %w", err)
	}
	identities, _, _, _ := inspectLiveState(st)

	var allowedFPs map[string]bool
	if expectedState != nil {
		expIDs, _, _, _ := inspectLiveState(*expectedState)
		allowedFPs = make(map[string]bool, len(expIDs))
		for _, eid := range expIDs {
			if eid.HasToken && eid.Fingerprint != "" {
				allowedFPs[eid.Fingerprint] = true
			}
		}
	}

	var matchedFP, matchedEmail, hasAnyToken, matchedSavedToken bool
	normExpected := NormalizeEmail(expectedEmail)
	if err := checkSessionEmails(identities, normExpected); err != nil {
		return err
	}
	for _, id := range identities {
		if id.HasToken {
			hasAnyToken = true
			matchedSavedToken = matchedSavedToken || allowedFPs[id.Fingerprint]
			if expectedFP != "" && id.Fingerprint != "" {
				if id.Fingerprint == expectedFP {
					matchedFP = true
				} else if allowedFPs[id.Fingerprint] {
					// Secondary token from the same target profile (e.g. CLI vs Desktop).
				} else if normExpected == "" || (id.Email != "" && id.Email != normExpected) {
					return fmt.Errorf("store %s has conflicting token fingerprint %s (want %s)", id.Store, id.Fingerprint, expectedFP)
				}
			}
		}
		if normExpected != "" && id.Email == normExpected {
			matchedEmail = true
		}
	}
	if expectedState != nil && expectedFP == "" && !matchedSavedToken {
		return fmt.Errorf("no saved sign-in credentials found in live stores")
	}
	if expectedFP != "" && !matchedFP && !(normExpected != "" && matchedEmail && hasAnyToken) {
		return fmt.Errorf("expected token fingerprint %s not found in live stores", expectedFP)
	}
	if normExpected != "" && !matchedEmail && !(expectedFP != "" && matchedFP) {
		return fmt.Errorf("expected email %q not found in live stores", expectedEmail)
	}
	return nil
}

// GetActiveStatus returns the currently signed-in account and matches it to saved profiles.
func (m *Manager) GetActiveStatus() (ActiveStatus, error) {
	_, email, fp, source := inspectLiveState(m.CaptureLiveState())
	if fp == "" {
		return ActiveStatus{}, nil
	}
	profiles, _ := m.loadAllProfiles()
	status, _ := matchActiveProfile(email, fp, source, profiles)
	return status, nil
}

func matchActiveProfile(email, fp, source string, profiles []*Profile) (ActiveStatus, *Profile) {
	if fp == "" {
		return ActiveStatus{}, nil
	}

	status := ActiveStatus{
		SignedIn:    true,
		Email:       email,
		Fingerprint: fp,
		Source:      source,
	}

	for _, p := range profiles {
		if fp != "" && p.Fingerprint == fp {
			status.ProfileName = p.Name
			status.Quota = p.Quota
			if status.Email == "" {
				status.Email = p.Email
			}
			return status, p
		}
	}
	for _, p := range profiles {
		if email != "" && NormalizeEmail(p.Email) == NormalizeEmail(email) {
			status.ProfileName = p.Name
			status.Quota = p.Quota
			return status, p
		}
	}
	return status, nil
}

// ListAccounts returns the active status and all saved account summaries.
func (m *Manager) ListAccounts() (ActiveStatus, []AccountSummary, error) {
	active, err := m.GetActiveStatus()
	if err != nil {
		return ActiveStatus{}, nil, err
	}
	profiles, err := m.loadAllProfiles()
	if err != nil {
		return active, nil, err
	}

	summaries := make([]AccountSummary, 0, len(profiles))
	for _, p := range profiles {
		summaries = append(summaries, AccountSummary{
			Name:           p.Name,
			Email:          p.Email,
			Fingerprint:    p.Fingerprint,
			SavedAt:        p.SavedAt,
			LastSwitchedAt: p.LastSwitchedAt,
			Active:         active.SignedIn && active.ProfileName == p.Name,
			Quota:          p.Quota,
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].Name < summaries[j].Name
	})
	return active, summaries, nil
}

// SaveCurrentAccount snapshots the active session to a named profile.
func (m *Manager) SaveCurrentAccount(ctx context.Context, name string) (*Profile, error) {
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return nil, err
	}
	defer unlock()

	return m.saveCurrentLocked(name)
}

func (m *Manager) saveCurrentLocked(name string) (*Profile, error) {
	st, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return nil, fmt.Errorf("capture live state: %w", err)
	}
	return m.saveStateAsProfileLocked(st, name, false)
}

func (m *Manager) saveStateAsProfileLocked(st LiveState, name string, updateExisting bool) (*Profile, error) {
	st = sanitizeUnifiedSnapshot(st)
	_, email, fp, _ := inspectLiveState(st)
	if fp == "" {
		return nil, fmt.Errorf("no active signed-in session found")
	}

	if updateExisting && name == "" {
		profiles, _ := m.loadAllProfiles()
		for _, p := range profiles {
			if p.Fingerprint == fp || (email != "" && NormalizeEmail(p.Email) == NormalizeEmail(email)) {
				if losesDesktopLogin(p.State, st) {
					return nil, errIncompleteDesktopLogin
				}
				if email != "" {
					p.Email = email
				}
				p.Fingerprint = fp
				p.SavedAt = time.Now().UTC().Format(time.RFC3339)
				p.State = st
				if err := m.saveProfile(p); err != nil {
					return nil, err
				}
				return p, nil
			}
		}
	}

	if name != "" {
		name = NormalizeProfileNameInput(name)
	}
	if name == "" {
		base := SanitizeProfileName(email)
		if base == "" {
			base = "account"
		}
		name = m.disambiguateName(base, email)
	}
	if err := ValidateProfileName(name); err != nil {
		return nil, err
	}
	var preservedQuota *QuotaSnapshot
	var preservedSwitchedAt string
	profiles, _ := m.loadAllProfiles()
	for _, existing := range profiles {
		if strings.EqualFold(existing.Name, name) {
			if !updateExisting || (existing.Email != "" && email != "" && NormalizeEmail(existing.Email) != NormalizeEmail(email)) {
				return nil, fmt.Errorf("profile %q already exists (conflicts with %q)", name, existing.Name)
			}
			if losesDesktopLogin(existing.State, st) {
				return nil, errIncompleteDesktopLogin
			}
			preservedQuota = existing.Quota
			preservedSwitchedAt = existing.LastSwitchedAt
		} else if existing.Fingerprint == fp || (email != "" && NormalizeEmail(existing.Email) == NormalizeEmail(email)) {
			if preservedQuota == nil {
				preservedQuota = existing.Quota
			}
			if preservedSwitchedAt == "" {
				preservedSwitchedAt = existing.LastSwitchedAt
			}
		}
	}

	prof := &Profile{
		SchemaVersion:  SchemaVersion,
		Name:           name,
		Email:          email,
		Fingerprint:    fp,
		SavedAt:        time.Now().UTC().Format(time.RFC3339),
		LastSwitchedAt: preservedSwitchedAt,
		Quota:          preservedQuota,
		State:          st,
	}
	if err := m.saveProfile(prof); err != nil {
		return nil, err
	}
	return prof, nil
}

func (m *Manager) syncStateToProfileLocked(st LiveState) (string, string, error) {
	st = sanitizeUnifiedSnapshot(st)
	identities, email, fp, _ := inspectLiveState(st)
	if fp == "" {
		return "none", "", nil
	}
	if err := checkSessionEmails(identities, email); err != nil {
		return "", "", err
	}

	profiles, _ := m.loadAllProfiles()
	if err := checkKnownTokenOwners(identities, email, profiles); err != nil {
		return "", "", err
	}
	for _, p := range profiles {
		if p.Fingerprint == fp || (email != "" && NormalizeEmail(p.Email) == NormalizeEmail(email)) {
			if losesDesktopLogin(p.State, st) {
				return "skipped", p.Name, nil
			}
			if email != "" {
				p.Email = email
			}
			p.Fingerprint = fp
			p.State = st
			if err := m.saveProfile(p); err != nil {
				return "", "", err
			}
			return "updated", p.Name, nil
		}
	}

	prof, err := m.saveStateAsProfileLocked(st, "", false)
	if err != nil {
		return "", "", err
	}
	return "created", prof.Name, nil
}

// AutoSaveActiveAccount captures and saves/updates the currently logged-in account if not already pending add.
func (m *Manager) AutoSaveActiveAccount(ctx context.Context) (string, string, error) {
	lockCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	unlock, err := AcquireSwitchLock(lockCtx, m.Paths.AccountsDir())
	if err != nil {
		return "skipped", "", nil
	}
	defer unlock()

	if m.HasPendingAdd() || m.hasPendingSwitchRollback() {
		return "skipped", "", nil
	}

	st, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return "skipped", "", err
	}
	return m.syncStateToProfileLocked(st)
}

// SwitchAccount atomically switches the active session to the named profile with rollback on failure.
func (m *Manager) SwitchAccount(ctx context.Context, name string, restart bool, attachProxy bool) (*SwitchResult, error) {
	if err := ValidateProfileName(name); err != nil {
		return nil, err
	}
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return nil, err
	}
	defer unlock()
	return m.switchAccountLocked(name, restart, attachProxy)
}

func (m *Manager) switchAccountLocked(name string, restart bool, attachProxy bool) (*SwitchResult, error) {
	if m.HasPendingAdd() {
		return nil, fmt.Errorf("finish or cancel adding the new account before switching")
	}

	target, err := m.loadProfile(name)
	if err != nil {
		return nil, fmt.Errorf("load profile %q: %w", name, err)
	}
	candidate := m.installableState(stateWithoutCachedModelStatus(target.State))
	if stateFingerprint(candidate) == "" {
		return nil, fmt.Errorf("profile %q has no saved sign-in credentials", name)
	}
	if !HasUsableToken(candidate.Keyring) && !HasUsableToken(candidate.UnifiedKeyring) && !m.hasPendingSwitchRollback() {
		live, err := m.CaptureLiveStateWithErrors()
		if err != nil {
			return nil, fmt.Errorf("check desktop session before switch: %w", err)
		}
		if losesDesktopLogin(live, candidate) {
			return nil, errIncompleteDesktopLogin
		}
	}

	wasRunning := m.isAppRunning()
	if wasRunning {
		if !restart {
			return nil, errors.New("close Antigravity before switching accounts without a restart")
		}
		if !m.App.Quit(10 * time.Second) {
			return &SwitchResult{RolledBack: false}, fmt.Errorf("failed to quit Antigravity before switching")
		}
	}
	if err := m.restorePendingSwitchLocked(); err != nil {
		return &SwitchResult{RolledBack: false}, fmt.Errorf("recover previous account switch: %w", err)
	}

	previous, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		if wasRunning && m.App != nil {
			_ = m.App.Relaunch(attachProxy)
		}
		return &SwitchResult{RolledBack: false}, fmt.Errorf("capture live state: %w", err)
	}

	// Preserve refreshed tokens or an unsaved logged-in session before overwriting live stores.
	var syncWarn string
	if _, _, syncErr := m.syncStateToProfileLocked(previous); syncErr == nil {
		// Re-load target in case target itself was just updated from live stores.
		if reloaded, err := m.loadProfile(name); err == nil {
			target = reloaded
		}
	} else {
		config.DefaultLogger().Log("WARN", "accounts", "failed to save previous session before switch: %v", syncErr)
		syncWarn = fmt.Sprintf("previous session could not be auto-saved: %v", syncErr)
	}

	// The app can flush a newer session on quit, and recovery may have
	// restored a different session since the initial preflight.
	if losesDesktopLogin(previous, m.installableState(target.State)) {
		if wasRunning {
			_ = m.App.Relaunch(attachProxy)
		}
		return nil, errIncompleteDesktopLogin
	}
	rbPath := m.switchRollbackPath()
	if err := m.writeEncryptedState(rbPath, previous); err != nil {
		if wasRunning && m.App != nil {
			_ = m.App.Relaunch(attachProxy)
		}
		return nil, fmt.Errorf("save rollback snapshot: %w", err)
	}

	log := config.DefaultLogger()
	log.Log("INFO", "accounts", "account switch started app_was_running=%t", wasRunning)
	rollback := func(cause error) (*SwitchResult, error) {
		rbErr := m.ApplyLiveState(previous, true)
		if rbErr == nil {
			rbErr = os.Remove(rbPath)
		}
		if rbErr == nil {
			if wasRunning && m.App != nil {
				_ = m.App.Relaunch(attachProxy)
			}
			log.Log("WARN", "accounts", "account switch failed and previous credentials were restored")
			return &SwitchResult{RolledBack: true}, fmt.Errorf("switch failed and rolled back: %w", cause)
		}
		log.Log("ERROR", "accounts", "account switch failed with incomplete credential rollback")
		return &SwitchResult{RolledBack: false}, fmt.Errorf("switch failed (%v) and rollback failed (%w); Antigravity kept stopped for recovery", cause, rbErr)
	}

	// Clear stale cached model entitlements (userStatus/modelCredits) so Antigravity fetches fresh
	// model definitions for the target account instead of referencing retired placeholder model keys.
	appliedTarget := stateWithoutCachedModelStatus(target.State)
	if err := m.ApplyLiveState(appliedTarget, true); err != nil {
		return rollback(err)
	}
	if err := m.verifyLiveStateAgainst(&appliedTarget, target.Email, target.Fingerprint); err != nil {
		return rollback(err)
	}

	target.LastSwitchedAt = time.Now().UTC().Format(time.RFC3339)
	if err := m.saveProfile(target); err != nil {
		return rollback(err)
	}
	if err := os.Remove(rbPath); err != nil {
		return rollback(fmt.Errorf("complete account switch: %w", err))
	}

	restarted := false
	warn := syncWarn
	if restart && wasRunning && m.App != nil {
		if err := m.App.Relaunch(attachProxy); err != nil {
			if warn != "" {
				warn += "; " + err.Error()
			} else {
				warn = err.Error()
			}
		} else {
			restarted = true
		}
	}

	log.Log("INFO", "accounts", "account switch stored credentials app_relaunched=%t", restarted)
	return &SwitchResult{
		SwitchedTo: target.Name,
		Email:      target.Email,
		Restarted:  restarted,
		RolledBack: false,
		Warning:    warn,
	}, nil
}

// DeleteAccount removes a saved profile JSON file.
func (m *Manager) DeleteAccount(name string) error {
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return fmt.Errorf("invalid profile name %q", name)
	}
	p, err := m.profilePath(name)
	if err != nil {
		return err
	}
	lockCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	unlock, err := AcquireSwitchLock(lockCtx, m.Paths.AccountsDir())
	if err != nil {
		return err
	}
	defer unlock()
	m.fileMu.Lock()
	var removeErr error
	for attempt := 0; attempt < 5; attempt++ {
		removeErr = os.Remove(p)
		if removeErr == nil || os.IsNotExist(removeErr) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	m.fileMu.Unlock()
	if removeErr != nil {
		return fmt.Errorf("delete profile %q: %w", name, removeErr)
	}
	return nil
}

// applyRefreshedTokensOnly writes back only token-bearing stores (keyring, token files,
// and OAuth DB keys) without touching app_storage.json or cached model/tier status keys.
func (m *Manager) applyRefreshedTokensOnly(state LiveState) error {
	tokensOnly := LiveState{
		Keyring:        state.Keyring,
		UnifiedKeyring: state.UnifiedKeyring,
		Files:          state.Files,
	}
	if len(state.DBs) > 0 {
		tokensOnly.DBs = make(map[string]map[string]string, len(state.DBs))
		for dbKey, kvs := range state.DBs {
			next := make(map[string]string)
			for _, field := range []string{"antigravityUnifiedStateSync.oauthToken", "google.google-antigravity"} {
				if v, ok := kvs[field]; ok && v != "" {
					next[field] = v
				}
			}
			if len(next) > 0 {
				tokensOnly.DBs[dbKey] = next
			}
		}
	}
	if m.Keyring != nil && m.Keyring.Available() {
		if tokensOnly.Keyring != "" {
			if err := m.Keyring.Write(tokensOnly.Keyring); err != nil {
				return fmt.Errorf("write keyring: %w", err)
			}
		}
		if tokensOnly.UnifiedKeyring != "" {
			if err := m.writeUnifiedKeyring(tokensOnly.UnifiedKeyring); err != nil {
				return fmt.Errorf("write unified keyring: %w", err)
			}
		}
	}
	for name, path := range m.Locator.TokenFilePaths() {
		if content, ok := tokensOnly.Files[name]; ok && content != "" {
			if err := config.AtomicWriteFile(path, []byte(content), 0o600); err != nil {
				return fmt.Errorf("write token file %s: %w", name, err)
			}
		}
	}
	for _, dbPath := range m.Locator.DBPaths() {
		kvs := lookupMapCaseOrLogical(tokensOnly.DBs, dbPath, logicalDBKey(dbPath))
		if len(kvs) == 0 {
			continue
		}
		if err := WriteDBAuth(dbPath, kvs, false); err != nil {
			return fmt.Errorf("sync db %q: %w", dbPath, err)
		}
	}
	return nil
}

func (m *Manager) applyRefreshedLiveIfUnchanged(expected, updated LiveState) {
	lockCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	unlock, err := AcquireSwitchLock(lockCtx, m.Paths.AccountsDir())
	if err != nil {
		return
	}
	defer unlock()
	m.applyRefreshedLiveLocked(expected, updated)
}

func (m *Manager) applyRefreshedLiveLocked(expected, updated LiveState) {
	if !m.canRefreshQuotaOAuth() {
		return
	}
	live, err := m.CaptureLiveStateWithErrors()
	if err != nil || live.Keyring != expected.Keyring || live.UnifiedKeyring != expected.UnifiedKeyring ||
		!maps.Equal(live.Files, expected.Files) ||
		!maps.EqualFunc(live.DBs, expected.DBs, maps.Equal[map[string]string]) || m.isAppRunning() {
		return
	}
	log := config.DefaultLogger()
	if err := m.applyRefreshedTokensOnly(updated); err != nil {
		log.Log("WARN", "accounts", "local credential update incomplete after quota refresh")
		return
	}
	log.Log("INFO", "accounts", "quota refresh stored credentials while Antigravity was closed")
}

func sameQuotaAccount(before, latest *Profile) bool {
	if before.Email != "" && latest.Email != "" {
		return NormalizeEmail(before.Email) == NormalizeEmail(latest.Email)
	}
	return (before.Fingerprint != "" && before.Fingerprint == latest.Fingerprint) ||
		reflect.DeepEqual(before.State, latest.State)
}

func (m *Manager) mergeAndSaveQuotaLocked(ctx context.Context, before *Profile, snap *QuotaSnapshot, updatedState, expectedLive *LiveState) error {
	reqCtxErr := error(nil)
	if ctx != nil {
		reqCtxErr = ctx.Err()
	}
	lockCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	unlock, err := AcquireSwitchLock(lockCtx, m.Paths.AccountsDir())
	if err != nil {
		return err
	}
	defer unlock()
	latest, err := m.loadProfile(before.Name)
	if err != nil {
		return err // Profile was deleted concurrently; do not resurrect it.
	}
	if updatedState != nil && expectedLive != nil {
		m.applyRefreshedLiveLocked(*expectedLive, *updatedState)
	}
	if !sameQuotaAccount(before, latest) {
		return nil
	}
	transientErr := reqCtxErr != nil || (snap != nil && snap.Error != "" && !snap.ReauthReq)
	hasValidCached := latest.Quota != nil && len(latest.Quota.Groups) > 0
	if !transientErr || !hasValidCached {
		latest.Quota = snap
	} else if snap != nil && snap.Error != "" {
		cached := *latest.Quota
		cached.RefreshError = snap.Error
		latest.Quota = &cached
	}
	if updatedState != nil && reflect.DeepEqual(before.State, latest.State) && !losesDesktopLogin(latest.State, *updatedState) {
		latest.State = *updatedState
		latest.Fingerprint = stateFingerprint(latest.State)
	}
	return m.saveProfile(latest)
}

// captureQuotaSession ties the active profile to the same snapshot used for quota requests.
func (m *Manager) captureQuotaSession(ctx context.Context) (LiveState, ActiveStatus, *Profile, error) {
	unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
	if err != nil {
		return LiveState{}, ActiveStatus{}, nil, err
	}
	defer unlock()
	return m.captureSessionLocked()
}

func (m *Manager) captureSessionLocked() (LiveState, ActiveStatus, *Profile, error) {
	if m.HasPendingAdd() || m.hasPendingSwitchRollback() {
		return LiveState{}, ActiveStatus{}, nil, fmt.Errorf("account change in progress")
	}
	st, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return LiveState{}, ActiveStatus{}, nil, fmt.Errorf("capture live session: %w", err)
	}
	identities, email, fp, source := inspectLiveState(st)
	if err := checkSessionEmails(identities, email); err != nil {
		return LiveState{}, ActiveStatus{}, nil, err
	}
	profiles, err := m.loadAllProfiles()
	if err != nil {
		return LiveState{}, ActiveStatus{}, nil, err
	}
	if err := checkKnownTokenOwners(identities, email, profiles); err != nil {
		return LiveState{}, ActiveStatus{}, nil, err
	}
	status, prof := matchActiveProfile(email, fp, source, profiles)
	return st, status, prof, nil
}

// The running app owns OAuth refresh for the active session. Quota probes can use
// a valid access token without competing with the app for the same refresh grant.
func (m *Manager) canRefreshQuotaOAuth() bool {
	return m.App != nil && !m.isAppRunning() && !m.HasPendingAdd() && !m.hasPendingSwitchRollback()
}

// fetchSavedQuota keeps ordinary Cloud requests outside the switch lock.
// An inactive profile can become active while those requests are in flight.
func (m *Manager) fetchSavedQuota(ctx context.Context, client *QuotaClient, p *Profile, state *LiveState, inactive bool) (*QuotaSnapshot, bool) {
	if !inactive {
		return client.fetchQuotaForState(ctx, state, m.canRefreshQuotaOAuth)
	}
	return client.fetchQuotaWithRefresh(ctx, state, true, func() (string, string, bool, error) {
		unlock, err := AcquireSwitchLock(ctx, m.Paths.AccountsDir())
		if err != nil {
			return "", "", false, err
		}
		defer unlock()
		live, status, active, err := m.captureSessionLocked()
		if err != nil || (active != nil && (active.Name == p.Name || sameQuotaAccount(p, active))) {
			return "", "", false, errQuotaRefreshDeferred
		}
		// A temporary gap in desktop credentials is not evidence that the
		// running app has released the saved profile's OAuth grant.
		if m.App == nil || (m.isAppRunning() && (!hasDesktopLogin(live) || (active == nil && status.Email == ""))) {
			return "", "", false, errQuotaRefreshDeferred
		}
		latest, err := m.loadProfile(p.Name)
		if err != nil || !sameQuotaAccount(p, latest) || !reflect.DeepEqual(p.State, latest.State) {
			return "", "", false, errQuotaRefreshDeferred
		}
		access, method, updated, err := client.ensureAccessToken(ctx, state, true, nil)
		if err != nil || !updated {
			return access, method, false, err
		}
		// Persist rotated credentials before a switch can read the target.
		latest.State = *state
		latest.Fingerprint = stateFingerprint(*state)
		if err := m.saveProfile(latest); err != nil {
			return "", "", false, err
		}
		// Only quota remains to be merged by the caller.
		return access, method, false, nil
	})
}

// RefreshAccountQuota fetches live remaining quota for a saved profile (or the active session if name is empty).
func (m *Manager) RefreshAccountQuota(ctx context.Context, client *QuotaClient, name string) (*QuotaSnapshot, error) {
	m.quotaRefreshMu.Lock()
	defer m.quotaRefreshMu.Unlock()

	if client == nil {
		client = NewQuotaClient(nil)
	}
	if name == "" {
		st, _, prof, err := m.captureQuotaSession(ctx)
		if err != nil {
			return nil, err
		}
		original := st
		snap, updated := client.fetchQuotaForState(ctx, &st, m.canRefreshQuotaOAuth)
		var updatedState, expectedLive *LiveState
		if updated {
			updatedState = &st
			expectedLive = &original
		}
		if prof != nil {
			_ = m.mergeAndSaveQuotaLocked(ctx, prof, snap, updatedState, expectedLive)
		} else if updated {
			m.applyRefreshedLiveIfUnchanged(original, st)
		}
		return snap, nil
	}
	if err := ValidateProfileName(name); err != nil {
		return nil, err
	}
	prof, err := m.loadProfile(name)
	if err != nil {
		return nil, fmt.Errorf("load profile %q: %w", name, err)
	}
	stCopy := prof.State
	var liveCaptured *LiveState
	inactive := false
	if live, _, activeProfile, aErr := m.captureQuotaSession(ctx); aErr == nil {
		if activeProfile != nil && (activeProfile.Name == name || sameQuotaAccount(prof, activeProfile)) {
			if activeProfile.Name == name && sameQuotaAccount(prof, activeProfile) {
				stCopy = live
				liveCaptured = &live
			}
		} else {
			inactive = true
		}
	}
	snap, updated := m.fetchSavedQuota(ctx, client, prof, &stCopy, inactive)
	var updatedState, expectedLive *LiveState
	if updated {
		updatedState = &stCopy
		expectedLive = liveCaptured
	} else if liveCaptured != nil && snap != nil && snap.Error == "" {
		updatedState = liveCaptured
	}
	if err := m.mergeAndSaveQuotaLocked(ctx, prof, snap, updatedState, expectedLive); err != nil {
		if os.IsNotExist(err) {
			return snap, nil
		}
		return snap, err
	}
	return snap, nil
}

// RefreshAllQuotas fetches live remaining quota for all saved profiles (and active session if unsaved).
func (m *Manager) RefreshAllQuotas(ctx context.Context, client *QuotaClient) (ActiveStatus, []AccountSummary, error) {
	return m.RefreshStaleQuotas(ctx, client, 0)
}

// RefreshStaleQuotas refreshes quota only for profiles whose cached quota is missing or older than maxAge.
// If maxAge <= 0, all profiles are refreshed.
func (m *Manager) RefreshStaleQuotas(ctx context.Context, client *QuotaClient, maxAge time.Duration) (ActiveStatus, []AccountSummary, error) {
	m.quotaRefreshMu.Lock()
	defer m.quotaRefreshMu.Unlock()

	if client == nil {
		client = NewQuotaClient(nil)
	}
	profiles, err := m.loadAllProfiles()
	if err != nil {
		return ActiveStatus{}, nil, err
	}

	livePre, _, activeProfile, liveErr := m.captureQuotaSession(ctx)

	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup

	for _, prof := range profiles {
		if maxAge > 0 && !isQuotaStale(prof.Quota, maxAge) {
			continue
		}
		wg.Add(1)
		go func(p *Profile) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			stCopy := p.State
			isActiveSession := liveErr != nil || (activeProfile != nil && (activeProfile.Name == p.Name || sameQuotaAccount(p, activeProfile)))
			usedLive := liveErr == nil && activeProfile != nil && activeProfile.Name == p.Name && sameQuotaAccount(p, activeProfile)
			if usedLive {
				stCopy = livePre
			}
			snap, updated := m.fetchSavedQuota(ctx, client, p, &stCopy, !isActiveSession)
			var updatedState, expectedLive *LiveState
			if updated {
				updatedState = &stCopy
				if usedLive {
					expectedLive = &livePre
				}
			} else if usedLive && snap != nil && snap.Error == "" {
				updatedState = &stCopy
			}
			_ = m.mergeAndSaveQuotaLocked(ctx, p, snap, updatedState, expectedLive)
		}(prof)
	}
	wg.Wait()

	active, summaries, err := m.ListAccounts()
	if err != nil {
		return active, summaries, err
	}
	if active.SignedIn && active.ProfileName == "" {
		if st, quotaActive, _, cErr := m.captureQuotaSession(ctx); cErr == nil && quotaActive.Fingerprint == active.Fingerprint {
			original := st
			snap, updated := client.fetchQuotaForState(ctx, &st, m.canRefreshQuotaOAuth)
			if updated {
				m.applyRefreshedLiveIfUnchanged(original, st)
			}
			active.Quota = snap
		}
	}
	return active, summaries, nil
}

func isQuotaStale(q *QuotaSnapshot, maxAge time.Duration) bool {
	if q == nil || q.ObservedAt == "" || q.Error != "" || q.RefreshError != "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, q.ObservedAt)
	if err != nil {
		return true
	}
	return time.Since(t) > maxAge
}

func stateFingerprint(st LiveState) string {
	_, _, fp, _ := inspectLiveState(st)
	return fp
}
