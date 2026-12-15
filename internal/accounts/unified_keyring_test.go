package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestUnifiedKeyringSwitchAndRestore(t *testing.T) {
	// Keep the entire test inside the library's in-memory provider.
	keyring.MockInit()
	defer keyring.MockInitWithError(errIncompleteDesktopLogin)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "mock")
	mgr, _, app := setupTestEnv(t, NewOSKeyring())
	ctx := context.Background()
	const legacy = `{"id_token_email":"legacy@example.com","token":{"refresh_token":"legacy"}}`
	const unified = `{"unified":true,"id_token_email":"new@example.com","token":{"refresh_token":"new"}}`
	if err := keyring.Set("gemini", "antigravity", legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "legacy"); err != nil {
		t.Fatal(err)
	}
	if err := keyring.Set("gemini", "antigravity-unified", unified); err != nil {
		t.Fatal(err)
	}
	if err := WriteAppStorageKeys(app, map[string]any{"agy.onboarding.lastLoginUsername": "new@example.com"}, true); err != nil {
		t.Fatal(err)
	}
	if active, err := mgr.GetActiveStatus(); err != nil || active.Email != "new@example.com" {
		t.Fatal("active account ignored the unified desktop session")
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"antigravity", "antigravity-unified"} {
		if _, err := keyring.Get("gemini", name); err != keyring.ErrNotFound {
			t.Fatal("add-account left an old login active")
		}
	}
	if err := mgr.CancelAddAccount(ctx, false, true); err != nil {
		t.Fatal(err)
	}
	if v, _ := keyring.Get("gemini", "antigravity"); v != legacy {
		t.Fatal("rollback lost legacy credential")
	}
	if v, _ := keyring.Get("gemini", "antigravity-unified"); v != unified {
		t.Fatal("rollback lost unified credential")
	}
	for _, name := range []string{"legacy", "new", "legacy"} {
		if _, err := mgr.SwitchAccount(ctx, name, true, false); err != nil {
			t.Fatal(err)
		}
		active, err := mgr.GetActiveStatus()
		if err != nil || active.Email != name+"@example.com" {
			t.Fatal("selected profile is not active")
		}
		v, _ := keyring.Get("gemini", "antigravity-unified")
		if name == "legacy" && v != "" || name == "new" && v != unified {
			t.Fatal("another unified login can override the selected profile")
		}
	}
}

