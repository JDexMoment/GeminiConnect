//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsWindowsAntigravityExe(t *testing.T) {
	for _, exe := range []string{"Antigravity.exe", "antigravity.exe", "Antigravity IDE.exe", "antigravity ide.exe"} {
		if !isWindowsAntigravityExe(exe) {
			t.Fatalf("expected isWindowsAntigravityExe(%q) = true", exe)
		}
	}
	for _, exe := range []string{"", "code.exe", "AntigravityHelper.exe"} {
		if isWindowsAntigravityExe(exe) {
			t.Fatalf("expected isWindowsAntigravityExe(%q) = false", exe)
		}
	}
}

func TestFindAntigravityApp_SupportsIDEExecutable(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGY_APP_PATH", "")
	t.Setenv("PATH", tmp)
	t.Setenv("LOCALAPPDATA", tmp)
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")

	ideExe := filepath.Join(tmp, "Programs", "Antigravity IDE", "Antigravity IDE.exe")
	if err := os.MkdirAll(filepath.Dir(ideExe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ideExe, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := FindAntigravityApp(); got != ideExe {
		t.Fatalf("FindAntigravityApp() = %q, want %q", got, ideExe)
	}
}
