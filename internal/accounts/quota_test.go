package accounts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func encodeTestKeyring(t *testing.T, obj map[string]any) string {
	t.Helper()
	b, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	return GoKeyringPrefix + base64.StdEncoding.EncodeToString(b)
}

func TestQuotaClientRefreshAndFetch(t *testing.T) {
	fixedNow := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("refresh_token") != "rt-123" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fresh-access-token",
			"expires_in":   3600,
		})
	}))
	defer oauthSrv.Close()

	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "loadCodeAssist"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cloudaicompanionProject": "proj-abc",
				"paidTier": map[string]any{
					"id":   "g1-pro-tier",
					"name": "Google AI Pro",
				},
			})
		case strings.HasSuffix(r.URL.Path, "retrieveUserQuotaSummary"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []any{
					map[string]any{
						"displayName": "Gemini",
						"buckets": []any{
							map[string]any{
								"bucketId":          "gemini-5h",
								"displayName":       "5-Hour",
								"window":            "5h",
								"remainingFraction": 0.72,
								"resetTime":         "2026-12-06T14:00:00Z",
							},
							map[string]any{
								"bucketId":    "gemini-weekly",
								"displayName": "Weekly",
								"window":      "weekly",
								// Omitted remainingFraction means 0.0 when resetTime is present.
								"resetTime": "2026-12-10T00:00:00Z",
							},
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "fetchAvailableModels"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"claude-sonnet-4": map[string]any{
						"quotaInfo": map[string]any{
							"remainingFraction": 0.45,
							"resetTime":         "2026-12-06T13:00:00Z",
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer cloudSrv.Close()

	client := &QuotaClient{
		HTTP:         oauthSrv.Client(),
		OAuthURL:     oauthSrv.URL,
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
		Now:          func() time.Time { return fixedNow },
	}

	state := LiveState{
		Keyring: encodeTestKeyring(t, map[string]any{
			"access_token":  "expired-access",
			"refresh_token": "rt-123",
			"client_id":     "test-client-id",
			"expiry":        fixedNow.Add(-10 * time.Minute).Format(time.RFC3339),
			"email":         "user@example.com",
		}),
	}

	snap, updated := client.FetchQuotaForState(context.Background(), &state)
	if !updated {
		t.Fatalf("expected state to be updated with refreshed token")
	}
	if snap.Error != "" {
		t.Fatalf("unexpected error: %s", snap.Error)
	}
	if snap.Tier == nil || snap.Tier.Name != "Google AI Pro" || !snap.Tier.Paid {
		t.Fatalf("unexpected tier: %+v", snap.Tier)
	}
	if len(snap.Groups) != 2 {
		t.Fatalf("expected 2 groups (gemini + third_party fallback), got %d: %+v", len(snap.Groups), snap.Groups)
	}
	if snap.VerificationWarning {
		t.Fatalf("expected VerificationWarning=false when weekly bucket is present")
	}
	if snap.Groups[0].ID != poolGemini || len(snap.Groups[0].Buckets) != 2 {
		t.Fatalf("unexpected gemini group: %+v", snap.Groups[0])
	}
	if snap.Groups[0].Buckets[0].RemainingPercent != 72 {
		t.Fatalf("expected 72%%, got %d%%", snap.Groups[0].Buckets[0].RemainingPercent)
	}
	if snap.Groups[0].Buckets[1].RemainingPercent != 0 {
		t.Fatalf("expected 0%% for omitted fraction, got %d%%", snap.Groups[0].Buckets[1].RemainingPercent)
	}
	if snap.Groups[1].ID != poolThirdParty || snap.Groups[1].Buckets[0].RemainingPercent != 45 {
		t.Fatalf("unexpected third_party group: %+v", snap.Groups[1])
	}

	decoded := DecodeTokenPayload(state.Keyring)
	if decoded["access_token"] != "fresh-access-token" {
		t.Fatalf("expected refreshed access_token persisted in keyring, got %v", decoded["access_token"])
	}
}

func TestQuotaClientReauthRequired(t *testing.T) {
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer oauthSrv.Close()

	client := &QuotaClient{
		HTTP:     oauthSrv.Client(),
		OAuthURL: oauthSrv.URL,
	}
	state := LiveState{
		Keyring: encodeTestKeyring(t, map[string]any{
			"refresh_token": "revoked-rt",
			"client_id":     "test-client-id",
		}),
	}
	snap, _ := client.FetchQuotaForState(context.Background(), &state)
	if !snap.ReauthReq || snap.Error == "" {
		t.Fatalf("expected ReauthReq=true and error, got %+v", snap)
	}
}

func TestQuotaClientMissingClientIDNotReauth(t *testing.T) {
	client := &QuotaClient{DisableLocalOAuthDiscovery: true}
	state := LiveState{
		Keyring: encodeTestKeyring(t, map[string]any{
			"refresh_token": "valid-rt-without-client-id",
		}),
	}
	snap, _ := client.FetchQuotaForState(context.Background(), &state)
	if snap.ReauthReq {
		t.Fatalf("expected ReauthReq=false when client_id is unavailable, got %+v", snap)
	}
	if snap.Error == "" {
		t.Fatalf("expected error message when client_id is unavailable, got %+v", snap)
	}
}

func TestScanFileRegex(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.bin")
	wantCID := "1234567890-abc123" + ".apps.googleusercontent.com"
	wantSec := "GOCSPX-" + "AbCdEfGhIjKlMnOpQrStUvWxYz12"
	content := strings.Repeat("x", 100) + wantCID + strings.Repeat("y", 50) + wantSec
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cids, err := scanFileRegex(p, googleClientIDRe)
	if err != nil {
		t.Fatal(err)
	}
	if len(cids) != 1 || cids[0] != wantCID {
		t.Fatalf("unexpected cids: %v", cids)
	}
	secs, err := scanFileRegex(p, googleClientSecretRe)
	if err != nil {
		t.Fatal(err)
	}
	if len(secs) != 1 || secs[0] != wantSec {
		t.Fatalf("unexpected secrets: %v", secs)
	}
}

func TestDiscoverOAuthPairsFromDirs_IncludesLanguageServerCIDsEvenWhenAsarHasCIDs(t *testing.T) {
	resDir := t.TempDir()
	binDir := filepath.Join(resDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cidSuffix := "apps.googleusercontent.com"
	asarCID1 := "1111111111-asar1." + cidSuffix
	asarCID2 := "2222222222-asar2." + cidSuffix
	lsOnlyCID := "3333333333-lsonly." + cidSuffix
	secPrefix := "GOCSPX-"
	lsSec1 := secPrefix + "FirstSecret123456789012"
	lsSec2 := secPrefix + "SecondSecret12345678901"

	if err := os.WriteFile(filepath.Join(resDir, "app.asar"), []byte(asarCID1+" "+asarCID2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "language_server.exe"), []byte(asarCID1+" "+lsOnlyCID+" "+lsSec1+" "+lsSec2), 0o600); err != nil {
		t.Fatal(err)
	}

	pairs := discoverOAuthPairsFromDirs([]string{resDir})
	if len(pairs) != 6 {
		t.Fatalf("expected 6 pairs (3 unique cids * 2 secrets), got %d: %+v", len(pairs), pairs)
	}
	// First pairs must prioritize language_server CIDs before app.asar-only CIDs.
	if pairs[0].ClientID != asarCID1 || pairs[2].ClientID != lsOnlyCID || pairs[4].ClientID != asarCID2 {
		t.Fatalf("unexpected pair priority ordering: %+v", pairs)
	}
	foundLSOnlyWithSec2 := false
	for _, p := range pairs {
		if p.ClientID == lsOnlyCID && p.ClientSecret == lsSec2 {
			foundLSOnlyWithSec2 = true
			break
		}
	}
	if !foundLSOnlyWithSec2 {
		t.Fatalf("expected pair (%s, %s) to be discovered, got %+v", lsOnlyCID, lsSec2, pairs)
	}
}

func TestDiscoverOAuthPairsFromDirs_TrimsPackedGoBinaryGOCSPXSecrets(t *testing.T) {
	resDir := t.TempDir()
	binDir := filepath.Join(resDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cid := "1098991175725-packedcid." + "apps.googleusercontent.com"
	realSecret := "GOCSPX-" + "AbCdEfGhIjKlMnOpQrStUvWxYz12" // exactly 35 chars
	// Simulate Go .rdata packing another string literal immediately after the secret without NUL.
	packedBinary := cid + "some_other_symbol" + realSecret + "https://cloudcode-pa.googleapis.com"
	if err := os.WriteFile(filepath.Join(binDir, "language_server.exe"), []byte(packedBinary), 0o600); err != nil {
		t.Fatal(err)
	}

	pairs := discoverOAuthPairsFromDirs([]string{resDir})
	if len(pairs) == 0 {
		t.Fatal("expected discovered pairs")
	}
	if pairs[0].ClientID != cid || pairs[0].ClientSecret != realSecret {
		t.Fatalf("expected first pair to have trimmed 35-char secret %q, got %+v", realSecret, pairs[0])
	}
}

func TestManagerRefreshAllQuotas(t *testing.T) {
	home := t.TempDir()
	paths := &config.Paths{BaseDir: home}
	loc := NewStoreLocator(home)
	kr := &memKeyring{}
	mgr, err := NewManager(paths, loc, kr, nil)
	if err != nil {
		t.Fatal(err)
	}

	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "loadCodeAssist"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cloudaicompanionProject": "proj-1",
				"currentTier":             map[string]any{"id": "free-tier"},
			})
		case strings.HasSuffix(r.URL.Path, "retrieveUserQuotaSummary"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []any{
					map[string]any{
						"buckets": []any{
							map[string]any{
								"bucketId":          "gemini-5h",
								"window":            "5h",
								"remainingFraction": 0.88,
								"resetTime":         "2026-12-06T15:00:00Z",
							},
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "fetchAvailableModels"):
			_ = json.NewEncoder(w).Encode(map[string]any{"models": map[string]any{}})
		}
	}))
	defer cloudSrv.Close()

	futureExp := time.Now().UTC().Add(30 * time.Minute).Format(time.RFC3339)
	prof := &Profile{
		SchemaVersion: SchemaVersion,
		Name:          "alice",
		Email:         "alice@example.com",
		Fingerprint:   "fp-alice",
		SavedAt:       time.Now().UTC().Format(time.RFC3339),
		State: LiveState{
			Keyring: encodeTestKeyring(t, map[string]any{
				"access_token":  "valid-tok",
				"refresh_token": "rt-alice",
				"expiry":        futureExp,
			}),
		},
	}
	if err := mgr.saveProfile(prof); err != nil {
		t.Fatal(err)
	}

	client := &QuotaClient{
		HTTP:         cloudSrv.Client(),
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
	}
	_, summaries, err := mgr.RefreshAllQuotas(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].Quota == nil || len(summaries[0].Quota.Groups) != 1 {
		t.Fatalf("expected persisted quota in summary, got %+v", summaries)
	}
	if summaries[0].Quota.Groups[0].Buckets[0].RemainingPercent != 88 {
		t.Fatalf("expected 88%%, got %d%%", summaries[0].Quota.Groups[0].Buckets[0].RemainingPercent)
	}
	if !summaries[0].Quota.VerificationWarning {
		t.Fatalf("expected VerificationWarning=true when no weekly bucket is present")
	}
}

func TestFetchQuota_403NotReauthAndDBRefreshPersists(t *testing.T) {
	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "region blocked", http.StatusForbidden)
	}))
	defer cloudSrv.Close()

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"new-access","expires_in":3600}`))
	}))
	defer oauthSrv.Close()

	client := &QuotaClient{
		HTTP:         cloudSrv.Client(),
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
		OAuthURL:     oauthSrv.URL,
	}

	st := LiveState{
		DBs: map[string]map[string]string{
			"globalStorage/state.vscdb": {
				"antigravityUnifiedStateSync.oauthToken": encodeTestKeyring(t, map[string]any{
					"access_token":  "expired",
					"refresh_token": "rt-db",
					"client_id":     "cid-test",
					"expiry":        time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
				}),
			},
		},
	}

	snap, updated := client.FetchQuotaForState(context.Background(), &st)
	if !updated {
		t.Fatal("expected updated=true when refreshing token from DB store")
	}
	if snap.ReauthReq {
		t.Fatal("expected ReauthReq=false on HTTP 403 regional block")
	}
	if !strings.Contains(DecodeTokenPayload(st.DBs["globalStorage/state.vscdb"]["antigravityUnifiedStateSync.oauthToken"])["access_token"].(string), "new-access") {
		t.Fatal("expected refreshed access_token persisted back into state.DBs")
	}
}

func TestFetchQuota_SplitBrainFallbackAndSync(t *testing.T) {
	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"g5h","window":"5h","remainingFraction":0.8,"resetTime":"2099-01-01T00:00:00Z"}]}]}`))
	}))
	defer cloudSrv.Close()

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"fresh-access","expires_in":3600}`))
	}))
	defer oauthSrv.Close()

	client := &QuotaClient{
		HTTP:         cloudSrv.Client(),
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
		OAuthURL:     oauthSrv.URL,
	}

	st := LiveState{
		Keyring: encodeTestKeyring(t, map[string]any{
			"access_token": "expired-no-refresh",
			"email":        "split@example.com",
			"expiry":       time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
		}),
		Files: map[string]string{
			"oauthCreds": `{"refresh_token":"rt-valid","client_id":"cid-test","email":"split@example.com"}`,
		},
	}

	snap, updated := client.FetchQuotaForState(context.Background(), &st)
	if !updated || snap.Error != "" || snap.ReauthReq {
		t.Fatalf("expected split-brain fallback success, got updated=%v snap=%+v", updated, snap)
	}
	krDec := DecodeTokenPayload(st.Keyring)
	if krDec == nil || krDec["access_token"] != "fresh-access" {
		t.Fatalf("expected keyring synced with fresh-access, got %+v", krDec)
	}
}

func TestParseQuotaGroups_CaseInsensitiveWindowAndNullRemaining(t *testing.T) {
	now := time.Now().UTC()
	summary := map[string]any{
		"groups": []any{
			map[string]any{
				"buckets": []any{
					map[string]any{
						"bucketId":          "gem-wk",
						"window":            "Weekly",
						"remainingFraction": nil,
						"resetTime":         now.Add(24 * time.Hour).Format(time.RFC3339),
					},
				},
			},
		},
	}
	groups := parseQuotaGroupsFromSummary(summary, now)
	if len(groups) != 1 || len(groups[0].Buckets) != 1 {
		t.Fatalf("expected 1 group with 1 bucket, got %+v", groups)
	}
	if groups[0].Buckets[0].Window != "weekly" || groups[0].Buckets[0].RemainingPercent != 0 {
		t.Fatalf("expected window='weekly' and 0%%, got %+v", groups[0].Buckets[0])
	}
}

func TestFetchQuota_PreservesDifferentOAuthClient(t *testing.T) {
	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"g5h","window":"5h","remainingFraction":0.8,"resetTime":"2099-01-01T00:00:00Z"}]}]}`))
	}))
	defer cloudSrv.Close()

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"fresh-cli","refresh_token":"rotated-rt-cli","expires_in":3600}`))
	}))
	defer oauthSrv.Close()

	client := &QuotaClient{
		HTTP:         cloudSrv.Client(),
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
		OAuthURL:     oauthSrv.URL,
	}

	st := LiveState{
		Keyring: encodeTestKeyring(t, map[string]any{
			"access_token":  "expired-cli",
			"refresh_token": "rt-cli",
			"client_id":     "cid-cli",
			"email":         "user@example.com",
			"expiry":        time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
		}),
		Files: map[string]string{
			"oauthCreds": `{"accessToken":"expired-desk","refreshToken":"rt-desktop","client_id":"cid-desktop","email":"user@example.com","expiry":"2020-01-01T00:00:00Z"}`,
		},
	}

	snap, updated := client.FetchQuotaForState(context.Background(), &st)
	if !updated || snap.Error != "" {
		t.Fatalf("FetchQuotaForState failed: updated=%v snap=%+v", updated, snap)
	}
	var desk map[string]any
	if err := json.Unmarshal([]byte(st.Files["oauthCreds"]), &desk); err != nil {
		t.Fatal(err)
	}
	if desk["accessToken"] != "expired-desk" {
		t.Fatal("access token from another OAuth client was overwritten")
	}
	if desk["refreshToken"] != "rt-desktop" || desk["refresh_token"] != nil {
		t.Fatalf("expected different-client refreshToken preserved as rt-desktop, got %+v", desk)
	}

	// Zero-value QuotaClient must not panic when httpClient() is used.
	var zeroClient QuotaClient
	if zeroClient.httpClient() == nil {
		t.Fatal("expected non-nil default httpClient on zero-value QuotaClient")
	}
}

func TestParseQuotaGroups_CaseAndDisabledFirstBucket(t *testing.T) {
	now := time.Now().UTC()
	summary := map[string]any{
		"groups": []any{
			map[string]any{
				"buckets": []any{
					map[string]any{
						"bucketId": "invalid-first",
						"window":   "5h",
						"disabled": true,
					},
					map[string]any{
						"bucketId":          "Gemini-Weekly",
						"window":            "Weekly",
						"remainingFraction": 0.5,
						"resetTime":         now.Add(24 * time.Hour).Format(time.RFC3339),
					},
				},
			},
		},
	}
	groups := parseQuotaGroupsFromSummary(summary, now)
	if len(groups) != 1 || groups[0].ID != poolGemini {
		t.Fatalf("expected poolGemini group ignoring disabled first bucket, got %+v", groups)
	}
	if pool := quotaPoolForBucket("Claude-Sonnet-Weekly", "Weekly"); pool != "claude_sonnet" {
		t.Fatalf("quotaPoolForBucket = %q, want claude_sonnet", pool)
	}
}

func TestWriteBackTokenSource_PreservesFormats(t *testing.T) {
	payloadMap := map[string]any{"access_token": "new-at", "refresh_token": "rt-1"}
	plainBytes, _ := json.Marshal(payloadMap)
	plain := string(plainBytes)

	gkRaw := GoKeyringPrefix + base64.StdEncoding.EncodeToString(plainBytes)
	doublePlainBytes, _ := json.Marshal(plain)
	doublePlain := string(doublePlainBytes)
	doubleGKBytes, _ := json.Marshal(gkRaw)
	doubleGK := string(doubleGKBytes)
	rawB64 := base64.StdEncoding.EncodeToString(plainBytes)

	st := LiveState{
		Keyring: doubleGK,
		Files: map[string]string{
			"cliToken":        rawB64,
			"standaloneToken": gkRaw,
			"oauthCreds":      plain,
		},
		DBs: map[string]map[string]string{
			"Antigravity/globalStorage/state.vscdb": {
				"antigravityUnifiedStateSync.oauthToken": doublePlain,
				"google.google-antigravity":              "  " + gkRaw + "  ",
			},
		},
	}

	if !writeBackTokenSource(&st, tokenSource{kind: "keyring", raw: st.Keyring}, payloadMap) {
		t.Fatal("keyring writeBackTokenSource returned false")
	}
	var unwrappedGK string
	if err := json.Unmarshal([]byte(st.Keyring), &unwrappedGK); err != nil || !strings.HasPrefix(unwrappedGK, GoKeyringPrefix) {
		t.Fatalf("expected double-encoded go-keyring-base64 preserved, got %q (err=%v)", st.Keyring, err)
	}
	if dec := DecodeTokenPayload(st.Keyring); dec["access_token"] != "new-at" {
		t.Fatalf("DecodeTokenPayload(keyring) = %+v", dec)
	}

	if !writeBackTokenSource(&st, tokenSource{kind: "file", key: "cliToken", raw: st.Files["cliToken"]}, payloadMap) {
		t.Fatal("cliToken writeBackTokenSource returned false")
	}
	if strings.HasPrefix(st.Files["cliToken"], "{") || strings.HasPrefix(st.Files["cliToken"], GoKeyringPrefix) {
		t.Fatalf("expected raw base64 preserved for cliToken, got %q", st.Files["cliToken"])
	}
	if dec := DecodeTokenPayload(st.Files["cliToken"]); dec["access_token"] != "new-at" {
		t.Fatalf("DecodeTokenPayload(cliToken) = %+v", dec)
	}

	if !writeBackTokenSource(&st, tokenSource{kind: "file", key: "standaloneToken", raw: st.Files["standaloneToken"]}, payloadMap) {
		t.Fatal("standaloneToken writeBackTokenSource returned false")
	}
	if !strings.HasPrefix(st.Files["standaloneToken"], GoKeyringPrefix) {
		t.Fatalf("expected go-keyring-base64 preserved for standaloneToken, got %q", st.Files["standaloneToken"])
	}

	dbKey := "Antigravity/globalStorage/state.vscdb"
	if !writeBackTokenSource(&st, tokenSource{kind: "db", key: dbKey, dbField: "antigravityUnifiedStateSync.oauthToken", raw: st.DBs[dbKey]["antigravityUnifiedStateSync.oauthToken"]}, payloadMap) {
		t.Fatal("db doublePlain writeBackTokenSource returned false")
	}
	var unwrappedPlain string
	if err := json.Unmarshal([]byte(st.DBs[dbKey]["antigravityUnifiedStateSync.oauthToken"]), &unwrappedPlain); err != nil || !strings.HasPrefix(unwrappedPlain, "{") {
		t.Fatalf("expected double-encoded JSON string preserved in DB, got %q (err=%v)", st.DBs[dbKey]["antigravityUnifiedStateSync.oauthToken"], err)
	}
	if dec := DecodeTokenPayload(st.DBs[dbKey]["antigravityUnifiedStateSync.oauthToken"]); dec["access_token"] != "new-at" {
		t.Fatalf("DecodeTokenPayload(db oauthToken) = %+v", dec)
	}

	if !writeBackTokenSource(&st, tokenSource{kind: "db", key: dbKey, dbField: "google.google-antigravity", raw: st.DBs[dbKey]["google.google-antigravity"]}, payloadMap) {
		t.Fatal("db gkRaw writeBackTokenSource returned false")
	}
	if !strings.HasPrefix(st.DBs[dbKey]["google.google-antigravity"], GoKeyringPrefix) {
		t.Fatalf("expected go-keyring-base64 preserved in DB even with surrounding spaces, got %q", st.DBs[dbKey]["google.google-antigravity"])
	}
}

func TestFetchQuota_PrefersFreshestAccessTokenAndFallsBackOn401(t *testing.T) {
	now := time.Date(2026, 12, 15, 6, 0, 0, 0, time.UTC)
	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer fresh-db-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "loadCodeAssist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"cloudaicompanionProject": "proj-fresh"})
		case strings.HasSuffix(r.URL.Path, "retrieveUserQuotaSummary"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []any{map[string]any{
					"buckets": []any{map[string]any{"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.42, "resetTime": "2026-12-20T00:00:00Z"}},
				}},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"models": map[string]any{}})
		}
	}))
	defer cloudSrv.Close()

	client := &QuotaClient{
		HTTP:         cloudSrv.Client(),
		CloudCodeURL: cloudSrv.URL + "/v1internal:",
		GCPCloudURL:  cloudSrv.URL + "/v1internal:",
		Now:          func() time.Time { return now },
	}

	// Case 1: cliToken has no expiry (priority 0) while DB has a valid expiry -> picks DB first.
	st1 := LiveState{
		Files: map[string]string{
			"cliToken": `{"access_token":"stale-no-expiry","refresh_token":"rt-1","client_id":"cid-1"}`,
		},
		DBs: map[string]map[string]string{
			"globalStorage/state.vscdb": {
				"antigravityUnifiedStateSync.oauthToken": `{"access_token":"fresh-db-token","expiry":"` + now.Add(30*time.Minute).Format(time.RFC3339) + `"}`,
			},
		},
	}
	snap1, _ := client.fetchQuotaForState(context.Background(), &st1, func() bool { return false })
	if snap1.Error != "" || len(snap1.Groups) != 1 || snap1.Groups[0].Buckets[0].RemainingPercent != 42 {
		t.Fatalf("expected fresh DB token to be chosen while refresh disabled, got %+v", snap1)
	}

	// Case 2: first candidate has valid-looking expiry but returns 401 -> falls back to second candidate.
	st2 := LiveState{
		Keyring: encodeTestKeyring(t, map[string]any{
			"access_token":  "revoked-access",
			"refresh_token": "rt-2",
			"client_id":     "cid-2",
			"expiry":        now.Add(50 * time.Minute).Format(time.RFC3339),
		}),
		DBs: map[string]map[string]string{
			"globalStorage/state.vscdb": {
				"antigravityUnifiedStateSync.oauthToken": `{"access_token":"fresh-db-token","expiry":"` + now.Add(40*time.Minute).Format(time.RFC3339) + `"}`,
			},
		},
	}
	snap2, _ := client.fetchQuotaForState(context.Background(), &st2, func() bool { return false })
	if snap2.Error != "" || len(snap2.Groups) != 1 || snap2.Groups[0].Buckets[0].RemainingPercent != 42 {
		t.Fatalf("expected 401 fallback to second access token candidate, got %+v", snap2)
	}
}

func TestParseTokenExpiry_FormatsAndSecondsVsMillis(t *testing.T) {
	ts := time.Date(2026, 12, 15, 7, 30, 0, 0, time.UTC)
	if got, ok := parseTokenExpiry(map[string]any{"expires_at": ts.Format(time.RFC3339Nano)}); !ok || !got.Equal(ts) {
		t.Fatalf("expires_at = (%v, %v), want %v", got, ok, ts)
	}
	if got, ok := parseTokenExpiry(map[string]any{"expiry_date": float64(ts.Unix())}); !ok || !got.Equal(ts) {
		t.Fatalf("expiry_date seconds = (%v, %v), want %v", got, ok, ts)
	}
	if got, ok := parseTokenExpiry(map[string]any{"expiryDate": float64(ts.UnixMilli())}); !ok || !got.Equal(ts) {
		t.Fatalf("expiryDate millis = (%v, %v), want %v", got, ok, ts)
	}
}

func TestRefreshAllQuotas_RefreshesNonActiveAndMarksCachedRefreshError(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, _, _ := setupTestEnv(t, kr)
	app := &mockApp{running: true}
	mgr.App = app
	ctx := context.Background()

	// Seed non-active profile with expired access_token and stale cached 90% quota.
	otherProf := &Profile{
		SchemaVersion: SchemaVersion,
		Name:          "other",
		Email:         "other@example.com",
		Fingerprint:   "fp-other",
		SavedAt:       time.Now().UTC().Format(time.RFC3339),
		State: LiveState{
			Keyring: encodeTestKeyring(t, map[string]any{
				"access_token":  "expired-other",
				"refresh_token": "rt-other",
				"client_id":     "cid-test",
				"expiry":        "2020-01-01T00:00:00Z",
				"email":         "other@example.com",
			}),
		},
		Quota: &QuotaSnapshot{
			ObservedAt: time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339),
			Groups: []QuotaGroup{{
				ID:      "gemini",
				Name:    "Gemini",
				Buckets: []QuotaBucket{{ID: "gemini-weekly", Window: "weekly", RemainingPercent: 90, RemainingFraction: 0.9}},
			}},
		},
	}
	if err := mgr.saveProfile(otherProf); err != nil {
		t.Fatal(err)
	}

	// Seed active profile with expired access_token and cached 80% quota.
	activeCred := encodeTestKeyring(t, map[string]any{
		"access_token":  "expired-active",
		"refresh_token": "rt-active",
		"client_id":     "cid-test",
		"expiry":        "2020-01-01T00:00:00Z",
		"email":         "active@example.com",
	})
	if err := kr.Write(activeCred); err != nil {
		t.Fatal(err)
	}
	activeProf, err := mgr.SaveCurrentAccount(ctx, "active")
	if err != nil {
		t.Fatal(err)
	}
	activeProf.Quota = &QuotaSnapshot{
		ObservedAt: time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339),
		Groups: []QuotaGroup{{
			ID:      "gemini",
			Name:    "Gemini",
			Buckets: []QuotaBucket{{ID: "gemini-weekly", Window: "weekly", RemainingPercent: 80, RemainingFraction: 0.8}},
		}},
	}
	if err := mgr.saveProfile(activeProf); err != nil {
		t.Fatal(err)
	}

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		rt := r.Form.Get("refresh_token")
		if rt == "rt-other" {
			lockCtx, cancel := context.WithTimeout(ctx, 80*time.Millisecond)
			defer cancel()
			if unlock, err := AcquireSwitchLock(lockCtx, mgr.Paths.AccountsDir()); err == nil {
				unlock()
				t.Error("switch lock not held during inactive OAuth renewal")
			} else if lockCtx.Err() == nil {
				t.Error(err)
			}
		}
		if rt == "rt-active" && app.IsRunning() {
			t.Fatalf("unexpected OAuth refresh for active account while app is running")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fresh-" + rt,
			"expires_in":   3600,
		})
	}))
	defer oauthSrv.Close()

	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pct := 0.30
		if r.Header.Get("Authorization") == "Bearer fresh-rt-active" {
			pct = 0.40
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "loadCodeAssist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"cloudaicompanionProject": "proj-1"})
		case strings.HasSuffix(r.URL.Path, "retrieveUserQuotaSummary"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []any{map[string]any{
					"buckets": []any{map[string]any{"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": pct, "resetTime": "2099-01-01T00:00:00Z"}},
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

	_, summaries, err := mgr.RefreshAllQuotas(ctx, qc)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]AccountSummary{}
	for _, s := range summaries {
		byName[s.Name] = s
	}
	// Non-active profile must have updated to 30% with no refresh error even while Antigravity is running.
	if got := byName["other"].Quota; got == nil || got.RefreshError != "" || len(got.Groups) != 1 || got.Groups[0].Buckets[0].RemainingPercent != 30 {
		t.Fatalf("expected non-active profile updated to 30%%, got %+v", got)
	}
	// Active profile must keep cached 80% AND surface RefreshError so the UI knows it was deferred.
	if got := byName["active"].Quota; got == nil || !IsQuotaRefreshDeferred(got.RefreshError) || len(got.Groups) != 1 || got.Groups[0].Buckets[0].RemainingPercent != 80 {
		t.Fatalf("expected active profile cached 80%% with deferred RefreshError, got %+v", got)
	}

	// Once Antigravity closes, RefreshStaleQuotas retries the deferred active profile and clears RefreshError.
	app.running = false
	_, summaries2, err := mgr.RefreshStaleQuotas(ctx, qc, 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range summaries2 {
		byName[s.Name] = s
	}
	if got := byName["active"].Quota; got == nil || got.RefreshError != "" || len(got.Groups) != 1 || got.Groups[0].Buckets[0].RemainingPercent != 40 {
		t.Fatalf("expected active profile updated to 40%% after app stopped, got %+v", got)
	}
}

func TestQuotaRefreshFailureAfterUnauthorizedPreservesCache(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, _, _ := setupTestEnv(t, kr)
	mgr.App = &mockApp{}
	ctx := context.Background()
	if err := kr.Write(encodeTestKeyring(t, map[string]any{"email": "a@example.com", "access_token": "old", "refresh_token": "rt", "client_id": "test"})); err != nil {
		t.Fatal(err)
	}
	p, err := mgr.SaveCurrentAccount(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	p.Quota = &QuotaSnapshot{Groups: []QuotaGroup{{ID: "gemini"}}}
	if err = mgr.saveProfile(p); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(401)
	}))
	defer srv.Close()
	qc := &QuotaClient{HTTP: srv.Client(), OAuthURL: srv.URL + "/oauth", CloudCodeURL: srv.URL + "/cloud:", GCPCloudURL: srv.URL + "/cloud:"}
	_, list, err := mgr.RefreshAllQuotas(ctx, qc)
	if err != nil {
		t.Fatal(err)
	}
	if q := list[0].Quota; q.ReauthReq || len(q.Groups) != 1 || !strings.Contains(q.RefreshError, "503") {
		t.Fatalf("expected cached quota and transient 503: %+v", q)
	}
}

func TestInactiveQuotaRechecksOwnershipAfterSwitch(t *testing.T) {
	kr := &memKeyring{available: true}
	mgr, _, _ := setupTestEnv(t, kr)
	mgr.App = &mockApp{running: true}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, name := range []string{"target", "current"} {
		if err := kr.Write(encodeTestKeyring(t, map[string]any{"email": name + "@example.com", "access_token": name, "refresh_token": "rt-" + name, "client_id": "test"})); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.SaveCurrentAccount(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	switched := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			t.Error("refreshed the newly active account")
			w.WriteHeader(400)
			return
		}
		if !switched {
			if _, err := mgr.SwitchAccount(ctx, "target", true, false); err != nil {
				t.Error(err)
			}
			switched = true
		}
		w.WriteHeader(401)
	}))
	defer srv.Close()
	qc := &QuotaClient{HTTP: srv.Client(), OAuthURL: srv.URL + "/oauth", CloudCodeURL: srv.URL + "/cloud:", GCPCloudURL: srv.URL + "/cloud:"}
	snap, err := mgr.RefreshAccountQuota(ctx, qc, "target")
	if err != nil || !IsQuotaRefreshDeferred(snap.Error) {
		t.Fatalf("expected deferred refresh: %+v %v", snap, err)
	}
}
