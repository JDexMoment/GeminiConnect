package updater

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
)

func TestStarPromptLifecycle(t *testing.T) {
	paths := &config.Paths{BaseDir: t.TempDir()}
	t0 := time.Unix(1700000000, 0)

	// First call initializes first_seen_at and returns false.
	if ShouldShowStarPrompt(paths, t0) {
		t.Fatal("expected false on first run")
	}

	// Just before 2 days: still false.
	if ShouldShowStarPrompt(paths, t0.Add(StarPromptDelay-time.Minute)) {
		t.Fatal("expected false before 2 days")
	}

	// At or after 2 days: returns true.
	if !ShouldShowStarPrompt(paths, t0.Add(StarPromptDelay)) {
		t.Fatal("expected true after 2 days")
	}

	// Once completed, never shows again.
	if err := MarkStarPromptCompleted(paths, "starred", t0.Add(StarPromptDelay)); err != nil {
		t.Fatalf("MarkStarPromptCompleted failed: %v", err)
	}
	if ShouldShowStarPrompt(paths, t0.Add(10*24*time.Hour)) {
		t.Fatal("expected false after completion")
	}
}

func TestStarPromptSnoozeLater(t *testing.T) {
	paths := &config.Paths{BaseDir: t.TempDir()}
	t0 := time.Unix(1700000000, 0)

	if ShouldShowStarPrompt(paths, t0) {
		t.Fatal("expected false on first run")
	}
	now := t0.Add(StarPromptDelay)
	if !ShouldShowStarPrompt(paths, now) {
		t.Fatal("expected true after 2 days")
	}

	// Snooze up to StarPromptMaxSnoozes times.
	for i := 0; i < StarPromptMaxSnoozes; i++ {
		if err := MarkStarPromptCompleted(paths, "later", now); err != nil {
			t.Fatalf("snooze %d failed: %v", i+1, err)
		}
		if ShouldShowStarPrompt(paths, now.Add(StarPromptSnoozeDelay-time.Minute)) {
			t.Fatalf("expected false before snooze %d expires", i+1)
		}
		now = now.Add(StarPromptSnoozeDelay)
		if !ShouldShowStarPrompt(paths, now) {
			t.Fatalf("expected true after snooze %d expires", i+1)
		}
	}

	// Exceeding StarPromptMaxSnoozes retires the prompt permanently.
	if err := MarkStarPromptCompleted(paths, "later", now); err != nil {
		t.Fatalf("final snooze failed: %v", err)
	}
	if ShouldShowStarPrompt(paths, now.Add(30*24*time.Hour)) {
		t.Fatal("expected false after max snoozes")
	}
}

func TestMaybePrintCLIStarHint(t *testing.T) {
	paths := &config.Paths{BaseDir: t.TempDir()}
	t0 := time.Unix(1700000000, 0)
	var buf bytes.Buffer

	// First run: initializes first_seen_at, prints nothing.
	if MaybePrintCLIStarHint(paths, &buf, t0) {
		t.Fatal("expected false on first run")
	}
	if buf.Len() != 0 {
		t.Fatalf("expected empty output on first run, got %q", buf.String())
	}

	// After 2 days: prints hint once and snoozes.
	now := t0.Add(StarPromptDelay)
	if !MaybePrintCLIStarHint(paths, &buf, now) {
		t.Fatal("expected true after 2 days")
	}
	if !strings.Contains(buf.String(), GitHubRepoURL()) {
		t.Fatalf("expected GitHub URL in CLI hint, got %q", buf.String())
	}

	// Immediately calling again should not print again.
	buf.Reset()
	if MaybePrintCLIStarHint(paths, &buf, now.Add(time.Minute)) {
		t.Fatal("expected false immediately after printing CLI hint")
	}
}
