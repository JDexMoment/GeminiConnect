package launcher

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func TestFindRealAgyCLISkipsShimAndSelf(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGY_CLI_REAL_PATH", "")

	paths, err := config.ResolvePaths(filepath.Join(home, ".config", "agy-proxy"))
	if err != nil {
		t.Fatal(err)
	}
	if err := config.EnsureDir(paths.ShimsDir(), 0o755); err != nil {
		t.Fatal(err)
	}

	name := "agy"
	if runtime.GOOS == "windows" {
		name = "agy.exe"
	}

	// Put a shim in ShimsDir and a real binary in a separate bin dir.
	if err := os.WriteFile(filepath.Join(paths.ShimsDir(), name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	realDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realBin := filepath.Join(realDir, name)
	if err := os.WriteFile(realBin, []byte("#!/bin/sh\necho real\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", paths.ShimsDir()+string(os.PathListSeparator)+realDir)
	got := FindRealAgyCLI(paths)
	if got != realBin {
		t.Fatalf("FindRealAgyCLI() = %q, want %q", got, realBin)
	}
}

func TestInstallAndUninstallAgyShimUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX rc file test")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AGY_PROXY_DIR", "")
	t.Setenv("AGY_SKIP_SHIM_AUTOINSTALL", "")

	// Seed an existing .zshrc with ~/.local/bin already in PATH, plus fish config.
	zshrc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(zshrc, []byte("export PATH=\"$HOME/.local/bin:$PATH\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fishDir := filepath.Join(home, ".config", "fish")
	if err := os.MkdirAll(fishDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fishCfg := filepath.Join(fishDir, "config.fish")
	if err := os.WriteFile(fishCfg, []byte("set -g fish_greeting\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fakeExe := filepath.Join(home, "agyconnect")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	paths, err := config.ResolvePaths("")
	if err != nil {
		t.Fatal(err)
	}

	st, err := InstallAgyShim(paths, fakeExe)
	if err != nil {
		t.Fatalf("InstallAgyShim: %v", err)
	}
	if !st.Installed || st.Disabled {
		t.Fatalf("unexpected shim status after install: %+v", st)
	}

	target, err := os.Readlink(paths.ShimPath())
	if err != nil {
		t.Fatalf("expected symlink at %s: %v", paths.ShimPath(), err)
	}
	resolvedExe, _ := filepath.EvalSymlinks(fakeExe)
	if target != resolvedExe && target != fakeExe {
		t.Fatalf("symlink target = %q, want %q", target, resolvedExe)
	}

	zshBytes, err := os.ReadFile(zshrc)
	if err != nil {
		t.Fatal(err)
	}
	zshText := string(zshBytes)
	localIdx := strings.Index(zshText, ".local/bin")
	shimIdx := strings.Index(zshText, shimMarkerStart)
	if shimIdx < 0 || shimIdx < localIdx {
		t.Fatalf("expected shim block after .local/bin in .zshrc, got:\n%s", zshText)
	}

	fishBytes, err := os.ReadFile(fishCfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fishBytes), "fish_add_path -p") {
		t.Fatalf("expected fish_add_path in config.fish, got:\n%s", string(fishBytes))
	}

	// Idempotent second install should report no RC file rewrites.
	st2, err := InstallAgyShim(paths, fakeExe)
	if err != nil {
		t.Fatalf("second InstallAgyShim: %v", err)
	}
	if len(st2.RCFiles) != 0 {
		t.Fatalf("expected idempotent second install with 0 RC updates, got %v", st2.RCFiles)
	}

	if err := UninstallAgyShim(paths); err != nil {
		t.Fatalf("UninstallAgyShim: %v", err)
	}
	if _, err := os.Stat(paths.ShimPath()); !os.IsNotExist(err) {
		t.Fatalf("expected shim binary removed, stat err=%v", err)
	}
	if !IsShimDisabled(paths) {
		t.Fatal("expected .shim_disabled marker after uninstall")
	}

	zshAfter, _ := os.ReadFile(zshrc)
	if strings.Contains(string(zshAfter), shimMarkerStart) || !strings.Contains(string(zshAfter), ".local/bin") {
		t.Fatalf("unexpected .zshrc after uninstall:\n%s", string(zshAfter))
	}

	// EnsureAgyShimAuto must respect .shim_disabled.
	EnsureAgyShimAuto(paths, fakeExe)
	if _, err := os.Stat(paths.ShimPath()); !os.IsNotExist(err) {
		t.Fatal("EnsureAgyShimAuto recreated shim despite .shim_disabled")
	}
}

func TestInstallAgyShimPreservesSymlinkAndPermUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink/mode test")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AGY_PROXY_DIR", "")
	t.Setenv("AGY_SKIP_SHIM_AUTOINSTALL", "")

	targetRC := filepath.Join(home, "dotfiles", "zshrc")
	if err := os.MkdirAll(filepath.Dir(targetRC), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetRC, []byte("export FOO=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	zshrc := filepath.Join(home, ".zshrc")
	if err := os.Symlink(targetRC, zshrc); err != nil {
		t.Fatal(err)
	}

	fakeExe := filepath.Join(home, "agyconnect")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	paths, err := config.ResolvePaths("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallAgyShim(paths, fakeExe); err != nil {
		t.Fatalf("InstallAgyShim: %v", err)
	}

	if fi, err := os.Lstat(zshrc); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected .zshrc to remain a symlink, err=%v mode=%v", err, fi.Mode())
	}
	if fi, err := os.Stat(targetRC); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("expected target rc mode 0600 preserved, err=%v mode=%o", err, fi.Mode().Perm())
	}
	body, err := os.ReadFile(targetRC)
	if err != nil || !strings.Contains(string(body), shimMarkerStart) {
		t.Fatalf("expected shim block written to symlink target, err=%v body=%q", err, string(body))
	}
}
