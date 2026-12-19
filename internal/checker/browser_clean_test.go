package checker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeminiCleanOriginsValid(t *testing.T) {
	seen := map[string]bool{}
	for _, origin := range GeminiCleanOrigins {
		if !strings.HasPrefix(origin, "https://") {
			t.Fatalf("origin %q must be https", origin)
		}
		if strings.ContainsAny(origin, " \t\r\n") || strings.HasSuffix(origin, "/") {
			t.Fatalf("origin %q malformed", origin)
		}
		if seen[origin] {
			t.Fatalf("duplicate origin %q", origin)
		}
		seen[origin] = true
	}
	if !seen["https://gemini.google.com"] {
		t.Fatal("gemini.google.com must be in the clean list")
	}
}

func TestHardenManagedProfileLanguage(t *testing.T) {
	profile := t.TempDir()
	prefPath := filepath.Join(profile, "Default", "Preferences")

	// First run creates the file.
	if err := HardenManagedProfileLanguage(profile); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(prefPath)
	if err != nil {
		t.Fatal(err)
	}
	var prefs map[string]any
	if err := json.Unmarshal(raw, &prefs); err != nil {
		t.Fatal(err)
	}
	intl, _ := prefs["intl"].(map[string]any)
	if got := intl["accept_languages"]; got != managedAcceptLanguages {
		t.Fatalf("accept_languages = %v, want %q", got, managedAcceptLanguages)
	}

	// Second run preserves unrelated keys.
	prefs["other_key"] = "keep-me"
	raw, _ = json.Marshal(prefs)
	if err := os.WriteFile(prefPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := HardenManagedProfileLanguage(profile); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(prefPath)
	if err := json.Unmarshal(raw, &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs["other_key"] != "keep-me" {
		t.Fatalf("unrelated preference lost: %v", prefs["other_key"])
	}
}

func TestSiteRootOf(t *testing.T) {
	cases := map[string]string{
		"https://gemini.google.com/app":   "https://gemini.google.com",
		"https://gemini.google.com":       "https://gemini.google.com",
		"https://a.b.example.com/x?y=1#z": "https://a.b.example.com",
		"not-a-url":                       "",
	}
	for in, want := range cases {
		if got := siteRootOf(in); got != want {
			t.Fatalf("siteRootOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsSubscriptionURLExported(t *testing.T) {
	if !IsSubscriptionURL("https://sub.atlasvpska.online/s/363e8fbae8d0fd306520e779a68029d1") {
		t.Fatal("expected example subscription URL to be detected")
	}
	if IsSubscriptionURL("vless://user@host:443?type=ws") {
		t.Fatal("vless link must not be a subscription URL")
	}
	if IsSubscriptionURL("https://example.com/path with space") {
		t.Fatal("URL with spaces must be rejected")
	}
}
