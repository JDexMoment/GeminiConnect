package accounts

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/testutil"
)

func TestMain(m *testing.M) { testutil.RunWithIsolatedAccounts(m) }

type memKeyring struct {
	mu                  sync.Mutex
	available           bool
	secret              string
	failWritesRemaining int
}

func (m *memKeyring) Kind() string    { return "mem-keyring" }
func (m *memKeyring) Available() bool { return m.available }
func (m *memKeyring) Read() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.secret, nil
}
func (m *memKeyring) Write(s string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failWritesRemaining > 0 {
		m.failWritesRemaining--
		return os.ErrPermission
	}
	m.secret = s
	return nil
}
func (m *memKeyring) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secret = ""
	return nil
}

type mockApp struct {
	mu           sync.Mutex
	running      bool
	failQuit     bool
	failRelaunch bool
	quits        int
	relaunches   int
}

func (a *mockApp) IsRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running
}
func (a *mockApp) Quit(time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.quits++
	if a.failQuit {
		return false
	}
	a.running = false
	return true
}
func (a *mockApp) Relaunch(bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failRelaunch {
		return os.ErrInvalid
	}
	a.running = true
	a.relaunches++
	return nil
}

func makeJWT(email string) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	pay := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"` + email + `"}`))
	return hdr + "." + pay + ".sig"
}

func makeCredJSON(email, refresh string) string {
	b, _ := json.Marshal(map[string]any{
		"refresh_token": refresh,
		"id_token":      makeJWT(email),
	})
	return string(b)
}

func setupTestEnv(t *testing.T, kr KeyringStore) (*Manager, string, string) {
	t.Helper()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	paths, err := config.ResolvePaths(filepath.Join(base, "agy-proxy"))
	if err != nil {
		t.Fatal(err)
	}

	var appDir string
	switch runtime.GOOS {
	case "darwin":
		appDir = filepath.Join(home, "Library", "Application Support", "Antigravity")
	case "windows":
		appDir = filepath.Join(home, "AppData", "Roaming", "Antigravity")
	default:
		appDir = filepath.Join(home, ".config", "Antigravity")
	}
	dbPath := filepath.Join(appDir, "User", "globalStorage", "state.vscdb")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	appStoragePath := filepath.Join(appDir, "app_storage.json")
	if err := os.WriteFile(appStoragePath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr, err := NewManager(paths, NewStoreLocator(home), kr, &mockApp{running: true})
	if err != nil {
		t.Fatal(err)
	}
	return mgr, dbPath, appStoragePath
}

func seedLiveCreds(t *testing.T, mgr *Manager, dbPath, appStoragePath, email, refresh string) {
	t.Helper()
	cred := makeCredJSON(email, refresh)
	gk := GoKeyringPrefix + base64.StdEncoding.EncodeToString([]byte(cred))
	st := LiveState{
		Keyring: gk,
		Files: map[string]string{
			"cliToken":        cred,
			"standaloneToken": cred,
			"oauthCreds":      cred,
		},
		DBs: map[string]map[string]string{
			dbPath: {
				"antigravityUnifiedStateSync.oauthToken": cred,
				"google.google-antigravity":              cred,
			},
		},
		AppStorage: map[string]map[string]any{
			appStoragePath: {
				"agy.onboarding.lastLoginUsername": email,
			},
		},
	}
	if err := mgr.ApplyLiveState(st, true); err != nil {
		t.Fatal(err)
	}
}

func TestTokenExtractionAndGoKeyringPrefix(t *testing.T) {
	cred := makeCredJSON("Alice@Example.com", "rt-123")
	encoded := GoKeyringPrefix + base64.StdEncoding.EncodeToString([]byte(cred))

	if got := ExtractEmail(encoded); got != "alice@example.com" {
		t.Fatalf("ExtractEmail = %q, want alice@example.com", got)
	}
	fp1 := TokenFingerprint(cred)
	fp2 := TokenFingerprint(encoded)
	if fp1 == "" || fp1 != fp2 {
		t.Fatalf("fingerprint mismatch: %q vs %q", fp1, fp2)
	}
	if !HasUsableToken(encoded) || HasUsableToken("{}") {
		t.Fatal("HasUsableToken returned unexpected result")
	}

	idTokenEmailPayload := GoKeyringPrefix + base64.StdEncoding.EncodeToString([]byte(`{"id_token_email":"carol@example.com","token":{"refresh_token":"rt-carol"}}`))
	if got := ExtractEmail(idTokenEmailPayload); got != "carol@example.com" {
		t.Fatalf("ExtractEmail(id_token_email) = %q, want carol@example.com", got)
	}
}

func TestNormalizeKeyringSecret(t *testing.T) {
	plain := `{"token":{"access_token":"at","refresh_token":"rt"}}`
	once := GoKeyringPrefix + base64.StdEncoding.EncodeToString([]byte(plain))
	twice := GoKeyringPrefix + base64.StdEncoding.EncodeToString([]byte(once))

	if got := normalizeKeyringSecret(plain); got != plain {
		t.Fatalf("plain changed: %q", got)
	}
	if got := normalizeKeyringSecret(once); got != plain {
		t.Fatalf("once = %q, want %q", got, plain)
	}
	if got := normalizeKeyringSecret(twice); got != plain {
		t.Fatalf("twice = %q, want %q", got, plain)
	}
}

func TestSaveSwitchRollbackAndClear(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "alice@example.com", "rt-alice")
	if _, err := mgr.SaveCurrentAccount(ctx, "alice"); err != nil {
		t.Fatal(err)
	}

	seedLiveCreds(t, mgr, dbPath, appPath, "bob@example.com", "rt-bob")
	if _, err := mgr.SaveCurrentAccount(ctx, "bob"); err != nil {
		t.Fatal(err)
	}

	// Switch to alice -> succeeds and removes .rollback.json
	res, err := mgr.SwitchAccount(ctx, "alice", true, false)
	if err != nil {
		t.Fatalf("SwitchAccount(alice) error: %v", err)
	}
	if res.SwitchedTo != "alice" || !res.Restarted || res.RolledBack {
		t.Fatalf("unexpected SwitchResult: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(mgr.Paths.AccountsDir(), rollbackFileName)); !os.IsNotExist(err) {
		t.Fatal("expected .rollback.json to be deleted after successful switch")
	}

	// Simulate failure during switch to bob with restart=true -> must roll back to alice AND relaunch app
	app := mgr.App.(*mockApp)
	app.running = true
	relaunchesBefore := app.relaunches
	kr.failWritesRemaining = 1
	resFail, err := mgr.SwitchAccount(ctx, "bob", true, false)
	if err == nil {
		t.Fatal("expected error when keyring write fails")
	}
	if resFail == nil || !resFail.RolledBack {
		t.Fatalf("expected rollback on failure, got %+v", resFail)
	}
	if app.relaunches != relaunchesBefore+1 || !app.running {
		t.Fatalf("expected app to relaunch on rollback, relaunches=%d running=%v", app.relaunches, app.running)
	}
	active, err := mgr.GetActiveStatus()
	if err != nil || active.Email != "alice@example.com" {
		t.Fatalf("expected rollback to restore alice, got %+v (err=%v)", active, err)
	}

	// Simulate Quit failure -> must abort switch without overwriting stores
	app.failQuit = true
	_, err = mgr.SwitchAccount(ctx, "bob", true, false)
	if err == nil {
		t.Fatal("expected error when Quit fails")
	}
	app.failQuit = false
	if active, _ := mgr.GetActiveStatus(); active.Email != "alice@example.com" {
		t.Fatalf("expected alice to remain active when Quit fails, got %+v", active)
	}

	// ClearActiveSession must clear all 5 DBAuthKeys including google.google-antigravity
	if err := mgr.ClearActiveSession(); err != nil {
		t.Fatal(err)
	}
	dbMap, err := ReadDBAuth(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(dbMap) != 0 {
		t.Fatalf("expected all DBAuthKeys cleared, got %v", dbMap)
	}
}

func TestAddAccountWizardCancelAndFinish(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "alice@example.com", "rt-alice")

	// Begin -> re-entering BeginAddAccount while pending must preserve original rollback
	app := mgr.App.(*mockApp)
	app.running = true
	app.failQuit = true
	if err := mgr.BeginAddAccount(ctx, false); err == nil {
		t.Fatal("expected BeginAddAccount error when Quit fails")
	}
	if st, _ := mgr.GetActiveStatus(); !st.SignedIn || st.Email != "alice@example.com" {
		t.Fatalf("expected alice to remain active when Quit fails, got %+v", st)
	}
	app.failQuit = false

	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	// Second BeginAddAccount while session is cleared must NOT wipe .pending_add_rollback.json
	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	if st, _ := mgr.GetActiveStatus(); st.SignedIn {
		t.Fatal("expected signed out after BeginAddAccount")
	}
	app.running = true
	app.failQuit = true
	if err := mgr.CancelAddAccount(ctx, false, true); err == nil {
		t.Fatal("expected CancelAddAccount error when Quit fails")
	}
	app.failQuit = false
	if err := mgr.CancelAddAccount(ctx, false, true); err != nil {
		t.Fatal(err)
	}
	if st, _ := mgr.GetActiveStatus(); !st.SignedIn || st.Email != "alice@example.com" {
		t.Fatalf("expected alice restored after CancelAddAccount, got %+v", st)
	}

	// Begin -> sign in as carol -> Finish saves carol
	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	seedLiveCreds(t, mgr, dbPath, appPath, "carol@example.com", "rt-carol")
	prof, err := mgr.FinishAddAccount(ctx, "carol")
	if err != nil || prof.Email != "carol@example.com" {
		t.Fatalf("FinishAddAccount failed: %+v, err=%v", prof, err)
	}
}

func TestDoctorAndHeadlessAndLockContention(t *testing.T) {
	// Headless (keyring unavailable)
	kr := &memKeyring{available: false}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "headless@example.com", "rt-headless")
	if _, err := mgr.SaveCurrentAccount(ctx, "headless"); err != nil {
		t.Fatalf("headless SaveCurrentAccount error: %v", err)
	}
	if _, list, err := mgr.ListAccounts(); err != nil || len(list) != 1 {
		t.Fatalf("headless ListAccounts = %v, err=%v", list, err)
	}

	// Doctor conflict detection: write conflicting email to oauthCreds
	paths := mgr.Locator.TokenFilePaths()
	if err := os.WriteFile(paths["oauthCreds"], []byte(makeCredJSON("other@example.com", "rt-other")), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := mgr.DoctorAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Healthy || len(rep.Conflicts) == 0 {
		t.Fatalf("expected DoctorAccounts to report conflict, got %+v", rep)
	}

	// OS lock contention
	unlock, err := AcquireSwitchLock(ctx, mgr.Paths.AccountsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	shortCtx, cancel := context.WithTimeout(ctx, 120*time.Millisecond)
	defer cancel()
	if u2, err := AcquireSwitchLock(shortCtx, mgr.Paths.AccountsDir()); err == nil {
		u2()
		t.Fatal("expected second AcquireSwitchLock to fail while lock is held")
	}
}

func TestDPAPIOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI test only runs on Windows")
	}
	if enc, err := ProtectSecret(""); err != nil || enc != "" {
		t.Fatalf("ProtectSecret(\"\") = (%q, %v)", enc, err)
	}
	if dec, err := UnprotectSecret("dpapi-b64:"); err != nil || dec != "" {
		t.Fatalf("UnprotectSecret(\"dpapi-b64:\") = (%q, %v)", dec, err)
	}
	for i := 0; i < 50; i++ {
		secret := "refresh-token-secret-value"
		enc, err := ProtectSecret(secret)
		if err != nil {
			t.Fatalf("ProtectSecret iter %d: %v", i, err)
		}
		if !strings.HasPrefix(enc, dpapiPrefix) {
			t.Fatalf("expected dpapi-b64: prefix, got %q", enc)
		}
		dec, err := UnprotectSecret(enc)
		if err != nil {
			t.Fatalf("UnprotectSecret iter %d: %v", i, err)
		}
		if dec != secret {
			t.Fatalf("round-trip mismatch: %q", dec)
		}
	}

	// Verify saved profile on disk uses dpapi-b64: and contains no plaintext refresh token.
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	seedLiveCreds(t, mgr, dbPath, appPath, "win@example.com", "super-secret-rt-999")
	if _, err := mgr.SaveCurrentAccount(context.Background(), "win"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(mgr.Paths.AccountsDir(), "win.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), dpapiPrefix) || strings.Contains(string(raw), "super-secret-rt-999") {
		t.Fatalf("expected encrypted dpapi-b64: tokens on disk, got:\n%s", string(raw))
	}
}

func TestV1FlatProfileCompatibility(t *testing.T) {
	v1JSON := `{"schema_version":1,"name":"legacy","email":"v1@example.com","fingerprint":"fp1","saved_at":1700000000,"keyring":"kr-val","files":{"oauthCreds":"{}"},"dbs":{},"app_storage":{}}`
	var p Profile
	if err := json.Unmarshal([]byte(v1JSON), &p); err != nil {
		t.Fatalf("Unmarshal v1 flat profile error: %v", err)
	}
	if p.Email != "v1@example.com" || p.State.Keyring != "kr-val" || p.State.Files["oauthCreds"] != "{}" {
		t.Fatalf("unexpected v1 profile decoded: %+v", p)
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"state"`) || !strings.Contains(string(out), `"keyring":"kr-val"`) {
		t.Fatalf("expected v1 flat JSON output, got: %s", out)
	}
}

