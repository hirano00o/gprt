package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// TestStatusBarLongLeftTextNeverCoversTheRightSummary guards the left text
// (hint or toast) being drawn across the full width and the right summary
// then painted over it: a wide glyph straddling the boundary was left
// half-covered and ate the right text's first cell.
func TestStatusBarLongLeftTextNeverCoversTheRightSummary(t *testing.T) {
	t.Parallel()

	const width = 20
	for _, right := range []string{"ERROR", "ERR!"} {
		t.Run(right, func(t *testing.T) {
			t.Parallel()

			screen := tcell.NewSimulationScreen("")
			if err := screen.Init(); err != nil {
				t.Fatalf("Init: %v", err)
			}
			t.Cleanup(screen.Fini)
			screen.SetSize(width, 1)

			sb := newStatusBarView()
			sb.SetRect(0, 0, width, 1)
			sb.SetToast(strings.Repeat("あ", 10), tcell.StyleDefault)
			sb.SetRight(right)
			sb.Draw(screen)
			screen.Show()

			if got := strings.TrimRight(screenText(screen, 0, 0, width, 1), "\n"); !strings.HasSuffix(got, right) {
				t.Errorf("status bar = %q, want it to end with the intact right text %q", got, right)
			}
			cells, _, _ := screen.GetContents()
			rightStart := width - len(right)
			// With the left text clipped to the free width, no wide glyph
			// may start in the cell just before the right text.
			if prev := cells[rightStart-1]; len(prev.Runes) > 0 && prev.Runes[0] == 'あ' {
				t.Errorf("cell %d holds a wide glyph that straddles into the right text", rightStart-1)
			}
		})
	}
}

func TestRelativeTimeZeroReturnsEmpty(t *testing.T) {
	t.Parallel()

	if got := relativeTime(time.Time{}); got != "" {
		t.Errorf("relativeTime(zero time) = %q, want empty (no reasonable relative time to show)", got)
	}
}

func TestRelativeTimeFutureReturnsJustNow(t *testing.T) {
	t.Parallel()

	// A timestamp in the future (clock skew, or a zero-adjacent value that
	// rounds past "now" between construction and comparison) must never
	// render as a nonsensical, enormous negative duration.
	if got := relativeTime(time.Now().Add(time.Hour)); got != "just now" {
		t.Errorf("relativeTime(future time) = %q, want \"just now\"", got)
	}
}

func TestRelativeTimeRecentPastStillReportsSeconds(t *testing.T) {
	t.Parallel()

	if got := relativeTime(time.Now().Add(-5 * time.Second)); got == "" || got == "just now" {
		t.Errorf("relativeTime(5s ago) = %q, want a normal \"Ns ago\" reading", got)
	}
}

// TestRelativeTimeAddsUnitsAboveHours covers days/months/years: the PR
// tab's "opened"/"updated" lines now show relativeTime against timestamps
// that can be arbitrarily old, unlike the status bar's own "last refresh",
// which is never more than a few minutes in the past.
func TestRelativeTimeAddsUnitsAboveHours(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ago  time.Duration
		want string
	}{
		{"just under a day", 23*time.Hour + 59*time.Minute, "23h ago"},
		{"a few days", 3 * 24 * time.Hour, "3d ago"},
		{"just under a month", 29 * 24 * time.Hour, "29d ago"},
		{"a couple months", 40 * 24 * time.Hour, "1mo ago"},
		{"just under a year", 300 * 24 * time.Hour, "10mo ago"},
		{"over a year", 400 * 24 * time.Hour, "1y ago"},
		{"several years", 800 * 24 * time.Hour, "2y ago"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := relativeTime(time.Now().Add(-tc.ago)); got != tc.want {
				t.Errorf("relativeTime(%v ago) = %q, want %q", tc.ago, got, tc.want)
			}
		})
	}
}
