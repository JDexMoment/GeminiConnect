package accounts

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	KeyringService        = "gemini"
	KeyringAccount        = "antigravity"
	KeyringAccountUnified = "antigravity-unified"
	GoKeyringPrefix       = "go-keyring-base64:"
	SchemaVersion         = 1
)

// DBAuthKeys are all session keys stored in state.vscdb ItemTable that must be
// synchronized or cleared together to prevent identity conflicts.
var DBAuthKeys = []string{
	"antigravityUnifiedStateSync.oauthToken",
	"antigravityUnifiedStateSync.userStatus",
	"antigravityUnifiedStateSync.modelCredits",
	"antigravityAuthStatus",
	"google.google-antigravity",
}

// AppStorageKeys are identity-related keys in Antigravity's app_storage.json.
var AppStorageKeys = []string{
	"agy.onboarding.lastLoginUsername",
	"agy.onboarding.lastLoginIsGcpTos",
}

// AppController decouples account switching from process lifecycle management.
type AppController interface {
	IsRunning() bool
	Quit(timeout time.Duration) bool
	Relaunch(attachProxy bool) error
}

// LiveState represents a snapshot of local credential stores.
type LiveState struct {
	Keyring        string                       `json:"keyring,omitempty"`
	UnifiedKeyring string                       `json:"unified_keyring,omitempty"`
	Files          map[string]string            `json:"files,omitempty"`
	DBs            map[string]map[string]string `json:"dbs,omitempty"`
	AppStorage     map[string]map[string]any    `json:"app_storage,omitempty"`
	UserScopes     map[string]string            `json:"user_scopes,omitempty"`
}

// QuotaBucket represents a single rate-limit window (e.g. 5h or weekly) inside a model pool.
type QuotaBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	RemainingPercent  int     `json:"remaining_percent"`
	ResetAt           string  `json:"reset_at,omitempty"`
	Synthetic         bool    `json:"synthetic,omitempty"`
}

// QuotaGroup represents a model pool's quota (e.g. gemini, third_party, argon).
type QuotaGroup struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Buckets []QuotaBucket `json:"buckets"`
}

// QuotaTier describes the account's subscription tier.
type QuotaTier struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Paid bool   `json:"paid"`
}

// QuotaSnapshot holds the observed remaining credits/quota for an account.
type QuotaSnapshot struct {
	ObservedAt          string       `json:"observed_at"`
	Tier                *QuotaTier   `json:"tier,omitempty"`
	Project             string       `json:"project,omitempty"`
	Groups              []QuotaGroup `json:"groups,omitempty"`
	Error               string       `json:"error,omitempty"`
	RefreshError        string       `json:"refresh_error,omitempty"`
	ReauthReq           bool         `json:"reauth_required,omitempty"`
	VerificationWarning bool         `json:"verification_warning,omitempty"`
}

// Profile is a persisted account snapshot stored under accounts/<name>.json.
type Profile struct {
	SchemaVersion  int            `json:"schema_version"`
	Name           string         `json:"name"`
	Email          string         `json:"email"`
	Fingerprint    string         `json:"fingerprint"`
	SavedAt        string         `json:"saved_at"`
	LastSwitchedAt string         `json:"last_switched_at,omitempty"`
	State          LiveState      `json:"state"`
	Quota          *QuotaSnapshot `json:"quota,omitempty"`
}

// AccountSummary is the public metadata returned when listing saved accounts.
type AccountSummary struct {
	Name           string         `json:"name"`
	Email          string         `json:"email"`
	Fingerprint    string         `json:"fingerprint"`
	SavedAt        string         `json:"saved_at"`
	LastSwitchedAt string         `json:"last_switched_at,omitempty"`
	Active         bool           `json:"active"`
	Quota          *QuotaSnapshot `json:"quota,omitempty"`
}

// ActiveStatus describes the currently signed-in account.
type ActiveStatus struct {
	SignedIn    bool           `json:"signed_in"`
	ProfileName string         `json:"profile_name,omitempty"`
	Email       string         `json:"email,omitempty"`
	Fingerprint string         `json:"fingerprint,omitempty"`
	Source      string         `json:"source,omitempty"`
	Quota       *QuotaSnapshot `json:"quota,omitempty"`
}