func TestBeginAddAutoSavesPreviousAndChecksAccess(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "prev@example.com", "rt-prev-1")

	if access := mgr.CheckStoreAccess(); !access.Accessible {
		t.Fatalf("expected CheckStoreAccess accessible, got %+v", access)
	}

	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatalf("BeginAddAccount error: %v", err)
	}

	// Previous unsaved account must now be persisted in saved accounts.
	_, list, err := mgr.ListAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Email != "prev@example.com" {
		t.Fatalf("expected prev@example.com auto-saved before clear, got %+v", list)
	}

	// Simulate failed add (user did not sign in before clicking Finish).
	if _, err := mgr.FinishAddAccount(ctx, "failed-new"); err == nil {
		t.Fatal("expected FinishAddAccount to fail with no signed-in session")
	}

	// Previous account must still remain in saved accounts.
	_, listAfterFail, err := mgr.ListAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(listAfterFail) != 1 || listAfterFail[0].Email != "prev@example.com" {
		t.Fatalf("expected prev@example.com preserved after failed add, got %+v", listAfterFail)
	}

	// Read-only Antigravity state.vscdb must be reported by CheckStoreAccess.
	if os.Geteuid() != 0 {
		if err := os.Chmod(dbPath, 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dbPath, 0o600) })

		access := mgr.CheckStoreAccess()
		if access.Accessible || len(access.Issues) == 0 {
			t.Fatalf("expected CheckStoreAccess to report read-only dbPath, got %+v", access)
		}
	}
}

