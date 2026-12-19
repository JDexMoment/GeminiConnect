package launcher

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

const (
	shimMarkerStart = "# >>> AgyConnect agy CLI shim >>>"
	shimMarkerEnd   = "# <<< AgyConnect agy CLI shim <<<"
)

// ShimStatusInfo describes the installation and PATH state of the transparent agy CLI shim.
type ShimStatusInfo struct {
	Installed   bool     `json:"installed"`
	InPath      bool     `json:"in_path"`
	Disabled    bool     `json:"disabled"`
	ShimPath    string   `json:"shim_path"`
	ShimsDir    string   `json:"shims_dir"`
	RealAgyPath string   `json:"real_agy_path,omitempty"`
	RCFiles     []string `json:"rc_files,omitempty"`
}

// IsShimDisabled reports whether the user explicitly uninstalled the agy CLI shim.
func IsShimDisabled(paths *config.Paths) bool {
	if paths == nil || paths.BaseDir == "" {
		return false
	}
	_, err := os.Stat(paths.ShimDisabledFile())
	return err == nil
}

// FindRealAgyCLI locates the genuine Antigravity CLI binary while skipping AgyConnect's shim and executable.
func FindRealAgyCLI(paths *config.Paths) string {
	selfExe, _ := os.Executable()
	arg0 := ""
	if len(os.Args) > 0 {
		arg0 = os.Args[0]
	}

	if override := strings.TrimSpace(os.Getenv("AGY_CLI_REAL_PATH")); override != "" {
		if isValidRealAgyCandidate(override, paths, selfExe, arg0) {
			return override
		}
	}

	names := []string{"agy"}
	if runtime.GOOS == "windows" {
		names = []string{"agy.exe"}
	}

	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir = strings.TrimSpace(dir)
		if dir == "" || isSameDir(dir, shimsDirFor(paths)) {
			continue
		}
		for _, name := range names {
			cand := filepath.Join(dir, name)
			if isValidRealAgyCandidate(cand, paths, selfExe, arg0) {
				return cand
			}
		}
	}

	for _, cand := range fallbackRealAgyCandidates() {
		if isValidRealAgyCandidate(cand, paths, selfExe, arg0) {
			return cand
		}
	}
	return ""
}

func shimsDirFor(paths *config.Paths) string {
	if paths == nil {
		return ""
	}
	return paths.ShimsDir()
}

func fallbackRealAgyCandidates() []string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		var out []string
		if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" {
			out = append(out, filepath.Join(localApp, "agy", "bin", "agy.exe"))
		}
		if home != "" {
			out = append(out, filepath.Join(home, ".local", "bin", "agy.exe"))
		}
		return out
	}
	var out []string
	if home != "" {
		out = append(out, filepath.Join(home, ".local", "bin", "agy"))
	}
	out = append(out, "/usr/local/bin/agy", "/opt/homebrew/bin/agy", "/usr/bin/agy")
	return out
}

func isValidRealAgyCandidate(cand string, paths *config.Paths, selfExe, arg0 string) bool {
	if strings.TrimSpace(cand) == "" {
		return false
	}
	info, err := os.Stat(cand)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		return false
	}
	if paths != nil && isSameDir(filepath.Dir(cand), paths.ShimsDir()) {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(cand); err == nil {
		if paths != nil && isSameDir(filepath.Dir(resolved), paths.ShimsDir()) {
			return false
		}
		if rInfo, rErr := os.Stat(resolved); rErr == nil {
			info = rInfo
		}
	}
	for _, selfRef := range []string{selfExe, arg0} {
		if strings.TrimSpace(selfRef) == "" {
			continue
		}
		if selfInfo, sErr := os.Stat(selfRef); sErr == nil && os.SameFile(info, selfInfo) {
			return false
		}
	}
	return true
}