// SwitchResult reports the outcome of SwitchAccount.
type SwitchResult struct {
	SwitchedTo string `json:"switched_to"`
	Email      string `json:"email"`
	Restarted  bool   `json:"restarted"`
	RolledBack bool   `json:"rolled_back"`
	Warning    string `json:"warning,omitempty"`
}

// StoreIdentity describes the identity found in a single local store.
type StoreIdentity struct {
	Store       string `json:"store"`
	Path        string `json:"path,omitempty"`
	Email       string `json:"email,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	HasToken    bool   `json:"has_token"`
}

// DoctorReport summarizes store consistency across all 4 credential stores.
type DoctorReport struct {
	Healthy    bool            `json:"healthy"`
	Conflicts  []string        `json:"conflicts,omitempty"`
	Identities []StoreIdentity `json:"identities"`
}

// NormalizeProfileNameInput trims spaces and replaces internal whitespace with '-'.
func NormalizeProfileNameInput(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
			continue
		}
		b.WriteRune(r)
		prevDash = r == '-'
	}
	return strings.Trim(b.String(), "-_.")
}

var winReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// ValidateProfileName checks that name is safe for use as a profile filename.
func ValidateProfileName(name string) error {
	if name == "" || name == "." || name == ".." || utf8.RuneCountInString(name) > 64 {
		return fmt.Errorf("invalid profile name %q", name)
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return fmt.Errorf("invalid profile name %q", name)
	}
	baseUpper := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if winReservedNames[baseUpper] {
		return fmt.Errorf("invalid reserved profile name %q", name)
	}
	first := true
	for _, r := range name {
		if first {
			first = false
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return fmt.Errorf("invalid profile name %q", name)
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' && r != '-' {
			return fmt.Errorf("invalid profile name %q", name)
		}
	}
	return nil
}

// SanitizeProfileName converts an arbitrary string (such as an email) into a valid profile name.
func SanitizeProfileName(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexByte(s, '@'); idx > 0 {
		s = s[:idx]
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-_.")
	runes := []rune(out)
	if len(runes) > 64 {
		out = string(runes[:64])
	}
	if out == "" || ValidateProfileName(out) != nil {
		return "account"
	}
	return out
}

// IsValidEmail performs a lightweight local syntax check on an email address.
func IsValidEmail(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at != strings.LastIndexByte(s, '@') {
		return false
	}
	domain := s[at+1:]
	return len(domain) >= 3 && strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

// NormalizeEmail trims and lowercases an email address.
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// DecodeTokenPayload decodes plain JSON, base64 JSON, double-encoded JSON strings, or go-keyring-base64: payloads locally.
func DecodeTokenPayload(raw string) map[string]any {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	var inner string
	if json.Unmarshal([]byte(s), &inner) == nil && strings.TrimSpace(inner) != "" {
		s = strings.TrimSpace(inner)
	}
	if strings.HasPrefix(s, GoKeyringPrefix) {
		if dec, ok := decodeBase64Flexible(strings.TrimPrefix(s, GoKeyringPrefix)); ok {
			s = strings.TrimSpace(string(dec))
		}
	}
	var obj map[string]any
	if json.Unmarshal([]byte(s), &obj) == nil && obj != nil {
		return obj
	}
	if dec, ok := decodeBase64Flexible(s); ok {
		if json.Unmarshal(dec, &obj) == nil && obj != nil {
			return obj
		}
	}
	return nil
}

// ExtractEmail extracts a normalized email address from a token payload or JWT id_token locally.
func ExtractEmail(raw string) string {
	payload := DecodeTokenPayload(raw)
	if payload == nil {
		return ""
	}
	if email := findEmailInMap(payload, 0); email != "" {
		return email
	}
	return ""
}

func findEmailInMap(m map[string]any, depth int) string {
	if m == nil || depth > 3 {
		return ""
	}
	for _, k := range []string{"email", "user_email", "userEmail", "id_token_email", "account", "upn", "preferred_username"} {
		if v, ok := m[k].(string); ok && IsValidEmail(v) {
			return NormalizeEmail(v)
		}
	}
	for _, k := range []string{"id_token", "idToken"} {
		if jwt, ok := m[k].(string); ok {
			if email := extractEmailFromJWT(jwt); email != "" {
				return email
			}
		}
	}
	for _, k := range []string{"token", "credentials", "oauth", "auth", "user", "profile"} {
		if sub, ok := m[k].(map[string]any); ok {
			if email := findEmailInMap(sub, depth+1); email != "" {
				return email
			}
		}
	}
	return ""
}

func extractEmailFromJWT(jwt string) string {
	parts := strings.Split(strings.TrimSpace(jwt), ".")
	if len(parts) < 2 {
		return ""
	}
	dec, ok := decodeBase64Flexible(parts[1])
	if !ok {
		return ""
	}
	var claims map[string]any
	if json.Unmarshal(dec, &claims) != nil || claims == nil {
		return ""
	}
	if v, ok := claims["email"].(string); ok && IsValidEmail(v) {
		return NormalizeEmail(v)
	}
	return ""
}

// TokenFingerprint returns a SHA-256 hex digest of refresh_token (preferred), access_token, or raw.
func TokenFingerprint(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if payload := DecodeTokenPayload(s); payload != nil {
		if tok := findTokenString(payload, []string{"refresh_token", "refreshToken"}, 0); tok != "" {
			return sha256Hex(tok)
		}
		if tok := findTokenString(payload, []string{"access_token", "accessToken"}, 0); tok != "" {
			return sha256Hex(tok)
		}
	}
	return sha256Hex(s)
}

// HasUsableToken reports whether raw contains a non-empty token or credential payload.
func HasUsableToken(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || s == "{}" || s == "[]" || s == "null" || s == "false" || s == `""` {
		return false
	}
	if payload := DecodeTokenPayload(s); payload != nil {
		return findTokenString(payload, []string{
			"refresh_token", "refreshToken",
			"access_token", "accessToken",
			"id_token", "idToken",
		}, 0) != ""
	}
	return false
}

func findTokenString(m map[string]any, keys []string, depth int) string {
	if m == nil || depth > 3 {
		return ""
	}
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	for _, k := range []string{"token", "credentials", "oauth", "auth"} {
		if sub, ok := m[k].(map[string]any); ok {
			if tok := findTokenString(sub, keys, depth+1); tok != "" {
				return tok
			}
		}
	}
	return ""
}

func decodeBase64Flexible(s string) ([]byte, bool) {
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, true
		}
	}
	return nil, false
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ProtectState encrypts sensitive fields in LiveState (DPAPI on Windows, no-op on POSIX).
func ProtectState(in LiveState) (LiveState, error) {
	return transformState(in, ProtectSecret)
}

// UnprotectState decrypts sensitive fields in LiveState.
func UnprotectState(in LiveState) (LiveState, error) {
	return transformState(in, UnprotectSecret)
}

func transformState(in LiveState, fn func(string) (string, error)) (LiveState, error) {
	out := LiveState{
		AppStorage: in.AppStorage,
		UserScopes: in.UserScopes,
	}
	if in.Keyring != "" {
		v, err := fn(in.Keyring)
		if err != nil {
			return LiveState{}, err
		}
		out.Keyring = v
	}
	if in.UnifiedKeyring != "" {
		v, err := fn(in.UnifiedKeyring)
		if err != nil {
			return LiveState{}, err
		}
		out.UnifiedKeyring = v
	}
	if len(in.Files) > 0 {
		out.Files = make(map[string]string, len(in.Files))
		for k, v := range in.Files {
			tv, err := fn(v)
			if err != nil {
				return LiveState{}, err
			}
			out.Files[k] = tv
		}
	}
	if len(in.DBs) > 0 {
		out.DBs = make(map[string]map[string]string, len(in.DBs))
		for dbPath, kvs := range in.DBs {
			nextKVs := make(map[string]string, len(kvs))
			for k, v := range kvs {
				tv, err := fn(v)
				if err != nil {
					return LiveState{}, err
				}
				nextKVs[k] = tv
			}
			out.DBs[dbPath] = nextKVs
		}
	}
	return out, nil
}