func TestConcurrentQuotaRefreshAndDelete_Race(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "race@example.com", "rt-race")
	if _, err := mgr.SaveCurrentAccount(ctx, "raceacct"); err != nil {
		t.Fatal(err)
	}

	qc := NewQuotaClient(nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = mgr.RefreshAllQuotas(ctx, qc)
	}()
	if err := mgr.DeleteAccount("raceacct"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	<-done

	// Deleted account must not be resurrected by concurrent quota refresh.
	_, list, err := mgr.ListAccounts()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.Name == "raceacct" {
			t.Fatalf("deleted account raceacct was resurrected: %+v", list)
		}
	}
}

func TestBeginAddAccountRollbackOnRelaunchError(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	app := mgr.App.(*mockApp)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "keep@example.com", "rt-keep")
	app.failRelaunch = true
	if err := mgr.BeginAddAccount(ctx, false); err == nil {
		t.Fatal("expected BeginAddAccount to fail when Relaunch fails")
	}
	if mgr.HasPendingAdd() {
		t.Fatal("expected .pending_add_rollback.json to be removed after Relaunch failure")
	}
	st, err := mgr.GetActiveStatus()
	if err != nil || !st.SignedIn || st.Email != "keep@example.com" {
		t.Fatalf("expected keep@example.com restored after Relaunch failure, got %+v (err=%v)", st, err)
	}
}

