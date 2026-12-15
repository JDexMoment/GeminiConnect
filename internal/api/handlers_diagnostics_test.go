package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

type runningDiagnosticApp struct{}

func (runningDiagnosticApp) IsRunning() bool         { return true }
func (runningDiagnosticApp) Quit(time.Duration) bool { panic("diagnostics must not quit the app") }
func (runningDiagnosticApp) Relaunch(bool) error     { panic("diagnostics must not relaunch the app") }

type unavailableDiagnosticKeyring struct{ accounts.KeyringStore }

func (unavailableDiagnosticKeyring) Available() bool { return false }

func TestGoogleDiagnosticsKeepsQuotaRefreshDeferredWithStartupLog(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("LOCALAPPDATA", home)
	paths, _ := config.ResolvePaths(t.TempDir())
	locator := accounts.NewStoreLocator(home)
	mgr, err := accounts.NewManager(paths, locator, unavailableDiagnosticKeyring{}, runningDiagnosticApp{})
	if err != nil {
		t.Fatal(err)
	}
	creds := `{"access_token":"sample-expired","refresh_token":"sample-refresh","expiry":"2000-01-01T00:00:00Z","email":"diagnostic@example.test"}`
	if err := config.AtomicWriteFile(locator.TokenFilePaths()["cliToken"], []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(home, ".config", "Antigravity", "logs")
	switch runtime.GOOS {
	case "darwin":
		logDir = filepath.Join(home, "Library", "Logs", "Antigravity")
	case "windows":
		logDir = filepath.Join(home, "Antigravity", "logs")
	}
	if err := config.AtomicWriteFile(filepath.Join(logDir, "language_server.log"), []byte("Starting language server\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	srv := &Server{opts: Options{Paths: paths}, accounts: mgr}
	// The network layers are independent and can be canceled for this account check.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/api/diagnostics/google", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	srv.handleGoogleDiagnostics(rec, req)
	var details struct {
		Steps []diagnosticStepResult `json:"steps"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &details); err != nil {
		t.Fatal(err)
	}
	for _, step := range details.Steps {
		if step.Layer == "account_session" {
			if step.OK || !accounts.IsQuotaRefreshDeferred(step.Summary) || step.ErrorDetail == nil {
				t.Fatalf("expired session reported as %+v", step)
			}
			if !strings.Contains(step.ErrorDetail.Explanation, "refresh is required") {
				t.Errorf("deferred refresh should describe the required refresh: %q", step.ErrorDetail.Explanation)
			}
			return
		}
	}
	t.Fatal("account_session diagnostic is missing")
}

func TestGoogleDiagnosticsMapsNewLSLogIssueCodes(t *testing.T) {
	cases := []struct {
		name     string
		logLine  string
		wantCode string
		wantCat  string
	}{
		{
			name:     "not_found_404",
			logLine:  "E1214 10:00:00.000 client.go:1] NOT_FOUND (code 404): Requested entity was not found.\n",
			wantCode: "GOOGLE_NOT_FOUND_404",
			wantCat:  accounts.ErrCategoryUpstream,
		},
		{
			name:     "safety_filter",
			logLine:  `W1214 10:00:00.000 stream.go:1] {"finishReason": "SAFETY"}` + "\n",
			wantCode: "GOOGLE_SAFETY_FILTER",
			wantCat:  accounts.ErrCategoryUpstream,
		},
		{
			name:     "overload_503",
			logLine:  "E1214 10:00:00.000 client.go:1] UNAVAILABLE (code 503): No capacity available\n",
			wantCode: "GOOGLE_OVERLOAD_503",
			wantCat:  accounts.ErrCategoryUpstream,
		},
		{
			name:     "internal_500",
			logLine:  "E1214 10:00:00.000 client.go:1] INTERNAL (code 500): backend failure\n",
			wantCode: "GOOGLE_INTERNAL_500",
			wantCat:  accounts.ErrCategoryUpstream,
		},
		{
			name:     "quota_429",
			logLine:  "E1214 10:00:00.000 client.go:1] RESOURCE_EXHAUSTED (code 429): quota exhausted\n",
			wantCode: "GOOGLE_QUOTA_429",
			wantCat:  accounts.ErrCategoryRateLimit,
		},
		{
			name:     "account_location",
			logLine:  "E1214 10:00:00.000 API Error: {error:{message:Your current account is not eligible for Gemini Code Assist for individuals. It is not currently available in your location.}}\n",
			wantCode: "ACCOUNT_LOCATION_RESTRICTED",
			wantCat:  accounts.ErrCategoryEligibility,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("APPDATA", home)
			t.Setenv("LOCALAPPDATA", home)
			paths, _ := config.ResolvePaths(t.TempDir())
			logDir := filepath.Join(home, ".config", "Antigravity", "logs")
			switch runtime.GOOS {
			case "darwin":
				logDir = filepath.Join(home, "Library", "Logs", "Antigravity")
			case "windows":
				logDir = filepath.Join(home, "Antigravity", "logs")
			}
			if err := config.AtomicWriteFile(filepath.Join(logDir, "language_server.log"), []byte(tc.logLine), 0o600); err != nil {
				t.Fatal(err)
			}
			srv := &Server{opts: Options{Paths: paths}}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			req := httptest.NewRequest(http.MethodPost, "/api/diagnostics/google", nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			srv.handleGoogleDiagnostics(rec, req)
			var details struct {
				Steps []diagnosticStepResult `json:"steps"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &details); err != nil {
				t.Fatal(err)
			}
			for _, step := range details.Steps {
				if step.Layer == "antigravity_ls_log" {
					if step.OK || step.ErrorDetail == nil {
						t.Fatalf("expected failing antigravity_ls_log step, got %+v", step)
					}
					if step.ErrorDetail.Code != tc.wantCode || step.ErrorDetail.Category != tc.wantCat {
						t.Fatalf("got (%q, %q), want (%q, %q)", step.ErrorDetail.Code, step.ErrorDetail.Category, tc.wantCode, tc.wantCat)
					}
					return
				}
			}
			t.Fatal("antigravity_ls_log diagnostic step missing")
		})
	}
}