func TestUnifiedSessionMarkerAndUserScopeSync(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockInitWithError(errIncompleteDesktopLogin)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "mock")

	mgr, _, app := setupTestEnv(t, NewOSKeyring())
	ctx := context.Background()
	appDir := filepath.Dir(app)
	scopePath := filepath.Join(appDir, userScopeFileName)
	flagPath := mgr.Locator.UnifiedSessionFlagPath()

	if err := keyring.Set(KeyringService, KeyringAccount, makeCredJSON("legacy@example.com", "legacy-rt")); err != nil {
		t.Fatal(err)
	}
	if err := WriteAppStorageKeys(app, map[string]any{"agy.onboarding.lastLoginUsername": "legacy@example.com"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "legacy"); err != nil {
		t.Fatal(err)
	}

	const unifiedCred = `{"unified":true,"id_token_email":"u1@example.com","token":{"refresh_token":"u1-rt"}}`
	if err := keyring.Set(KeyringService, KeyringAccountUnified, unifiedCred); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(flagPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(flagPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scopePath, []byte("u8f37da48dabcc019"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAppStorageKeys(app, map[string]any{"agy.onboarding.lastLoginUsername": "u1@example.com"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveCurrentAccount(ctx, "u1"); err != nil {
		t.Fatal(err)
	}

	if _, err := mgr.SwitchAccount(ctx, "legacy", true, false); err != nil {
		t.Fatalf("switch to legacy: %v", err)
	}
	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("expected unified session marker removed for legacy profile, stat err=%v", err)
	}
	if _, err := os.Stat(scopePath); !os.IsNotExist(err) {
		t.Fatalf("expected credential-user-scope removed for legacy profile, stat err=%v", err)
	}

	if _, err := mgr.SwitchAccount(ctx, "u1", true, false); err != nil {
		t.Fatalf("switch back to u1: %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("expected unified session marker restored: %v", err)
	}
	gotScope, err := os.ReadFile(scopePath)
	if err != nil || string(gotScope) != "u8f37da48dabcc019" {
		t.Fatalf("expected credential-user-scope restored, got %q (err=%v)", string(gotScope), err)
	}

	if err := mgr.BeginAddAccount(ctx, false); err != nil {
		t.Fatalf("BeginAddAccount: %v", err)
	}
	if _, err := os.Stat(flagPath); !os.IsNotExist(err) {
		t.Fatalf("expected unified session marker removed during add-account, err=%v", err)
	}
	if _, err := os.Stat(scopePath); !os.IsNotExist(err) {
		t.Fatalf("expected credential-user-scope removed during add-account, err=%v", err)
	}
	if err := mgr.CancelAddAccount(ctx, false, true); err != nil {
		t.Fatalf("CancelAddAccount: %v", err)
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("expected unified session marker restored after cancel: %v", err)
	}
	gotScope, err = os.ReadFile(scopePath)
	if err != nil || string(gotScope) != "u8f37da48dabcc019" {
		t.Fatalf("expected credential-user-scope restored after cancel, got %q (err=%v)", string(gotScope), err)
	}
}

func TestUnifiedDoctorAndQuotaRefresh(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockInitWithError(errIncompleteDesktopLogin)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "mock")

	mgr, _, app := setupTestEnv(t, NewOSKeyring())
	mgr.App = &mockApp{running: false}
	ctx := context.Background()

	if err := keyring.Set(KeyringService, KeyringAccount, makeCredJSON("stale@example.com", "stale-rt")); err != nil {
		t.Fatal(err)
	}
	const unifiedExpired = `{"unified":true,"id_token_email":"uni@example.com","token":{"access_token":"expired","refresh_token":"uni-rt","client_id":"test-cid","expiry":"2020-01-01T00:00:00Z"}}`
	if err := keyring.Set(KeyringService, KeyringAccountUnified, unifiedExpired); err != nil {
		t.Fatal(err)
	}
	if err := WriteAppStorageKeys(app, map[string]any{"agy.onboarding.lastLoginUsername": "uni@example.com"}, true); err != nil {
		t.Fatal(err)
	}

	rep, err := mgr.DoctorAccounts()
	if err != nil || !rep.Healthy {
		t.Fatalf("expected healthy doctor report when unified session supersedes stale legacy keyring, got %+v (err=%v)", rep, err)
	}

	if _, err := mgr.SaveCurrentAccount(ctx, "uni"); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth":
			_, _ = w.Write([]byte(`{"access_token":"fresh-access","refresh_token":"rotated-rt","expires_in":3600}`))
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-proj"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"gemini-weekly","window":"weekly","remainingFraction":0.9,"resetTime":"2099-01-01T00:00:00Z"}]}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	client := &QuotaClient{
		HTTP:                       srv.Client(),
		OAuthURL:                   srv.URL + "/oauth",
		CloudCodeURL:               srv.URL + "/v1internal:",
		GCPCloudURL:                srv.URL + "/v1internal:",
		DisableLocalOAuthDiscovery: true,
	}
	snap, err := mgr.RefreshAccountQuota(ctx, client, "uni")
	if err != nil || snap == nil || snap.Error != "" || len(snap.Groups) == 0 {
		t.Fatalf("expected unified quota refresh to succeed, got snap=%+v err=%v", snap, err)
	}

	liveUnified, err := keyring.Get(KeyringService, KeyringAccountUnified)
	if err != nil {
		t.Fatal(err)
	}
	if dec := DecodeTokenPayload(liveUnified); dec == nil || findTokenString(dec, []string{"refresh_token"}, 0) != "rotated-rt" {
		t.Fatalf("expected rotated refresh token written back to unified keyring, got %q", liveUnified)
	}
}
