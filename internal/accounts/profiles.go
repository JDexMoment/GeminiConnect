package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

type profileWire struct {
	SchemaVersion  int                          `json:"schema_version"`
	Name           string                       `json:"name"`
	Email          string                       `json:"email"`
	Fingerprint    string                       `json:"fingerprint"`
	SavedAt        json.RawMessage              `json:"saved_at,omitempty"`
	LastSwitchedAt json.RawMessage              `json:"last_switched_at,omitempty"`
	Keyring        string                       `json:"keyring,omitempty"`
	UnifiedKeyring string                       `json:"unified_keyring,omitempty"`
	Files          map[string]string            `json:"files,omitempty"`
	DBs            map[string]map[string]string `json:"dbs,omitempty"`
	AppStorage     map[string]map[string]any    `json:"app_storage,omitempty"`
	UserScopes     map[string]string            `json:"user_scopes,omitempty"`
	State          *LiveState                   `json:"state,omitempty"`
	Quota          *QuotaSnapshot               `json:"quota,omitempty"`
}

// MarshalJSON serializes Profile with v1-compatible top-level credential keys.
func (p Profile) MarshalJSON() ([]byte, error) {
	savedRaw, _ := json.Marshal(p.SavedAt)
	var lastRaw json.RawMessage
	if p.LastSwitchedAt != "" {
		lastRaw, _ = json.Marshal(p.LastSwitchedAt)
	}
	w := profileWire{
		SchemaVersion:  p.SchemaVersion,
		Name:           p.Name,
		Email:          p.Email,
		Fingerprint:    p.Fingerprint,
		SavedAt:        savedRaw,
		LastSwitchedAt: lastRaw,
		Keyring:        p.State.Keyring,
		UnifiedKeyring: p.State.UnifiedKeyring,
		Files:          p.State.Files,
		DBs:            p.State.DBs,
		AppStorage:     p.State.AppStorage,
		UserScopes:     p.State.UserScopes,
		Quota:          p.Quota,
	}
	return json.Marshal(w)
}

// UnmarshalJSON decodes both v1 top-level credential keys and nested state objects.
func (p *Profile) UnmarshalJSON(data []byte) error {
	var w profileWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	p.SchemaVersion = w.SchemaVersion
	p.Name = w.Name
	p.Email = w.Email
	p.Fingerprint = w.Fingerprint
	p.SavedAt = parseFlexTimeStr(w.SavedAt)
	p.LastSwitchedAt = parseFlexTimeStr(w.LastSwitchedAt)
	p.Quota = w.Quota
	if w.State != nil {
		p.State = *w.State
	} else {
		p.State = LiveState{
			Keyring:        w.Keyring,
			UnifiedKeyring: w.UnifiedKeyring,
			Files:          w.Files,
			DBs:            w.DBs,
			AppStorage:     w.AppStorage,
			UserScopes:     w.UserScopes,
		}
	}
	return nil
}

func parseFlexTimeStr(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil && f > 0 {
		return time.Unix(int64(f), 0).UTC().Format(time.RFC3339)
	}
	return strings.Trim(string(raw), `"`)
}

func (m *Manager) profilePath(name string) (string, error) {
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid profile name %q", name)
	}
	if err := ValidateProfileName(name); err != nil {
		return "", err
	}
	baseDir, err := filepath.Abs(m.Paths.AccountsDir())
	if err != nil {
		return "", err
	}
	prefix := baseDir
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	target := filepath.Clean(filepath.Join(baseDir, name+".json"))
	if !strings.HasPrefix(target, prefix) {
		return "", fmt.Errorf("invalid profile path for %q", name)
	}
	if info, lerr := os.Lstat(target); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("refusing symlink profile path %q", target)
	}
	return target, nil
}

func (m *Manager) saveProfile(prof *Profile) error {
	p, err := m.profilePath(prof.Name)
	if err != nil {
		return err
	}
	if err := config.EnsureDir(m.Paths.AccountsDir(), 0o700); err != nil {
		return err
	}
	protected, err := ProtectState(prof.State)
	if err != nil {
		return fmt.Errorf("protect profile state: %w", err)
	}
	cp := *prof
	cp.State = protected
	data, err := json.MarshalIndent(&cp, "", "  ")
	if err != nil {
		return err
	}
	m.fileMu.Lock()
	defer m.fileMu.Unlock()
	return config.AtomicWriteFile(p, data, 0o600)
}

func (m *Manager) loadProfile(name string) (*Profile, error) {
	m.fileMu.RLock()
	defer m.fileMu.RUnlock()
	return m.loadProfileUnlocked(name)
}

func (m *Manager) loadProfileUnlocked(name string) (*Profile, error) {
	p, err := m.profilePath(name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var prof Profile
	if err := json.Unmarshal(raw, &prof); err != nil {
		return nil, err
	}
	if prof.Name == "" {
		prof.Name = name
	}
	plain, err := UnprotectState(prof.State)
	if err != nil {
		return nil, fmt.Errorf("unprotect profile state: %w", err)
	}
	prof.State = plain
	return &prof, nil
}

func (m *Manager) loadAllProfiles() ([]*Profile, error) {
	m.fileMu.RLock()
	defer m.fileMu.RUnlock()
	entries, err := os.ReadDir(m.Paths.AccountsDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []*Profile
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".json")
		if ValidateProfileName(name) != nil {
			continue
		}
		if p, err := m.loadProfileUnlocked(name); err == nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *Manager) disambiguateName(base, email string) string {
	profiles, _ := m.loadAllProfiles()
	taken := make(map[string]bool, len(profiles))
	for _, p := range profiles {
		if email != "" && NormalizeEmail(p.Email) == NormalizeEmail(email) {
			return p.Name
		}
		taken[strings.ToLower(p.Name)] = true
	}
	if !taken[strings.ToLower(base)] {
		return base
	}
	baseRunes := []rune(base)
	for i := 2; i < 1000; i++ {
		suffix := "-" + strconv.Itoa(i)
		maxBase := 64 - utf8.RuneCountInString(suffix)
		prefix := base
		if len(baseRunes) > maxBase {
			prefix = strings.TrimRight(string(baseRunes[:maxBase]), "-_.")
		}
		cand := prefix + suffix
		if !taken[strings.ToLower(cand)] {
			return cand
		}
	}
	suffix := fmt.Sprintf("-%d", time.Now().Unix())
	maxBase := 64 - utf8.RuneCountInString(suffix)
	prefix := base
	if len(baseRunes) > maxBase && maxBase > 0 {
		prefix = strings.TrimRight(string(baseRunes[:maxBase]), "-_.")
	}
	return prefix + suffix
}
