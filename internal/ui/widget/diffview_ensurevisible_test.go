package widget

import (
	"math/rand/v2"
	"testing"
)

// ensureVisibleReference is the original O(k^2) algorithm, kept to pin the
// result of the single-pass implementation.
func ensureVisibleReference(rows []diffRow, offset, cursorRow, height int) int {
	if cursorRow < offset {
		return cursorRow
	}
	if height <= 0 {
		return offset
	}
	for offset < cursorRow {
		lines := 0
		for i := offset; i <= cursorRow; i++ {
			lines += rows[i].displayLines(height)
		}
		if lines <= height {
			return offset
		}
		offset++
	}
	return offset
}

// rowsOfHeights mixes rowKindLine rows (whose height is clamped to the pane)
// with generic multi-line rows.
func rowsOfHeights(heights []int) []diffRow {
	rows := make([]diffRow, len(heights))
	for i, n := range heights {
		if i%3 == 0 {
			rows[i] = diffRow{kind: rowKindLine, halves: []diffHalf{{content: make([][]Span, n)}}}
		} else {
			rows[i] = diffRow{kind: rowKindThreadComment, lines: make([][]Span, n)}
		}
	}
	return rows
}

func TestDiffViewEnsureVisibleMatchesReference(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		n := 1 + rng.IntN(40)
		heights := make([]int, n)
		for i := range heights {
			heights[i] = 1 + rng.IntN(5)
		}
		rows := rowsOfHeights(heights)
		height := rng.IntN(14) // includes 0 and 1
		offset := rng.IntN(n)
		cursorRow := rng.IntN(n)

		dv := NewDiffView()
		dv.SetRect(0, 0, 40, height)
		dv.rows = rows
		dv.selectable = []int{cursorRow}
		dv.offset = offset
		if _, _, _, got := dv.GetInnerRect(); got != height {
			t.Fatalf("inner height = %d, want %d", got, height)
		}
		want := ensureVisibleReference(rows, offset, cursorRow, height)
		dv.ensureVisible()
		if dv.offset != want {
			t.Fatalf("heights=%v height=%d offset=%d cursor=%d: offset = %d, want %d",
				heights, height, offset, cursorRow, dv.offset, want)
		}
	}
}

func BenchmarkDiffViewEnsureVisibleFarJump(b *testing.B) {
	const n = 20000
	heights := make([]int, n)
	for i := range heights {
		heights[i] = 1 + i%3
	}
	dv := NewDiffView()
	dv.SetRect(0, 0, 80, 40)
	dv.rows = rowsOfHeights(heights)
	dv.selectable = []int{n - 1}
	for b.Loop() {
		dv.offset = 0
		dv.ensureVisible()
	}
}
