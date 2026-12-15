package cli

import (
	"strings"
	"testing"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
)

func TestCompactQuotaWarnsOnCachedResult(t *testing.T) {
	q := &accounts.QuotaSnapshot{RefreshError: "timeout", Groups: []accounts.QuotaGroup{{ID: "gemini", Buckets: []accounts.QuotaBucket{{RemainingPercent: 66}}}}}
	got := formatCompactQuota(q)
	if !strings.Contains(got, "66%") || !strings.Contains(got, "cached") {
		t.Fatalf("missing cached quota warning: %q", got)
	}
}
