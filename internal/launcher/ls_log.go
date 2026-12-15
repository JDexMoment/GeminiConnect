package launcher

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxLSLogReadBytes = 256 * 1024

// LSLogSummary summarizes recent critical events and errors found in Antigravity's language_server.log.
type LSLogSummary struct {
	Path                      string `json:"path,omitempty"`
	Found                     bool   `json:"found"`
	NotLoggedIn               bool   `json:"not_logged_in,omitempty"`
	UnsupportedLocation       bool   `json:"unsupported_location,omitempty"`
	AccountLocationRestricted bool   `json:"account_location_restricted,omitempty"`
	SocketBlocked10013        bool   `json:"socket_blocked_10013,omitempty"`
	Unauthorized401           bool   `json:"unauthorized_401,omitempty"`
	NotFound404               bool   `json:"not_found_404,omitempty"`
	SafetyFiltered            bool   `json:"safety_filtered,omitempty"`
	Overloaded503             bool   `json:"overloaded_503,omitempty"`
	Quota429                  bool   `json:"quota_429,omitempty"`
	ServerError500            bool   `json:"server_error_500,omitempty"`
	WebChannelDrops           int    `json:"webchannel_drops,omitempty"`
	WebChannelUnrecovered     int    `json:"webchannel_unrecovered,omitempty"`
	WebChannelReconnected     bool   `json:"webchannel_reconnected,omitempty"`
	RestartCount              int    `json:"restart_count,omitempty"`
	LastErrorLine             string `json:"last_error_line,omitempty"`
	IssueCode                 string `json:"issue_code,omitempty"`
	Summary                   string `json:"summary,omitempty"`
	Suggestion                string `json:"suggestion,omitempty"`
}

// FindAntigravityLSLogPath returns the first existing Antigravity language_server.log path
// for the current OS, or "" if none is found.
func FindAntigravityLSLogPath() string {
	for _, cand := range antigravityLSLogCandidates() {
		if cand == "" {
			continue
		}
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	return ""
}

func antigravityLSLogCandidates() []string {
	home, _ := os.UserHomeDir()
	appNames := []string{"Antigravity", "Antigravity IDE"}
	switch runtime.GOOS {
	case "darwin":
		if home == "" {
			return nil
		}
		var out []string
		for _, appName := range appNames {
			out = append(out, filepath.Join(home, "Library", "Logs", appName, "language_server.log"))
		}
		return out
	case "windows":
		var out []string
		var bases []string
		if appData := os.Getenv("APPDATA"); appData != "" {
			bases = append(bases, appData)
		} else if home != "" {
			bases = append(bases, filepath.Join(home, "AppData", "Roaming"))
		}
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			bases = append(bases, localAppData)
		}
		for _, base := range bases {
			for _, appName := range appNames {
				out = append(out, filepath.Join(base, appName, "logs", "language_server.log"))
			}
		}
		return out
	default:
		if home == "" {
			return nil
		}
		var out []string
		for _, appName := range appNames {
			out = append(out, filepath.Join(home, ".config", appName, "logs", "language_server.log"))
		}
		return out
	}
}

// TailAntigravityLSLog reads up to maxLines most recent lines from language_server.log.
func TailAntigravityLSLog(path string, maxLines int) ([]string, error) {
	if path == "" {
		path = FindAntigravityLSLogPath()
	}
	if path == "" {
		return nil, os.ErrNotExist
	}
	if maxLines <= 0 {
		maxLines = 200
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	seeked := false
	if info, err := f.Stat(); err == nil && info.Size() > maxLSLogReadBytes {
		if _, err := f.Seek(-maxLSLogReadBytes, io.SeekEnd); err == nil {
			seeked = true
		}
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	text := strings.TrimRight(string(raw), "\r\n")
	if text == "" {
		return nil, nil
	}
	lines := strings.Split(text, "\n")
	if seeked && len(lines) > 1 {
		// Drop the first line when seeking mid-file so we don't return a partial line.
		lines = lines[1:]
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, nil
}

// ReadAppendedAntigravityLSLog incrementally reads only complete lines appended after *offset.
// On the first call (*offset < 0), it initializes *offset to the current file size and returns nil
// so historical entries are not reprocessed. If the file shrinks (rotation/truncation), *offset resets to 0.
func ReadAppendedAntigravityLSLog(path string, offset *int64) ([]string, error) {
	if offset == nil {
		return nil, os.ErrInvalid
	}
	if path == "" {
		path = FindAntigravityLSLogPath()
	}
	if path == "" {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if *offset < 0 {
		*offset = size
		return nil, nil
	}
	if size < *offset {
		*offset = 0
	}
	if size == *offset {
		return nil, nil
	}
	if size-*offset > maxLSLogReadBytes {
		*offset = size - maxLSLogReadBytes
	}
	if _, err := f.Seek(*offset, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxLSLogReadBytes))
	if err != nil {
		return nil, err
	}
	lastNL := strings.LastIndexByte(string(raw), '\n')
	if lastNL < 0 {
		// Wait until a complete line is flushed.
		return nil, nil
	}
	*offset += int64(lastNL + 1)
	text := strings.TrimRight(string(raw[:lastNL+1]), "\r\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}