func TestAutoSaveDoesNotWipeTokensOnSignOut(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "signout@example.com", "rt-valid-token")
	if _, err := mgr.SaveCurrentAccount(ctx, "signout"); err != nil {
		t.Fatal(err)
	}

	// Simulate user signing out inside Antigravity: tokens cleared, but app_storage.json still has email.
	_ = kr.Delete()
	for _, p := range mgr.Locator.TokenFilePaths() {
		_ = os.Remove(p)
	}
	_ = WriteDBAuth(dbPath, nil, true)
	_ = WriteAppStorageKeys(appPath, map[string]any{"agy.onboarding.lastLoginUsername": "signout@example.com"}, true)

	action, _, err := mgr.AutoSaveActiveAccount(ctx)
	if err != nil {
		t.Fatalf("AutoSaveActiveAccount: %v", err)
	}
	if action != "none" {
		t.Fatalf("action = %q, want none when token fingerprint is empty", action)
	}
	prof, err := mgr.loadProfile("signout")
	if err != nil || prof.Fingerprint == "" || prof.State.Keyring == "" {
		t.Fatalf("expected saved profile tokens preserved, got prof=%+v err=%v", prof, err)
	}
}

func TestRefreshStaleQuotasPreservesCachedOnTimeout(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "cached@example.com", "rt-cached")
	prof, err := mgr.SaveCurrentAccount(ctx, "cached")
	if err != nil {
		t.Fatal(err)
	}
	prof.Quota = &QuotaSnapshot{
		ObservedAt: time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339),
		Groups:     []QuotaGroup{{ID: "gemini", Name: "Gemini"}},
	}
	if err := mgr.saveProfile(prof); err != nil {
		t.Fatal(err)
	}

	expiredCtx, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel()
	_, _, _ = mgr.RefreshStaleQuotas(expiredCtx, NewQuotaClient(nil), time.Minute)

	after, err := mgr.loadProfile("cached")
	if err != nil {
		t.Fatal(err)
	}
	if after.Quota == nil || len(after.Quota.Groups) != 1 || after.Quota.Groups[0].ID != "gemini" {
		t.Fatalf("expected cached quota preserved on timeout, got %+v", after.Quota)
	}
}

func TestSaveCurrentAccount_CaseInsensitiveCollision(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "a@example.com", "rt-a")
	if _, err := mgr.SaveCurrentAccount(ctx, "Main"); err != nil {
		t.Fatal(err)
	}
	seedLiveCreds(t, mgr, dbPath, appPath, "b@example.com", "rt-b")
	if _, err := mgr.SaveCurrentAccount(ctx, "main"); err == nil {
		t.Fatal("expected case-insensitive collision error saving 'main' when 'Main' exists")
	}
}

