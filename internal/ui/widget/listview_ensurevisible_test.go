package widget

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// listEnsureVisibleReference is the original O(k^2) offset search, kept to
// pin the result of the single-pass implementation.
func listEnsureVisibleReference(rows []ListRow, offset, cursorRow, height int) int {
	if cursorRow < offset {
		return cursorRow
	}
	if height <= 0 {
		return offset
	}
	for offset < cursorRow {
		lines := 0
		for i := offset; i <= cursorRow; i++ {
			lines += len(rows[i].Lines)
		}
		if lines <= height {
			break
		}
		offset++
	}
	return offset
}

func listRowsOfHeights(heights []int) []ListRow {
	rows := make([]ListRow, len(heights))
	for i, n := range heights {
		rows[i] = ListRow{ID: fmt.Sprint(i), Selectable: true, Lines: make([][]Span, n)}
	}
	return rows
}

func TestListViewEnsureVisibleMatchesReference(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(3, 4))
	for range 3000 {
		n := 1 + rng.IntN(40)
		heights := make([]int, n)
		for i := range heights {
			heights[i] = 1 + rng.IntN(5)
		}
		rows := listRowsOfHeights(heights)
		height := rng.IntN(14) // includes 0 and 1
		offset := rng.IntN(n)
		cursorRow := rng.IntN(n)

		lv := NewListView()
		lv.SetRect(0, 0, 40, height)
		lv.rows = rows
		lv.selectable = []int{cursorRow}
		lv.offset = offset
		want := listEnsureVisibleReference(rows, offset, cursorRow, height)
		lv.ensureVisible()
		if lv.offset != want {
			t.Fatalf("heights=%v height=%d offset=%d cursor=%d: offset = %d, want %d",
				heights, height, offset, cursorRow, lv.offset, want)
		}
	}
}

func BenchmarkListViewEnsureVisibleFarJump(b *testing.B) {
	const n = 20000
	heights := make([]int, n)
	for i := range heights {
		heights[i] = 1 + i%3
	}
	lv := NewListView()
	lv.SetRect(0, 0, 80, 40)
	lv.rows = listRowsOfHeights(heights)
	lv.selectable = []int{n - 1}
	for b.Loop() {
		lv.offset = 0
		lv.ensureVisible()
	}
}
