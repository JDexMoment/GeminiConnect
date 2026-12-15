package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	_ "modernc.org/sqlite"
)

// StoreLocator locates Antigravity's local token files, app_storage.json, and state.vscdb files.
type StoreLocator struct {
	HomeDir string
}

// NewStoreLocator creates a StoreLocator using AGY_HOME or os.UserHomeDir().
func NewStoreLocator(homeOverride string) *StoreLocator {
	return &StoreLocator{HomeDir: strings.TrimSpace(homeOverride)}
}

func (l *StoreLocator) home() string {
	if l != nil && l.HomeDir != "" {
		return l.HomeDir
	}
	if env := strings.TrimSpace(os.Getenv("AGY_HOME")); env != "" {
		return env
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// TokenFilePaths returns the 3 .gemini credential file paths.
func (l *StoreLocator) TokenFilePaths() map[string]string {
	h := l.home()
	if h == "" {
		return map[string]string{}
	}
	geminiDir := filepath.Join(h, ".gemini")
	return map[string]string{
		"cliToken":        filepath.Join(geminiDir, "antigravity-cli", "antigravity-oauth-token"),
		"standaloneToken": filepath.Join(geminiDir, "jetski-standalone-oauth-token"),
		"oauthCreds":      filepath.Join(geminiDir, "oauth_creds.json"),
	}
}

func (l *StoreLocator) appDataDirs() []string {
	h := l.home()
	var roots []string
	switch runtime.GOOS {
	case "darwin":
		if h != "" {
			roots = append(roots, filepath.Join(h, "Library", "Application Support"))
		}
	case "windows":
		if l != nil && l.HomeDir != "" {
			roots = append(roots, filepath.Join(l.HomeDir, "AppData", "Roaming"))
		} else {
			if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
				roots = append(roots, appData)
			} else if h != "" {
				roots = append(roots, filepath.Join(h, "AppData", "Roaming"))
			}
		}
	default:
		if h != "" {
			roots = append(roots, filepath.Join(h, ".config"))
		}
	}

	var dirs []string
	seen := make(map[string]bool)
	for _, r := range roots {
		for _, appName := range []string{"Antigravity", "Antigravity IDE"} {
			d := filepath.Join(r, appName)
			if !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

// AppStoragePaths returns existing app_storage.json paths.
func (l *StoreLocator) AppStoragePaths() []string {
	var out []string
	for _, d := range l.appDataDirs() {
		p := filepath.Join(d, "app_storage.json")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// ExistingAppDataDirs returns existing Antigravity application support directories.
func (l *StoreLocator) ExistingAppDataDirs() []string {
	var out []string
	for _, d := range l.appDataDirs() {
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// UnifiedSessionFlagPath returns the path to Antigravity's unified-session marker file.
func (l *StoreLocator) UnifiedSessionFlagPath() string {
	h := l.home()
	if h == "" {
		return ""
	}
	return filepath.Join(h, ".gemini", "antigravity-unified-session")
}

// UserScopePaths returns existing credential-user-scope paths across Antigravity app directories.
func (l *StoreLocator) UserScopePaths() []string {
	var out []string
	for _, d := range l.appDataDirs() {
		p := filepath.Join(d, "credential-user-scope")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// DBPaths returns existing state.vscdb paths.
func (l *StoreLocator) DBPaths() []string {
	var out []string
	for _, d := range l.appDataDirs() {
		p := filepath.Join(d, "User", "globalStorage", "state.vscdb")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

func openSQLite(dbPath string, readOnly bool) (*sql.DB, error) {
	p := filepath.ToSlash(dbPath)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(5000)")
	if readOnly {
		q.Set("mode", "ro")
	}
	u.RawQuery = q.Encode()

	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dbPath, err)
	}
	// Pin to 1 connection so PRAGMAs and transactions apply deterministically.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db, nil
}

// ReadDBAuth reads all DBAuthKeys present in ItemTable of dbPath.
func ReadDBAuth(dbPath string) (map[string]string, error) {
	db, err := openSQLite(dbPath, true)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	placeholders := make([]string, len(DBAuthKeys))
	args := make([]any, len(DBAuthKeys))
	for i, k := range DBAuthKeys {
		placeholders[i] = "?"
		args[i] = k
	}
	query := fmt.Sprintf("SELECT key, value FROM ItemTable WHERE key IN (%s)", strings.Join(placeholders, ","))
	rows, err := db.Query(query, args...)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("query ItemTable in %q: %w", dbPath, err)
	}
	defer rows.Close()

	res := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scan ItemTable row: %w", err)
		}
		res[k] = v
	}
	return res, rows.Err()
}

// WriteDBAuth transactionally updates or deletes DBAuthKeys in ItemTable of dbPath.
func WriteDBAuth(dbPath string, values map[string]string, clearMissing bool) error {
	db, err := openSQLite(dbPath, false)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite conn %q: %w", dbPath, err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin immediate sqlite tx %q: %w", dbPath, err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS ItemTable (key TEXT PRIMARY KEY, value TEXT)"); err != nil {
		return fmt.Errorf("ensure ItemTable in %q: %w", dbPath, err)
	}

	for _, k := range DBAuthKeys {
		if val, ok := values[k]; ok && val != "" {
			if _, err := conn.ExecContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)", k, val); err != nil {
				return fmt.Errorf("upsert key %q: %w", k, err)
			}
		} else if clearMissing {
			if _, err := conn.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", k); err != nil {
				return fmt.Errorf("delete key %q: %w", k, err)
			}
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit sqlite tx %q: %w", dbPath, err)
	}
	committed = true
	// Flush WAL back into main state.vscdb so snapshots/restarts see durable state.
	_, _ = conn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return nil
}

// ReadAppStorageKeys reads AppStorageKeys from app_storage.json.
func ReadAppStorageKeys(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	out := make(map[string]any)
	for _, k := range AppStorageKeys {
		if v, ok := data[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

// WriteAppStorageKeys updates AppStorageKeys in app_storage.json atomically.
func WriteAppStorageKeys(path string, values map[string]any, clearMissing bool) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var data map[string]any
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		data = make(map[string]any)
	} else {
		if err := json.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("parse %q: %w", path, err)
		}
		if data == nil {
			data = make(map[string]any)
		}
	}
	for _, k := range AppStorageKeys {
		if val, ok := values[k]; ok && val != nil {
			data[k] = val
		} else if clearMissing {
			delete(data, k)
		}
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return config.AtomicWriteFile(path, encoded, 0o600)
}

// StoreAccessIssue describes a single file or directory permission/access error.
type StoreAccessIssue struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// StoreAccessReport summarizes whether Antigravity profile stores and AgyConnect accounts dir are accessible.
type StoreAccessReport struct {
	Accessible bool               `json:"accessible"`
	Issues     []StoreAccessIssue `json:"issues,omitempty"`
}

func checkFileReadWrite(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

func checkDirWritable(dir string) error {
	if err := config.EnsureDir(dir, 0o700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".agy-perm-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

// CheckStoreAccess verifies read/write access to Antigravity profile files and the accounts directory.
func (m *Manager) CheckStoreAccess() StoreAccessReport {
	var issues []StoreAccessIssue

	if m.Paths != nil {
		accDir := m.Paths.AccountsDir()
		if err := checkDirWritable(accDir); err != nil {
			issues = append(issues, StoreAccessIssue{Path: accDir, Error: err.Error()})
		}
	}

	if m.Locator != nil {
		for _, dbPath := range m.Locator.DBPaths() {
			if err := checkFileReadWrite(dbPath); err != nil {
				issues = append(issues, StoreAccessIssue{Path: dbPath, Error: err.Error()})
			}
			if err := checkDirWritable(filepath.Dir(dbPath)); err != nil {
				issues = append(issues, StoreAccessIssue{Path: filepath.Dir(dbPath), Error: err.Error()})
			}
			for _, suffix := range []string{"-wal", "-shm"} {
				sidecar := dbPath + suffix
				if _, err := os.Stat(sidecar); err == nil {
					if rwErr := checkFileReadWrite(sidecar); rwErr != nil {
						issues = append(issues, StoreAccessIssue{Path: sidecar, Error: rwErr.Error()})
					}
				}
			}
		}
		for _, appPath := range m.Locator.AppStoragePaths() {
			if err := checkFileReadWrite(appPath); err != nil {
				issues = append(issues, StoreAccessIssue{Path: appPath, Error: err.Error()})
			}
		}
		for _, scopePath := range m.Locator.UserScopePaths() {
			if err := checkFileReadWrite(scopePath); err != nil {
				issues = append(issues, StoreAccessIssue{Path: scopePath, Error: err.Error()})
			}
		}
		if flagPath := m.Locator.UnifiedSessionFlagPath(); flagPath != "" {
			if _, err := os.Stat(flagPath); err == nil {
				if rwErr := checkFileReadWrite(flagPath); rwErr != nil {
					issues = append(issues, StoreAccessIssue{Path: flagPath, Error: rwErr.Error()})
				}
			} else if !os.IsNotExist(err) {
				issues = append(issues, StoreAccessIssue{Path: flagPath, Error: err.Error()})
			}
		}
		for _, tokPath := range m.Locator.TokenFilePaths() {
			if _, err := os.Stat(tokPath); err == nil {
				if rwErr := checkFileReadWrite(tokPath); rwErr != nil {
					issues = append(issues, StoreAccessIssue{Path: tokPath, Error: rwErr.Error()})
				}
			} else if !os.IsNotExist(err) {
				issues = append(issues, StoreAccessIssue{Path: tokPath, Error: err.Error()})
			}
		}
	}

	return StoreAccessReport{
		Accessible: len(issues) == 0,
		Issues:     issues,
	}
}
