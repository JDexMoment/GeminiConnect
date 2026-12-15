package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestStatusManagerDoesNotRestorePendingSwitch(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, db, app := setupTestEnv(t, kr)
	seedLiveCreds(t, mgr, db, app, "current@example.com", "current")
	before := mgr.CaptureLiveState()
	path := mgr.switchRollbackPath()
	if err := mgr.writeEncryptedState(path, LiveState{Keyring: makeCredJSON("old@example.com", "old")}); err != nil {
		t.Fatal(err)
	}
	reader, err := NewManager(mgr.Paths, mgr.Locator, kr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, reader.CaptureLiveState()) || !reader.hasPendingSwitchRollback() {
		t.Fatal("opening a status-only manager changed the live session or consumed its rollback")
	}
}

func TestUnknownAppStateDefersActiveTokenRefresh(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, _, _ := setupTestEnv(t, kr)
	mgr.App = nil
	const original = `{"access_token":"expired","expiry":"2020-01-01T00:00:00Z","refresh_token":"active","client_id":"test"}`
	if err := kr.Write(original); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(context.Background(), "active"); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			calls.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"new","refresh_token":"rotated","expires_in":3600}`))
			return
		}
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	client := &QuotaClient{HTTP: srv.Client(), OAuthURL: srv.URL + "/oauth", CloudCodeURL: srv.URL + "/cloud:", GCPCloudURL: srv.URL + "/cloud:"}
	if _, _, err := mgr.RefreshAllQuotas(context.Background(), client); err != nil {
		t.Fatal(err)
	}
	if current, err := kr.Read(); err != nil || current != original || calls.Load() != 0 {
		t.Fatal("quota polling renewed a live token without knowing whether Antigravity was running")
	}
}

func TestSwitchRejectsIncompleteDesktopProfile(t *testing.T) {
	for _, missing := range []string{"", "{}", "invalid"} {
		t.Run("keyring="+missing, func(t *testing.T) {
			mgr, db, app := setupTestEnv(t, &memKeyring{available: true})
			seedLiveCreds(t, mgr, db, app, "current@example.com", "current")
			before := mgr.CaptureLiveState()
			cli := makeCredJSON("other@example.com", "other-cli")
			if err := mgr.saveProfile(&Profile{Name: "other", State: LiveState{
				Keyring: missing, Files: map[string]string{"cliToken": cli},
			}}); err != nil {
				t.Fatal(err)
			}
			if _, err := mgr.SwitchAccount(context.Background(), "other", true, false); err == nil {
				t.Error("switch accepted a CLI token as a replacement for the desktop sign-in")
			}
			if !reflect.DeepEqual(before, mgr.CaptureLiveState()) || mgr.App.(*mockApp).quits != 0 {
				t.Fatal("incomplete profile interrupted the desktop session")
			}
		})
	}
}

func TestAutomaticRecoveryRestartsWithoutRewritingCredentials(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, db, app := setupTestEnv(t, kr)
	ctx := context.Background()
	seedLiveCreds(t, mgr, db, app, "current@example.com", "current")
	if _, err := mgr.SaveCurrentAccount(ctx, "current"); err != nil {
		t.Fatal(err)
	}
	// A connection failure does not invalidate model state or sign-in credentials.
	if err := WriteDBAuth(db, map[string]string{"antigravityUnifiedStateSync.userStatus": `{"tier":"current"}`}, false); err != nil {
		t.Fatal(err)
	}
	before := mgr.CaptureLiveState()
	kr.failWritesRemaining = 1
	if err := mgr.ReapplyActiveAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	ctrl := mgr.App.(*mockApp)
	if ctrl.quits != 1 || ctrl.relaunches != 1 || !reflect.DeepEqual(before, mgr.CaptureLiveState()) {
		t.Fatal("recovery must restart the app without changing its state")
	}
}

func TestAutomaticRecoverySkipsConflictingSession(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, db, app := setupTestEnv(t, kr)
	ctx := context.Background()
	seedLiveCreds(t, mgr, db, app, "old@example.com", "old")
	if _, err := mgr.SaveCurrentAccount(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mgr.Locator.TokenFilePaths()["cliToken"], []byte(makeCredJSON("new@example.com", "new")), 0o600); err != nil {
		t.Fatal(err)
	}
	before := mgr.CaptureLiveState()
	if err := mgr.ReapplyActiveAccount(ctx, false); err == nil || mgr.App.(*mockApp).quits != 0 || !reflect.DeepEqual(before, mgr.CaptureLiveState()) {
		t.Fatal("recovery interrupted a conflicting sign-in")
	}
}

func TestAutoSavePreservesDesktopCredentialsDuringPartialSignOut(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, db, app := setupTestEnv(t, kr)
	ctx := context.Background()
	seedLiveCreds(t, mgr, db, app, "user@example.com", "desktop")
	saved, err := mgr.SaveCurrentAccount(ctx, "user")
	if err != nil {
		t.Fatal(err)
	}
	if err := kr.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := mgr.AutoSaveActiveAccount(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := mgr.loadProfile("user")
	if err != nil || !reflect.DeepEqual(saved.State, got.State) {
		t.Fatal("a partial live snapshot replaced the complete saved profile")
	}
}

func TestReopeningAddAccountPreservesNewSignIn(t *testing.T) {
	mgr, db, app := setupTestEnv(t, &memKeyring{available: true})
	ctx := context.Background()
	seedLiveCreds(t, mgr, db, app, "previous@example.com", "previous")
	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	seedLiveCreds(t, mgr, db, app, "new@example.com", "new")
	before := mgr.CaptureLiveState()
	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, mgr.CaptureLiveState()) || mgr.App.(*mockApp).quits != 1 {
		t.Error("reopening a pending sign-in cleared the new session")
	}
	if err := mgr.CancelAddAccount(ctx, false, true); err != nil {
		t.Fatal(err)
	}
	if active, err := mgr.GetActiveStatus(); err != nil || active.Email != "previous@example.com" {
		t.Fatal("cancel lost the original sign-in")
	}
}

func TestAutomaticRollbackDoesNotClearDesktopSignIn(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, db, app := setupTestEnv(t, kr)
	seedLiveCreds(t, mgr, db, app, "current@example.com", "current")
	before := mgr.CaptureLiveState()
	if err := mgr.writeEncryptedState(mgr.switchRollbackPath(), LiveState{}); err != nil {
		t.Fatal(err)
	}
	recovered, err := NewManager(mgr.Paths, mgr.Locator, kr, &mockApp{running: false})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, recovered.CaptureLiveState()) || recovered.hasPendingSwitchRollback() {
		t.Fatal("empty rollback must be set aside without clearing the signed-in account")
	}
}

func TestQuotaDoesNotDowngradeSavedDesktopSignIn(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, db, app := setupTestEnv(t, kr)
	ctx := context.Background()
	seedLiveCreds(t, mgr, db, app, "current@example.com", "desktop")
	before, err := mgr.SaveCurrentAccount(ctx, "current")
	if err != nil {
		t.Fatal(err)
	}
	if err := kr.Delete(); err != nil {
		t.Fatal(err)
	}
	partial := mgr.CaptureLiveState()
	if err := mgr.mergeAndSaveQuotaLocked(ctx, before, &QuotaSnapshot{Project: "updated"}, &partial, nil); err != nil {
		t.Fatal(err)
	}
	got, err := mgr.loadProfile("current")
	if err != nil || got.Quota == nil || got.Quota.Project != "updated" || !reflect.DeepEqual(before.State, got.State) {
		t.Fatal("quota update must keep the original desktop credentials when live state is incomplete")
	}
}

func TestFileOnlySwitchPreservesStandaloneLogin(t *testing.T) {
	mgr, _, _ := setupTestEnv(t, &memKeyring{})
	ctx := context.Background()
	cliOnly := LiveState{Files: map[string]string{"cliToken": makeCredJSON("other@example.com", "cli")}}
	if err := mgr.saveProfile(&Profile{Name: "other", State: cliOnly}); err != nil {
		t.Fatal(err)
	}
	prev := LiveState{Files: map[string]string{"standaloneToken": makeCredJSON("user@example.com", "standalone")}}
	if err := mgr.ApplyLiveState(prev, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SwitchAccount(ctx, "other", true, false); err == nil {
		t.Fatal("a CLI-only profile replaced the standalone login")
	}
	prev.Files = map[string]string{"cliToken": makeCredJSON("user@example.com", "previous-cli")}
	if err := mgr.ApplyLiveState(prev, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SwitchAccount(ctx, "other", true, false); err != nil {
		t.Fatalf("switching file-only CLI profiles must still work: %v", err)
	}
}

func TestAutomaticRecoveryCannotRestartFromCLIOnly(t *testing.T) {
	mgr, _, _ := setupTestEnv(t, &memKeyring{available: true})
	ctx := context.Background()
	cli := makeCredJSON("user@example.com", "cli")
	if err := mgr.ApplyLiveState(LiveState{Files: map[string]string{"cliToken": cli}}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "cli"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.ReapplyActiveAccount(ctx, false); err == nil || mgr.App.(*mockApp).quits != 0 {
		t.Fatal("automatic recovery interrupted the app without a restorable desktop login")
	}
}

func TestQuotaDoesNotRenewSavedGrantWhenDesktopIdentityDisappears(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, _, _ := setupTestEnv(t, kr)
	ctx := context.Background()
	if err := kr.Write(`{"refresh_token":"active","client_id":"test","email":"a@example.com"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "active"); err != nil {
		t.Fatal(err)
	}
	if err := kr.Delete(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("attempted OAuth renewal while the running app's identity was unknown")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	client := &QuotaClient{HTTP: srv.Client(), OAuthURL: srv.URL + "/oauth", CloudCodeURL: srv.URL + "/cloud:", GCPCloudURL: srv.URL + "/cloud:"}
	snap, err := mgr.RefreshAccountQuota(ctx, client, "active")
	if err != nil || !IsQuotaRefreshDeferred(snap.Error) {
		t.Fatalf("expected deferred renewal, got %+v (%v)", snap, err)
	}
}