func isSameDir(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		if strings.EqualFold(ca, cb) {
			return true
		}
	} else if ca == cb {
		return true
	}
	if ra, err := filepath.EvalSymlinks(ca); err == nil {
		ca = ra
	}
	if rb, err := filepath.EvalSymlinks(cb); err == nil {
		cb = rb
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// ShimStatus inspects the current installation and PATH status of the agy CLI shim.
func ShimStatus(paths *config.Paths) ShimStatusInfo {
	if paths == nil {
		return ShimStatusInfo{}
	}
	shimPath := paths.ShimPath()
	shimsDir := paths.ShimsDir()
	installed := false
	if info, err := os.Stat(shimPath); err == nil && !info.IsDir() {
		if runtime.GOOS == "windows" || info.Mode()&0o111 != 0 {
			installed = true
		}
	}
	realAgy := FindRealAgyCLI(paths)
	inPath := isShimsDirPrecedingRealAgy(shimsDir, realAgy)
	return ShimStatusInfo{
		Installed:   installed,
		InPath:      inPath,
		Disabled:    IsShimDisabled(paths),
		ShimPath:    shimPath,
		ShimsDir:    shimsDir,
		RealAgyPath: realAgy,
	}
}

func isShimsDirPrecedingRealAgy(shimsDir, realAgy string) bool {
	if strings.TrimSpace(shimsDir) == "" {
		return false
	}
	shimsIdx := -1
	realIdx := -1
	realDir := ""
	if realAgy != "" {
		realDir = filepath.Dir(realAgy)
	}
	for i, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if shimsIdx < 0 && isSameDir(dir, shimsDir) {
			shimsIdx = i
		}
		if realDir != "" && realIdx < 0 && isSameDir(dir, realDir) {
			realIdx = i
		}
	}
	if shimsIdx < 0 {
		return false
	}
	return realIdx < 0 || shimsIdx < realIdx
}

// InstallAgyShim installs the transparent agy wrapper in ShimsDir and registers ShimsDir in PATH.
func InstallAgyShim(paths *config.Paths, exePath string) (ShimStatusInfo, error) {
	if paths == nil || paths.BaseDir == "" {
		return ShimStatusInfo{}, fmt.Errorf("paths unavailable")
	}
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return ShimStatusInfo{}, fmt.Errorf("resolve executable: %w", err)
		}
	}
	if abs, err := filepath.Abs(exePath); err == nil {
		exePath = abs
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	_ = os.Remove(paths.ShimDisabledFile())
	if err := config.EnsureDir(paths.ShimsDir(), 0o755); err != nil {
		return ShimStatusInfo{}, err
	}
	if err := installShimBinary(exePath, paths.ShimPath()); err != nil {
		return ShimStatusInfo{}, err
	}
	rcFiles, err := ensureShimPathInShell(paths.ShimsDir())
	if err != nil {
		return ShimStatusInfo{}, err
	}
	st := ShimStatus(paths)
	st.RCFiles = rcFiles
	return st, nil
}

// UninstallAgyShim removes the agy shim, unregisters ShimsDir from PATH, and records .shim_disabled.
func UninstallAgyShim(paths *config.Paths) error {
	if paths == nil || paths.BaseDir == "" {
		return fmt.Errorf("paths unavailable")
	}
	if err := os.Remove(paths.ShimPath()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove shim binary: %w", err)
	}
	if entries, err := os.ReadDir(paths.ShimsDir()); err == nil && len(entries) == 0 {
		_ = os.Remove(paths.ShimsDir())
	}
	if err := removeShimPathFromShell(paths.ShimsDir()); err != nil {
		return err
	}
	return config.AtomicWriteFile(paths.ShimDisabledFile(), []byte("disabled\n"), 0o600)
}

// EnsureAgyShimAuto ensures the agy shim is installed for the default profile unless disabled.
func EnsureAgyShimAuto(paths *config.Paths, exePath string) {
	if paths == nil || os.Getenv("AGY_SKIP_SHIM_AUTOINSTALL") == "1" {
		return
	}
	if IsShimDisabled(paths) || !isDefaultProfilePaths(paths) {
		return
	}
	if runtime.GOOS == "darwin" && isTemporaryMountPath(exePath) {
		return
	}
	if _, err := InstallAgyShim(paths, exePath); err != nil {
		config.LogInfo("launcher", "auto-install agy shim skipped: %v", err)
	}
}

func isDefaultProfilePaths(paths *config.Paths) bool {
	if paths == nil || paths.BaseDir == "" || strings.TrimSpace(os.Getenv("AGY_PROXY_DIR")) != "" {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	defDir := filepath.Join(home, ".config", "agy-proxy")
	return isSameDir(paths.BaseDir, defDir)
}

func copyExecutableAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %q: %w", src, err)
	}
	defer in.Close()

	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".agy-shim-*")
	if err != nil {
		return fmt.Errorf("create temp shim: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("copy shim binary: %w", err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod shim binary: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp shim: %w", err)
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return fmt.Errorf("install shim binary: %w", err)
	}
	cleanup = false
	return nil
}
