//go:build !windows

package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuoteDoubleShellKeepHomeAndBrokenSymlink(t *testing.T) {
	gotPOSIX := quotePOSIXPathPrepend("$HOME/cost$X/shims")
	if gotPOSIX != `"$HOME/cost\$X/shims:$PATH"` {
		t.Fatalf("quotePOSIXPathPrepend() = %q", gotPOSIX)
	}
	gotFish := renderFishShimBlock("/home/u", "/home/u/cost$X/shims")
	if !strings.Contains(gotFish, `fish_add_path -p "$HOME/cost\$X/shims"`) {
		t.Fatalf("unexpected fish block:\n%s", gotFish)
	}

	dir := t.TempDir()
	broken := filepath.Join(dir, ".zshrc")
	if err := os.Symlink(filepath.Join(dir, "missing-target"), broken); err != nil {
		t.Fatal(err)
	}
	if _, err := upsertGuardedBlock(broken, "# test\n", true); err == nil {
		t.Fatal("expected error for broken symlink rc file")
	}
	if fi, err := os.Lstat(broken); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected broken symlink to remain untouched, err=%v mode=%v", err, fi.Mode())
	}
}
