package cli

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
)

func TestIsAgyShimInvocation(t *testing.T) {
	t.Setenv(launcher.ManagedChildEnvKey, "")
	cases := []struct {
		arg0 string
		want bool
	}{
		{"agy", true},
		{"/Users/test/.config/agy-proxy/shims/agy", true},
		{`C:\Users\test\.config\agy-proxy\shims\agy.exe`, true},
		{"AGY.EXE", true},
		{"agyconnect", false},
		{"/usr/local/bin/agyconnect", false},
	}
	for _, tc := range cases {
		if got := isAgyShimInvocation(tc.arg0); got != tc.want {
			t.Errorf("isAgyShimInvocation(%q) = %v, want %v", tc.arg0, got, tc.want)
		}
	}

	t.Setenv(launcher.ManagedChildEnvKey, "1")
	if isAgyShimInvocation("/Users/test/.config/agy-proxy/shims/agy") {
		t.Fatal("expected managed proxy daemon child not to enter agy shim mode")
	}
}

func TestRunAgyShimStopsLoopOnMaxHops(t *testing.T) {
	t.Setenv(agyShimHopEnvKey, strconv.Itoa(maxAgyShimHops))
	if code := runAgyShim([]string{"--version"}); code != 1 {
		t.Fatalf("expected exit code 1 on max hops, got %d", code)
	}
}

func TestIsOfflineInfoArgs(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--version"}, true},
		{[]string{"-h"}, true},
		{[]string{"help"}, true},
		{[]string{"chat", "--help"}, true},
		{[]string{"chat", "-h"}, true},
		{[]string{"-p", "hello"}, false},
	}
	for _, tc := range cases {
		if got := isOfflineInfoArgs(tc.args); got != tc.want {
			t.Errorf("isOfflineInfoArgs(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestShimProfileOverrideDir(t *testing.T) {
	t.Setenv("AGY_PROXY_DIR", "")
	profile := t.TempDir()
	shimPath := filepath.Join(profile, "shims", "agy")
	if got := shimProfileOverrideDir(shimPath); got != profile {
		t.Fatalf("shimProfileOverrideDir(%q) = %q, want %q", shimPath, got, profile)
	}
	if got := shimProfileOverrideDir("agy"); got != "" {
		t.Fatalf("expected bare arg0 not to override profile, got %q", got)
	}
	nonShim := filepath.Join(profile, "bin", "agy")
	if got := shimProfileOverrideDir(nonShim); got != "" {
		t.Fatalf("expected non-shims dir not to override profile, got %q", got)
	}
	t.Setenv("AGY_PROXY_DIR", "/env/override")
	if got := shimProfileOverrideDir(shimPath); got != "" {
		t.Fatalf("expected AGY_PROXY_DIR env to take precedence, got %q", got)
	}
}
