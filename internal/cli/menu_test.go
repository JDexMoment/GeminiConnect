package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/testutil"
)

func TestMain(m *testing.M) { testutil.RunWithIsolatedAccounts(m) }

func TestInteractiveMenuNavigation(t *testing.T) {
	dir := t.TempDir()
	paths, err := config.ResolvePaths(dir)
	if err != nil {
		t.Fatalf("ResolvePaths: %v", err)
	}
	opts := &rootOpts{port: config.DefaultPort, dir: dir}

	// 2 (VPN Servers, empty) -> 0 (Back)
	// -> 3 (Accounts & Switch, empty) -> 0 (Back)
	// -> 4 (Proxy & IP) -> 4 (Doctor) -> Enter -> 0 (Back)
	// -> 9 (Invalid) -> Enter -> 0 (Exit)
	input := strings.Join([]string{
		"2", "0",
		"3", "0",
		"4", "4", "", "0",
		"9", "", "0",
	}, "\n") + "\n"

	var out bytes.Buffer
	err = runInteractiveMenu(context.Background(), paths, opts, strings.NewReader(input), &out)
	if err != nil {
		t.Fatalf("runInteractiveMenu: %v", err)
	}

	got := out.String()
	for _, want := range []string{
		"Main Menu",
		"Proxy    :",
		"Exit IP  :",
		"Health   :",
		"Accounts :",
		"VPN Servers",
		"Pool is empty",
		"Accounts & Switch",
		"No saved accounts",
		"Proxy & IP",
		"Invalid choice: 9",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, got)
		}
	}
}

func TestAccountQuotaBadgeAndBestRanking(t *testing.T) {
	low := &accounts.QuotaSnapshot{
		Groups: []accounts.QuotaGroup{
			{
				ID:   "gemini",
				Name: "Gemini",
				Buckets: []accounts.QuotaBucket{
					{Window: "5h", RemainingPercent: 20},
					{Window: "weekly", RemainingPercent: 90},
				},
			},
		},
	}
	high := &accounts.QuotaSnapshot{
		Groups: []accounts.QuotaGroup{
			{
				ID:   "gemini",
				Name: "Gemini",
				Buckets: []accounts.QuotaBucket{
					{Window: "5h", RemainingPercent: 85},
					{Window: "weekly", RemainingPercent: 75},
				},
			},
			{
				ID:   "third_party",
				Name: "Claude & GPT",
				Buckets: []accounts.QuotaBucket{
					{Window: "5h", RemainingPercent: 95},
					{Window: "weekly", RemainingPercent: 80},
				},
			},
		},
	}

	if got := formatAccountQuotaBadge(low); got != "[5h: 20% | Weekly: 90%]" {
		t.Fatalf("low badge = %q, want [5h: 20%% | Weekly: 90%%]", got)
	}
	if got := formatAccountQuotaBadge(high); got != "[5h: 85% | Weekly: 75%]" {
		t.Fatalf("high badge = %q, want [5h: 85%% | Weekly: 75%%]", got)
	}
	if got := formatAccountQuotaBadge(nil); got != "[5h: ? | Weekly: ?]" {
		t.Fatalf("nil badge = %q, want [5h: ? | Weekly: ?]", got)
	}

	noWeekly := &accounts.QuotaSnapshot{
		VerificationWarning: true,
		Groups: []accounts.QuotaGroup{
			{
				ID:   "gemini",
				Name: "Gemini",
				Buckets: []accounts.QuotaBucket{
					{Window: "5h", RemainingPercent: 100},
				},
			},
		},
	}

	if got := formatAccountQuotaBadge(noWeekly); got != "[5h: 100% | Weekly: ?] ⚠ verify" {
		t.Fatalf("noWeekly badge = %q, want [5h: 100%% | Weekly: ?] ⚠ verify", got)
	}

	list := []accounts.AccountSummary{
		{Name: "acct-low", Email: "low@example.com", Quota: low},
		{Name: "acct-none", Email: "none@example.com", Quota: nil},
		{Name: "acct-unverified", Email: "unverified@example.com", Quota: noWeekly},
		{Name: "acct-high", Email: "high@example.com", Quota: high},
	}
	if idx := bestCreditAccountIndex(list); idx != 3 {
		t.Fatalf("bestCreditAccountIndex = %d, want 3 (acct-high)", idx)
	}
	if idx := bestCreditAccountIndex([]accounts.AccountSummary{
		{Name: "acct-unverified", Email: "unverified@example.com", Quota: noWeekly},
	}); idx != -1 {
		t.Fatalf("bestCreditAccountIndex for unverified-only list = %d, want -1", idx)
	}
}

func TestBestCreditAccountIndex_Zero5hExcluded(t *testing.T) {
	exhausted5h := &accounts.QuotaSnapshot{
		Groups: []accounts.QuotaGroup{
			{
				ID:   "gemini",
				Name: "Gemini",
				Buckets: []accounts.QuotaBucket{
					{Window: "5h", RemainingPercent: 0},
					{Window: "weekly", RemainingPercent: 100},
				},
			},
		},
	}
	healthy := &accounts.QuotaSnapshot{
		Groups: []accounts.QuotaGroup{
			{
				ID:   "gemini",
				Name: "Gemini",
				Buckets: []accounts.QuotaBucket{
					{Window: "5h", RemainingPercent: 40},
					{Window: "weekly", RemainingPercent: 60},
				},
			},
		},
	}
	list := []accounts.AccountSummary{
		{Name: "exhausted", Quota: exhausted5h},
		{Name: "healthy", Quota: healthy},
	}
	if idx := bestCreditAccountIndex(list); idx != 1 {
		t.Fatalf("bestCreditAccountIndex = %d, want 1 (healthy)", idx)
	}
}
