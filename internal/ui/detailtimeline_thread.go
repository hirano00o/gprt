package ui

import (
	"fmt"

	"github.com/hirano00o/gprt/internal/model"
	"github.com/hirano00o/gprt/internal/ui/theme"
	"github.com/hirano00o/gprt/internal/ui/widget"
)

// threadsByReview groups the threads that have at least one comment by the
// review that started them, keeping pr.ReviewThreads order within a group.
func threadsByReview(threads []model.ReviewThread) map[string][]model.ReviewThread {
	byReview := make(map[string][]model.ReviewThread)
	for _, t := range threads {
		if len(t.Comments) == 0 {
			continue
		}
		id := t.Comments[0].ReviewID
		byReview[id] = append(byReview[id], t)
	}
	return byReview
}

// threadLocation renders the "path:line" anchor of a thread. A file-level
// thread or one without any line number shows the bare path; an outdated
// thread (Line is 0) falls back to OriginalLine; a multi-line thread shows
// "path:start-end".
func threadLocation(t model.ReviewThread) string {
	line := t.Line
	if line == 0 {
		line = t.OriginalLine
	}
	if t.SubjectType == model.ThreadSubjectFile || line == 0 {
		return t.Path
	}
	if t.StartLine > 0 && t.StartLine != line {
		return fmt.Sprintf("%s:%d-%d", t.Path, t.StartLine, line)
	}
	return fmt.Sprintf("%s:%d", t.Path, line)
}

// threadBlock renders a review thread (which must have a comment) as a
// header line "<path>:<line> · <status>" followed by its comments. Its ID
// deliberately lacks the "timeline:" prefix: the composer and reaction picker
// parse that prefix to index pr.Timeline.
func threadBlock(t model.ReviewThread, images imageSources) widget.Block {
	return widget.Block{
		ID:         "thread:" + t.ID,
		Selectable: true,
		URL:        t.Comments[0].URL,
		Build: func(width int) [][]widget.Span {
			header := fmt.Sprintf("  %s · %s", threadLocation(t), widget.ThreadStatus(t))
			lines := [][]widget.Span{{{Text: header, Style: theme.Base}}}
			for _, c := range t.Comments {
				lines = append(lines, widget.CommentLines(c, width, images.of(c.ID))...)
			}
			return lines
		},
	}
}
