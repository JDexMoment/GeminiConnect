//go:build linux

package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func TestLinuxServiceLifecycleSystemdAndXDG(t *testing.T) {
	dir := t.TempDir()
	paths, err := config.ResolvePaths(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}

	cfg := linuxServicePathsConfig{
		isRoot:        false,
		unitPath:      filepath.Join(dir, "systemd", "agy-proxy.service"),
		legacyUnit:    filepath.Join(dir, "systemd", "agy-proxy-watch.service"),
		autostartPath: filepath.Join(dir, "autostart", "agyconnect.desktop"),
	}

	if st := serviceStatusLinux(cfg, true); st.Installed || st.Enabled || st.Kind != "systemd-user" {
		t.Fatalf("initial systemd status = %+v", st)
	}

	var calls [][]string
	run := func(args ...string) error {
		calls = append(calls, args)
		return nil
	}

	if err := enableServiceLinux(cfg, paths, "/usr/local/bin/agyconnect", true, run); err != nil {
		t.Fatalf("enableServiceLinux systemd: %v", err)
	}
	if st := serviceStatusLinux(cfg, true); !st.Installed || !st.Enabled {
		t.Fatalf("after enable systemd status = %+v", st)
	}
	unitData, err := os.ReadFile(cfg.unitPath)
	if err != nil {
		t.Fatalf("read unit: %v", err)
	}
	if !strings.Contains(string(unitData), "watch --dir") {
		t.Fatalf("unexpected unit content:\n%s", string(unitData))
	}

	if err := disableServiceLinux(cfg, true, run); err != nil {
		t.Fatalf("disableServiceLinux systemd: %v", err)
	}
	if st := serviceStatusLinux(cfg, true); !st.Installed || st.Enabled {
		t.Fatalf("after disable systemd status = %+v", st)
	}
	if len(calls) < 2 {
		t.Fatalf("expected systemctl calls, got %v", calls)
	}

	// XDG autostart fallback when systemctl is absent.
	if err := enableServiceLinux(cfg, paths, "/usr/local/bin/agyconnect", false, nil); err != nil {
		t.Fatalf("enableServiceLinux xdg: %v", err)
	}
	if st := serviceStatusLinux(cfg, false); st.Kind != "xdg-autostart" || !st.Installed || !st.Enabled {
		t.Fatalf("after enable xdg status = %+v", st)
	}
	if err := disableServiceLinux(cfg, false, nil); err != nil {
		t.Fatalf("disableServiceLinux xdg: %v", err)
	}
	if st := serviceStatusLinux(cfg, false); st.Kind != "xdg-autostart" || !st.Installed || st.Enabled {
		t.Fatalf("after disable xdg status = %+v", st)
	}

	// Failing systemctl should return error and remove incomplete unit file.
	errFail := enableServiceLinux(cfg, paths, "/usr/local/bin/agyconnect", true, func(args ...string) error {
		return errors.New("systemctl failed")
	})
	if errFail == nil {
		t.Fatal("expected enableServiceLinux to fail when systemctl fails")
	}
	if _, statErr := os.Stat(cfg.unitPath); !os.IsNotExist(statErr) {
		t.Fatal("expected unit file to be removed after failed systemctl")
	}

	// quoteDesktopExec must escape % as %%.
	q := quoteDesktopExec("/tmp/100%bin/agy", "/tmp/dir%2")
	if !strings.Contains(q, "100%%bin") || !strings.Contains(q, "dir%%2") {
		t.Fatalf("expected %% escaped as %%%% in %q", q)
	}
}

func TestLinuxServiceContentMatchesExe(t *testing.T) {
	unit := "[Service]\nExecStart=\"/opt/agyconnect-old/agyconnect\" watch\n"
	if linuxServiceContentMatchesExe(unit, "/opt/agyconnect", false) {
		t.Fatal("substring match must not report executable as matching")
	}
	if !linuxServiceContentMatchesExe(unit, "/opt/agyconnect-old/agyconnect", false) {
		t.Fatal("expected exact ExecStart executable to match")
	}
	escapedUnit := "[Service]\nExecStart=\"/opt/100%%app/agyconnect\" watch\n"
	if !linuxServiceContentMatchesExe(escapedUnit, "/opt/100%app/agyconnect", false) {
		t.Fatal("expected percent-escaped ExecStart executable to match decoded path")
	}
	desktop := "[Desktop Entry]\nExec=\"/opt/agyconnect\" watch\n"
	if !linuxServiceContentMatchesExe(desktop, "/opt/agyconnect", true) {
		t.Fatal("expected exact desktop Exec executable to match")
	}
	if linuxServiceContentMatchesExe(desktop, "/opt/agy", true) {
		t.Fatal("expected desktop Exec prefix mismatch to return false")
	}
}
