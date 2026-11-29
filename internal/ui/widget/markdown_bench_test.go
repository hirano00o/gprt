package widget

import (
	"fmt"
	"testing"
	"time"

	"github.com/hirano00o/gprt/internal/diff"
	"github.com/hirano00o/gprt/internal/model"
)

// benchComment is a realistic ~30-line review comment: a paragraph, a list,
// a Go fence and a suggestion fence.
const benchComment = "I think this handler should validate the input before touching the store,\n" +
	"otherwise a malformed request reaches the database layer and the error we\n" +
	"surface to the caller is hard to interpret.\n\n" +
	"A few things to consider:\n\n" +
	"- return early on an empty `id`\n" +
	"- wrap the store error with the operation name\n" +
	"- log at debug level, not info\n" +
	"- add a table-driven test for the empty and malformed cases\n\n" +
	"Something along these lines:\n\n" +
	"```go\n" +
	"func (s *Server) Get(ctx context.Context, id string) (*Item, error) {\n" +
	"\tif id == \"\" {\n" +
	"\t\treturn nil, ErrEmptyID\n" +
	"\t}\n" +
	"\titem, err := s.store.Get(ctx, id)\n" +
	"\tif err != nil {\n" +
	"\t\treturn nil, fmt.Errorf(\"get %s: %w\", id, err)\n" +
	"\t}\n" +
	"\treturn item, nil\n" +
	"}\n" +
	"```\n\n" +
	"Or just this small change:\n\n" +
	"```suggestion\n" +
	"\tif id == \"\" {\n" +
	"\t\treturn nil, ErrEmptyID\n" +
	"\t}\n" +
	"```\n\n" +
	"Thanks!\n"

func BenchmarkRenderMarkdown(b *testing.B) {
	for b.Loop() {
		if RenderMarkdown(benchComment, 100, nil) == nil {
			b.Fatal("no lines")
		}
	}
}

func BenchmarkDiffViewRebuildWithComments(b *testing.B) {
	const nLines, nThreads = 2000, 50
	lines := make([]diff.Line, nLines)
	for i := range lines {
		lines[i] = diff.Line{Kind: diff.Context, OldNo: i + 1, NewNo: i + 1, Text: fmt.Sprintf("\tline %d of the file", i)}
	}
	threads := make([]model.ReviewThread, nThreads)
	for i := range threads {
		c := model.ReviewComment{Author: model.User{Login: "alice"}, Body: benchComment, CreatedAt: time.Now()}
		threads[i] = model.ReviewThread{
			ID: fmt.Sprintf("t%d", i), Path: "a.go", Line: 1 + i*(nLines/nThreads), Side: model.DiffSideRight,
			Comments: []model.ReviewComment{c, c},
		}
	}
	dv := NewDiffView()
	dv.SetFile(DiffFile{
		Path: "a.go", Status: model.FileStatusModified, HasPatch: true,
		Hunks:     []diff.Hunk{{OldStart: 1, OldLines: nLines, NewStart: 1, NewLines: nLines, Lines: lines}},
		Threads:   threads,
		HeadKnown: true, HeadLineCount: nLines,
	})
	dv.SetRect(0, 0, 100, 40)
	dv.rebuild(100)
	if len(dv.rows) < nLines {
		b.Fatalf("rows = %d, want at least %d", len(dv.rows), nLines)
	}
	b.ResetTimer()
	for b.Loop() {
		dv.rebuild(100)
	}
}
