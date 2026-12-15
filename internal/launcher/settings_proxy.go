package launcher

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
)

const maxAntigravityProfileScan = 64

var settingsHTTPProxyRE = regexp.MustCompile(`"http\.proxy"\s*:\s*(?:"((?:\\.|[^"\\])*)"|null)`)

// ForeignSettingsProxy describes a non-AgyConnect http.proxy configured in Antigravity's settings.json.
type ForeignSettingsProxy struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

// DetectForeignAntigravitySettingsProxy scans Antigravity* profile User/settings.json files
// for an active http.proxy setting that does not point to AgyConnect's own local listener.
func DetectForeignAntigravitySettingsProxy(preferredPort, activePort int) *ForeignSettingsProxy {
	root := antigravityProfileRoot()
	if root == "" {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	scanned := 0
	for _, entry := range entries {
		if !entry.IsDir() && (entry.Type()&os.ModeSymlink == 0) {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(entry.Name()), "antigravity") {
			continue
		}
		if scanned >= maxAntigravityProfileScan {
			break
		}
		scanned++
		settingsPath := filepath.Join(root, entry.Name(), "User", "settings.json")
		raw, err := os.ReadFile(settingsPath)
		if err != nil {
			continue
		}
		val := extractSettingsHTTPProxy(string(raw))
		if val == "" || isOwnProxySetting(val, preferredPort, activePort) {
			continue
		}
		return &ForeignSettingsProxy{
			Path:  settingsPath,
			Value: redactSettingsProxyValue(val),
		}
	}
	return nil
}

func antigravityProfileRoot() string {
	switch runtime.GOOS {
	case "windows":
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			return appData
		}
		home, _ := os.UserHomeDir()
		if home == "" {
			return ""
		}
		return filepath.Join(home, "AppData", "Roaming")
	case "darwin":
		home, _ := os.UserHomeDir()
		if home == "" {
			return ""
		}
		return filepath.Join(home, "Library", "Application Support")
	default:
		if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
			return xdg
		}
		home, _ := os.UserHomeDir()
		if home == "" {
			return ""
		}
		return filepath.Join(home, ".config")
	}
}

func extractSettingsHTTPProxy(text string) string {
	cleaned := stripJSONCComments(strings.TrimPrefix(text, "\uFEFF"))
	matches := settingsHTTPProxyRE.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return ""
	}
	val := matches[len(matches)-1][1]
	if unquoted, err := strconv.Unquote(`"` + val + `"`); err == nil {
		val = unquoted
	}
	return strings.TrimSpace(val)
}

func stripJSONCComments(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	inString := false
	escaped := false
	n := len(text)
	for i := 0; i < n; i++ {
		ch := text[i]
		if inString {
			b.WriteByte(ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			b.WriteByte(ch)
			continue
		}
		if ch == '/' && i+1 < n {
			if text[i+1] == '/' {
				i += 2
				for i < n && text[i] != '\n' {
					i++
				}
				if i < n && text[i] == '\n' {
					b.WriteByte('\n')
				}
				continue
			}
			if text[i+1] == '*' {
				i += 2
				for i+1 < n && !(text[i] == '*' && text[i+1] == '/') {
					if text[i] == '\n' {
						b.WriteByte('\n')
					}
					i++
				}
				i++
				continue
			}
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func redactSettingsProxyValue(raw string) string {
	s := strings.TrimSpace(raw)
	if cfg, err := netutil.ParseProxyURL(s); err == nil {
		if cfg.Username != "" || cfg.Password != "" {
			return cfg.RedactedString()
		}
		return s
	}
	if u, err := url.Parse(s); err == nil && u.User != nil {
		user := u.User.Username()
		u.User = nil
		if user != "" {
			return strings.Replace(u.String(), "://", "://"+user+":***@", 1)
		}
		return strings.Replace(u.String(), "://", "://***@", 1)
	}
	return redactAuthorityFallback(s)
}

func redactAuthorityFallback(s string) string {
	prefix := ""
	rest := s
	if idx := strings.Index(s, "://"); idx >= 0 {
		prefix = s[:idx+3]
		rest = s[idx+3:]
	}
	authority := rest
	suffix := ""
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		authority = rest[:slash]
		suffix = rest[slash:]
	}
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return s
	}
	creds := authority[:at]
	hostPort := authority[at+1:]
	if colon := strings.IndexByte(creds, ':'); colon >= 0 {
		user := creds[:colon]
		if user != "" {
			return prefix + user + ":***" + "@" + hostPort + suffix
		}
		return prefix + "***@" + hostPort + suffix
	}
	return prefix + creds + ":***" + "@" + hostPort + suffix
}

func isOwnProxySetting(raw string, preferredPort, activePort int) bool {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return false
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	host := u.Hostname()
	portStr := u.Port()
	if host == "" || portStr == "" {
		return false
	}
	if !netutil.IsLoopbackHost(host) {
		return false
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p <= 0 {
		return false
	}
	if activePort > 0 {
		return p == activePort
	}
	if preferredPort > 0 {
		return p == preferredPort
	}
	return p == config.DefaultPort
}
