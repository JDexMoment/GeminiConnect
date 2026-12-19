//go:build !windows

package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func installShimBinary(exePath, shimPath string) error {
	if target, err := os.Readlink(shimPath); err == nil && target == exePath {
		if info, statErr := os.Stat(shimPath); statErr == nil && !info.IsDir() {
			return nil
		}
	}
	dir := filepath.Dir(shimPath)
	tmp, err := os.CreateTemp(dir, ".agy-link-*")
	if err == nil {
		tmpName := tmp.Name()
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		if symErr := os.Symlink(exePath, tmpName); symErr == nil {
			if renErr := os.Rename(tmpName, shimPath); renErr == nil {
				return nil
			}
			_ = os.Remove(tmpName)
		}
	}
	return copyExecutableAtomic(exePath, shimPath)
}

func ensureShimPathInShell(shimsDir string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	posixBlock := renderPOSIXShimBlock(home, shimsDir)
	fishBlock := renderFishShimBlock(home, shimsDir)

	var updated []string
	for _, rc := range targetPOSIXRCFiles(home) {
		changed, err := upsertGuardedBlock(rc, posixBlock, true)
		if err != nil {
			return updated, err
		}
		if changed {
			updated = append(updated, rc)
		}
	}

	fishDir := filepath.Join(home, ".config", "fish")
	fishCfg := filepath.Join(fishDir, "config.fish")
	if _, statErr := os.Stat(fishDir); statErr == nil {
		changed, err := upsertGuardedBlock(fishCfg, fishBlock, true)
		if err != nil {
			return updated, err
		}
		if changed {
			updated = append(updated, fishCfg)
		}
	}
	return updated, nil
}

func removeShimPathFromShell(_ string) error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".bashrc"),
		filepath.Join(home, ".bash_profile"),
		filepath.Join(home, ".profile"),
		filepath.Join(home, ".config", "fish", "config.fish"),
	}
	for _, rc := range candidates {
		if _, err := os.Stat(rc); os.IsNotExist(err) {
			continue
		}
		if _, err := upsertGuardedBlock(rc, "", false); err != nil {
			return err
		}
	}
	return nil
}

func targetPOSIXRCFiles(home string) []string {
	candidates := []string{
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".bashrc"),
		filepath.Join(home, ".bash_profile"),
		filepath.Join(home, ".profile"),
	}
	var out []string
	seen := make(map[string]bool)
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
			seen[p] = true
		}
	}
	if runtime.GOOS == "darwin" {
		zshrc := filepath.Join(home, ".zshrc")
		if !seen[zshrc] {
			out = append(out, zshrc)
		}
	} else if len(out) == 0 {
		out = append(out, filepath.Join(home, ".bashrc"))
	}
	return out
}

func renderPOSIXShimBlock(home, shimsDir string) string {
	pathVal := shellHomeExpr(home, shimsDir)
	return fmt.Sprintf("%s\nexport PATH=%s\n%s\n", shimMarkerStart, quotePOSIXPathPrepend(pathVal), shimMarkerEnd)
}

func renderFishShimBlock(home, shimsDir string) string {
	pathVal := shellHomeExpr(home, shimsDir)
	return fmt.Sprintf("%s\nfish_add_path -p %s\n%s\n", shimMarkerStart, quoteDoubleShellKeepHome(pathVal), shimMarkerEnd)
}

func shellHomeExpr(home, target string) string {
	cleanHome := filepath.Clean(home)
	cleanTarget := filepath.Clean(target)
	if rel, err := filepath.Rel(cleanHome, cleanTarget); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return "$HOME/" + filepath.ToSlash(rel)
	}
	return cleanTarget
}

func quoteDoubleShellKeepHome(pathVal string) string {
	const homePrefix = "$HOME/"
	hasHomePrefix := strings.HasPrefix(pathVal, homePrefix)
	body := pathVal
	if hasHomePrefix {
		body = strings.TrimPrefix(pathVal, homePrefix)
	}
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`$`, `\$`,
		"`", "\\`",
	)
	escaped := replacer.Replace(body)
	if hasHomePrefix {
		return `"` + homePrefix + escaped + `"`
	}
	return `"` + escaped + `"`
}

func quotePOSIXPathPrepend(pathVal string) string {
	quoted := quoteDoubleShellKeepHome(pathVal)
	return quoted[:len(quoted)-1] + `:$PATH"`
}

func upsertGuardedBlock(rcPath, block string, add bool) (bool, error) {
	writePath := rcPath
	perm := os.FileMode(0o644)
	if linfo, lerr := os.Lstat(rcPath); lerr == nil {
		if linfo.Mode()&os.ModeSymlink != 0 {
			resolved, symErr := filepath.EvalSymlinks(rcPath)
			if symErr != nil || resolved == "" {
				return false, fmt.Errorf("symlink target for %q is unavailable: %w", rcPath, symErr)
			}
			writePath = resolved
			if info, statErr := os.Stat(writePath); statErr == nil {
				perm = info.Mode().Perm()
			}
		} else {
			perm = linfo.Mode().Perm()
		}
	}
	rawBytes, err := os.ReadFile(writePath)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read %q: %w", rcPath, err)
	}
	orig := string(rawBytes)
	stripped := stripGuardedBlock(orig)
	var next string
	if !add {
		next = stripped
	} else {
		trimmed := strings.TrimRight(stripped, "\n")
		if trimmed == "" {
			next = block
		} else {
			next = trimmed + "\n\n" + block
		}
	}
	if next == orig {
		return false, nil
	}
	if !add && os.IsNotExist(err) {
		return false, nil
	}
	if err := config.AtomicWriteFile(writePath, []byte(next), perm); err != nil {
		return false, err
	}
	return true, nil
}

func stripGuardedBlock(content string) string {
	startIdx := strings.Index(content, shimMarkerStart)
	if startIdx < 0 {
		return content
	}
	rest := content[startIdx+len(shimMarkerStart):]
	endRel := strings.Index(rest, shimMarkerEnd)
	if endRel < 0 {
		return content
	}
	endIdx := startIdx + len(shimMarkerStart) + endRel + len(shimMarkerEnd)
	if endIdx < len(content) && content[endIdx] == '\r' {
		endIdx++
	}
	if endIdx < len(content) && content[endIdx] == '\n' {
		endIdx++
	}
	before := strings.TrimRight(content[:startIdx], "\n")
	after := strings.TrimLeft(content[endIdx:], "\n")
	switch {
	case before == "" && after == "":
		return ""
	case before == "":
		return after
	case after == "":
		return before + "\n"
	default:
		return before + "\n\n" + after
	}
}