func TestHasUsableToken_LoggedOutPayloads(t *testing.T) {
	for _, raw := range []string{"", "false", `""`, `{}`, `[]`, `null`, `{"signedIn":false}`} {
		if HasUsableToken(raw) {
			t.Fatalf("HasUsableToken(%q) = true, want false", raw)
		}
	}
	inner := `{"refresh_token":"rt-double","email":"double@example.com"}`
	doubleEncoded, _ := json.Marshal(inner)
	if !HasUsableToken(string(doubleEncoded)) {
		t.Fatalf("expected double-encoded JSON token to be usable: %s", doubleEncoded)
	}
	if got := ExtractEmail(string(doubleEncoded)); got != "double@example.com" {
		t.Fatalf("ExtractEmail(doubleEncoded) = %q, want double@example.com", got)
	}
}

func TestSwitchAccount_PreservesUnsavedSessionAndDoesNotRelaunchWhenStopped(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	app := &mockApp{running: false}
	mgr.App = app
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "b@example.com", "rt-b")
	if _, err := mgr.SaveCurrentAccount(ctx, "acct-b"); err != nil {
		t.Fatal(err)
	}

	// Now sign in as unsaved account A while Antigravity is stopped.
	seedLiveCreds(t, mgr, dbPath, appPath, "a@example.com", "rt-a")
	res, err := mgr.SwitchAccount(ctx, "acct-b", true, true)
	if err != nil {
		t.Fatalf("SwitchAccount: %v", err)
	}
	if res.Restarted || app.relaunches != 0 {
		t.Fatalf("expected no relaunch when Antigravity was stopped, got restarted=%v calls=%d", res.Restarted, app.relaunches)
	}

	// Unsaved A must have been auto-saved before switching to B.
	_, list, err := mgr.ListAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 saved accounts (acct-b and auto-saved A), got %d", len(list))
	}
	if _, err := os.Stat(filepath.Join(mgr.Paths.AccountsDir(), rollbackFileName)); !os.IsNotExist(err) {
		t.Fatalf("expected rollback file removed after switch, got err=%v", err)
	}
}

func TestSaveCurrentAccount_UnicodeAndSpaceTrimming(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "u1@example.com", "rt-u1")
	p1, err := mgr.SaveCurrentAccount(ctx, " work ")
	if err != nil {
		t.Fatalf("SaveCurrentAccount(' work '): %v", err)
	}
	if p1.Name != "work" {
		t.Fatalf("expected trimmed name 'work', got %q", p1.Name)
	}

	seedLiveCreds(t, mgr, dbPath, appPath, "u2@example.com", "rt-u2")
	p2, err := mgr.SaveCurrentAccount(ctx, "پروفایل-۱")
	if err != nil {
		t.Fatalf("SaveCurrentAccount(Persian): %v", err)
	}
	if p2.Name != "پروفایل-۱" {
		t.Fatalf("expected 'پروفایل-۱', got %q", p2.Name)
	}
}

func TestRefreshStaleQuotas_ConcurrentSafe(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	seedLiveCreds(t, mgr, dbPath, appPath, "c@example.com", "rt-c")
	if _, err := mgr.SaveCurrentAccount(ctx, "conc"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer srv.Close()
	qc := &QuotaClient{
		HTTP:         srv.Client(),
		OAuthURL:     srv.URL,
		CloudCodeURL: srv.URL + "/v1internal:",
		GCPCloudURL:  srv.URL + "/v1internal:",
	}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = mgr.RefreshStaleQuotas(ctx, qc, 0)
		}()
	}
	wg.Wait()
}

func TestProfilePath_RejectsTraversal(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, _, _ := setupTestEnv(t, kr)

	badNames := []string{"", ".", "..", "../evil", "a/b", `a\b`, ".hidden"}
	for _, name := range badNames {
		if _, err := mgr.profilePath(name); err == nil {
			t.Errorf("profilePath(%q) expected error, got nil", name)
		}
		if _, err := mgr.loadProfile(name); err == nil {
			t.Errorf("loadProfile(%q) expected error, got nil", name)
		}
		if err := mgr.saveProfile(&Profile{Name: name}); err == nil {
			t.Errorf("saveProfile(%q) expected error, got nil", name)
		}
		if err := mgr.DeleteAccount(name); err == nil {
			t.Errorf("DeleteAccount(%q) expected error, got nil", name)
		}
	}
}

