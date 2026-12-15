package netutil

import "strings"

var googleAndAIDomainSuffixes = []string{
	"googleapis.com",
	"google.com",
	"gstatic.com",
	"gemini.google",
	"ai.studio",
	"ai.google.dev",
	"generativeai.google",
	"notebooklm.google",
	"jules.google",
	"deepmind.com",
	"deepmind.google",
}

// IsGoogleOrCloudCodeHost reports whether host belongs to Google, CloudCode,
// or supporting Gemini/AI domains routed through AgyConnect.
func IsGoogleOrCloudCodeHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, domain := range googleAndAIDomainSuffixes {
		if h == domain || strings.HasSuffix(h, "."+domain) {
			return true
		}
	}
	return false
}