func TestRefreshAccountQuota_DoesNotOverwriteSwitchedSession(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	mgr.App = &mockApp{running: false}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Seed acct-a with an expired access_token and client_id so refresh triggers OAuth HTTP call.
	credA, _ := json.Marshal(map[string]any{
		"access_token":  "expired-a",
		"refresh_token": "rt-a",
		"client_id":     "cid-test",
		"expiry":        time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
		"id_token":      makeJWT("a@example.com"),
	})
	gkA := GoKeyringPrefix + base64.StdEncoding.EncodeToString(credA)
	stA := LiveState{
		Keyring: gkA,
		Files: map[string]string{
			"cliToken":        string(credA),
			"standaloneToken": string(credA),
			"oauthCreds":      string(credA),
		},
		DBs: map[string]map[string]string{
			dbPath: {
				"antigravityUnifiedStateSync.oauthToken": string(credA),
				"google.google-antigravity":              string(credA),
			},
		},
		AppStorage: map[string]map[string]any{
			appPath: {"userEmail": "a@example.com"},
		},
	}
	if err := mgr.ApplyLiveState(stA, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "acct-a"); err != nil {
		t.Fatal(err)
	}

	seedLiveCreds(t, mgr, dbPath, appPath, "b@example.com", "rt-b")
	if _, err := mgr.SaveCurrentAccount(ctx, "acct-b"); err != nil {
		t.Fatal(err)
	}
	// Switch back to acct-a as starting active session.
	if _, err := mgr.SwitchAccount(ctx, "acct-a", false, false); err != nil {
		t.Fatal(err)
	}

	oauthEntered := make(chan struct{})
	releaseOAuth := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "oauth") || r.URL.Path == "/" {
			select {
			case <-oauthEntered:
			default:
				close(oauthEntered)
			}
			<-releaseOAuth
			_, _ = w.Write([]byte(`{"access_token":"fresh-a","expires_in":3600}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-a"}`))
			return
		}
		_, _ = w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"g5h","window":"5h","remainingFraction":0.9,"resetTime":"2099-01-01T00:00:00Z"}]}]}`))
	}))
	defer srv.Close()

	qc := &QuotaClient{
		HTTP:         srv.Client(),
		OAuthURL:     srv.URL + "/oauth",
		CloudCodeURL: srv.URL + "/v1internal:",
		GCPCloudURL:  srv.URL + "/v1internal:",
	}

	refreshDone := make(chan error, 1)
	go func() {
		_, err := mgr.RefreshAccountQuota(ctx, qc, "acct-a")
		refreshDone <- err
	}()

	<-oauthEntered
	if _, err := mgr.SwitchAccount(ctx, "acct-b", false, false); err != nil {
		close(releaseOAuth)
		t.Fatalf("SwitchAccount(acct-b) failed: %v", err)
	}
	close(releaseOAuth)
	if err := <-refreshDone; err != nil {
		t.Fatalf("RefreshAccountQuota(acct-a) error: %v", err)
	}

	active, err := mgr.GetActiveStatus()
	if err != nil {
		t.Fatal(err)
	}
	if active.ProfileName != "acct-b" || NormalizeEmail(active.Email) != "b@example.com" {
		t.Fatalf("expected active account acct-b to be preserved, got %+v", active)
	}
	krRaw, err := kr.Read()
	if err != nil || !strings.Contains(string(DecodeTokenPayload(krRaw)["refresh_token"].(string)), "rt-b") {
		t.Fatalf("keyring was overwritten during concurrent refresh: %q (err=%v)", krRaw, err)
	}
	dbVals, err := ReadDBAuth(dbPath)
	if err != nil || !strings.Contains(dbVals["antigravityUnifiedStateSync.oauthToken"], "rt-b") {
		t.Fatalf("DB auth was overwritten during concurrent refresh: %+v (err=%v)", dbVals, err)
	}
}

func TestDisambiguateName_CaseInsensitiveConflict(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "other@example.com", "rt-other")
	if _, err := mgr.SaveCurrentAccount(ctx, "Alice"); err != nil {
		t.Fatal(err)
	}

	seedLiveCreds(t, mgr, dbPath, appPath, "alice@example.com", "rt-alice")
	prof, err := mgr.SaveCurrentAccount(ctx, "")
	if err != nil {
		t.Fatalf("SaveCurrentAccount('') with case conflict failed: %v", err)
	}
	if prof.Name != "alice-2" {
		t.Fatalf("saved profile name = %q, want alice-2", prof.Name)
	}
}

func TestLogicalKeys_DualAntigravityInstallationsDoNotCollide(t *testing.T) {
	p1 := filepath.Join("/Users/tester/Library/Application Support/Antigravity/User/globalStorage/state.vscdb")
	p2 := filepath.Join("/Users/tester/Library/Application Support/Antigravity IDE/User/globalStorage/state.vscdb")
	k1 := logicalDBKey(p1)
	k2 := logicalDBKey(p2)
	if k1 == k2 {
		t.Fatalf("expected distinct logicalDBKeys, both returned %q", k1)
	}

	a1 := filepath.Join("/Users/tester/Library/Application Support/Antigravity/app_storage.json")
	a2 := filepath.Join("/Users/tester/Library/Application Support/Antigravity IDE/app_storage.json")
	ak1 := logicalAppStorageKey(a1)
	ak2 := logicalAppStorageKey(a2)
	if ak1 == ak2 {
		t.Fatalf("expected distinct logicalAppStorageKeys, both returned %q", ak1)
	}

	// Backward compatibility with legacy unscoped keys
	legacyDBMap := map[string]map[string]string{
		"globalStorage/state.vscdb": {"k": "legacy"},
	}
	if got := lookupMapCaseOrLogical(legacyDBMap, p1, k1); got["k"] != "legacy" {
		t.Fatalf("expected legacy DB fallback, got %+v", got)
	}
	scopedDBMap := map[string]map[string]string{
		k1: {"k": "v1"},
		k2: {"k": "v2"},
	}
	if got := lookupMapCaseOrLogical(scopedDBMap, p2, k2); got["k"] != "v2" {
		t.Fatalf("expected scoped DB match v2, got %+v", got)
	}
}

type orderedQuitApp struct {
	mockApp
	onQuit func()
}

func (a *orderedQuitApp) Quit(d time.Duration) bool {
	if a.onQuit != nil {
		a.onQuit()
	}
	return a.mockApp.Quit(d)
}

func TestStoresAndBeginAddOrdering(t *testing.T) {
	// 1. ReadDBAuth on SQLite DB without ItemTable returns empty map, nil error.
	emptyDB := filepath.Join(t.TempDir(), "empty.vscdb")
	db, err := openSQLite(emptyDB, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE unrelated (id INT)"); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	kvs, err := ReadDBAuth(emptyDB)
	if err != nil || len(kvs) != 0 {
		t.Fatalf("ReadDBAuth without ItemTable = (%+v, %v), want (empty, nil)", kvs, err)
	}

	// 2. WriteAppStorageKeys on corrupt JSON returns error and preserves file.
	corruptPath := filepath.Join(t.TempDir(), "app_storage.json")
	orig := []byte(`{"theme":"dark", broken`)
	if err := os.WriteFile(corruptPath, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAppStorageKeys(corruptPath, map[string]any{"userEmail": "x@example.com"}, false); err == nil {
		t.Fatal("expected WriteAppStorageKeys to fail on corrupt JSON")
	}
	after, _ := os.ReadFile(corruptPath)
	if string(after) != string(orig) {
		t.Fatalf("corrupt app_storage.json was modified: %q", string(after))
	}

	// 3. BeginAddAccount quits app BEFORE capturing live state.
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	seedLiveCreds(t, mgr, dbPath, appPath, "pre@example.com", "rt-pre")
	app := &orderedQuitApp{
		mockApp: mockApp{running: true},
		onQuit: func() {
			// Simulate IDE flushing latest token on quit before snapshot is captured.
			seedLiveCreds(t, mgr, dbPath, appPath, "flushed@example.com", "rt-flushed")
		},
	}
	mgr.App = app
	if err := mgr.BeginAddAccount(context.Background(), false); err != nil {
		t.Fatalf("BeginAddAccount failed: %v", err)
	}
	if err := mgr.CancelAddAccount(context.Background(), false, true); err != nil {
		t.Fatalf("CancelAddAccount failed: %v", err)
	}
	active, err := mgr.GetActiveStatus()
	if err != nil || NormalizeEmail(active.Email) != "flushed@example.com" {
		t.Fatalf("expected flushed session captured after Quit, got %+v (err=%v)", active, err)
	}
}

func TestSwitchAccount_ClearsCachedModelStatusAndMultiTokenNoEmail(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	ctx := context.Background()

	// Seed profile with cached userStatus & modelCredits (which can hold stale model keys like MODEL_PLACEHOLDER_M526)
	seedLiveCreds(t, mgr, dbPath, appPath, "cached-models@example.com", "rt-models")
	if err := WriteDBAuth(dbPath, map[string]string{
		"antigravityUnifiedStateSync.userStatus":   `{"models":["MODEL_PLACEHOLDER_M526"]}`,
		"antigravityUnifiedStateSync.modelCredits": `{"credits":100}`,
	}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "with-models"); err != nil {
		t.Fatal(err)
	}

	// Also seed a profile with NO email and two distinct tokens (CLI vs Keyring)
	noEmailProf := &Profile{
		SchemaVersion: SchemaVersion,
		Name:          "no-email-multi",
		Email:         "",
		Fingerprint:   sha256Hex("rt-desk"),
		SavedAt:       time.Now().UTC().Format(time.RFC3339),
		State: LiveState{
			Keyring: GoKeyringPrefix + base64.StdEncoding.EncodeToString([]byte(`{"refresh_token":"rt-desk"}`)),
			Files: map[string]string{
				"cliToken": `{"refresh_token":"rt-cli"}`,
			},
			DBs: map[string]map[string]string{
				logicalDBKey(dbPath): {
					"antigravityUnifiedStateSync.oauthToken": `{"refresh_token":"rt-desk"}`,
				},
			},
		},
	}
	if err := mgr.saveProfile(noEmailProf); err != nil {
		t.Fatal(err)
	}

	// Switch to no-email-multi -> must NOT falsely rollback on multi-fingerprint without email
	if res, err := mgr.SwitchAccount(ctx, "no-email-multi", true, false); err != nil || res.RolledBack {
		t.Fatalf("expected no-email multi-token switch to succeed, got res=%+v err=%v", res, err)
	}

	// Remove app_storage.json to simulate missing app_storage on disk, then switch to with-models
	if err := os.Remove(appPath); err != nil {
		t.Fatal(err)
	}
	res, err := mgr.SwitchAccount(ctx, "with-models", true, false)
	if err != nil || res.RolledBack {
		t.Fatalf("expected switch with missing app_storage.json to succeed, got res=%+v err=%v", res, err)
	}

	dbVals, err := ReadDBAuth(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, hasUserStatus := dbVals["antigravityUnifiedStateSync.userStatus"]; hasUserStatus {
		t.Fatalf("expected antigravityUnifiedStateSync.userStatus to be cleared on switch, got %+v", dbVals)
	}
	if _, hasModelCredits := dbVals["antigravityUnifiedStateSync.modelCredits"]; hasModelCredits {
		t.Fatalf("expected antigravityUnifiedStateSync.modelCredits to be cleared on switch, got %+v", dbVals)
	}
	if dbVals["antigravityUnifiedStateSync.oauthToken"] == "" {
		t.Fatalf("expected oauthToken to remain populated after switch, got %+v", dbVals)
	}
}

func TestRefreshAccountQuota_PreservesLiveFormatAndDefersRollbackWhileRunning(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, dbPath, appPath := setupTestEnv(t, kr)
	app := &mockApp{running: false}
	mgr.App = app
	ctx := context.Background()

	seedLiveCreds(t, mgr, dbPath, appPath, "live@example.com", "rt-live")
	// Store DB oauthToken as double-encoded JSON string and add userStatus.
	expiredPlain := `{"access_token":"old-expired","refresh_token":"rt-live","client_id":"cid-1","email":"live@example.com","expiry":"2020-01-01T00:00:00Z"}`
	doubleEncoded, _ := json.Marshal(expiredPlain)
	if err := WriteDBAuth(dbPath, map[string]string{
		"antigravityUnifiedStateSync.oauthToken": string(doubleEncoded),
		"antigravityUnifiedStateSync.userStatus": `{"keep":"live"}`,
	}, false); err != nil {
		t.Fatal(err)
	}
	_ = kr.Write(expiredPlain)
	prof, err := mgr.SaveCurrentAccount(ctx, "liveacct")
	if err != nil {
		t.Fatal(err)
	}
	if prof.Email == "" {
		t.Fatal("expected saved profile email")
	}

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "refreshed-tok", "expires_in": 3600})
	}))
	defer oauthSrv.Close()
	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "loadCodeAssist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"cloudaicompanionProject": "proj-1"})
		case strings.HasSuffix(r.URL.Path, "retrieveUserQuotaSummary"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []any{map[string]any{
					"buckets": []any{map[string]any{"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.9, "resetTime": "2099-01-01T00:00:00Z"}},
				}},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"models": map[string]any{}})
		}
	}))
	defer cloudSrv.Close()

	qc := &QuotaClient{
		HTTP:         oauthSrv.Client(),
		OAuthURL:     oauthSrv.URL,
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
	}
	if _, err := mgr.RefreshAccountQuota(ctx, qc, "liveacct"); err != nil {
		t.Fatalf("RefreshAccountQuota: %v", err)
	}

	// Verify DB oauthToken retained double-encoded JSON wrapper and userStatus was untouched.
	dbVals, err := ReadDBAuth(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var unwrapped string
	if err := json.Unmarshal([]byte(dbVals["antigravityUnifiedStateSync.oauthToken"]), &unwrapped); err != nil {
		t.Fatalf("expected live DB oauthToken to remain double-encoded JSON string, got %q (err=%v)", dbVals["antigravityUnifiedStateSync.oauthToken"], err)
	}
	if dec := DecodeTokenPayload(dbVals["antigravityUnifiedStateSync.oauthToken"]); dec["access_token"] != "refreshed-tok" {
		t.Fatalf("expected refreshed access_token in live DB, got %+v", dec)
	}
	if dbVals["antigravityUnifiedStateSync.userStatus"] != `{"keep":"live"}` {
		t.Fatalf("expected userStatus untouched during quota refresh, got %q", dbVals["antigravityUnifiedStateSync.userStatus"])
	}

	// Verify NewManager defers pending rollback recovery while Antigravity is running.
	app.running = true
	liveKr, _ := kr.Read()
	rbPath := filepath.Join(mgr.Paths.AccountsDir(), rollbackFileName)
	otherState := LiveState{Keyring: `{"refresh_token":"rt-other","email":"other@example.com"}`}
	if err := mgr.writeEncryptedState(rbPath, otherState); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(mgr.Paths, mgr.Locator, kr, app); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rbPath); err != nil {
		t.Fatalf("expected rollback file preserved while Antigravity is running, stat err=%v", err)
	}
	liveKrAfter, _ := kr.Read()
	if liveKrAfter != liveKr {
		t.Fatalf("expected live keyring untouched by recoverPendingRollback while app running, got %q", liveKrAfter)
	}
}
