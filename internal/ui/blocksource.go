package ui

import (
	"fmt"
	"strings"

	"github.com/hirano00o/gprt/internal/model"
)

// currentPRTabBlockSource returns the raw Markdown (or plain) text written in
// the PR-tab block under the cursor: the description, an issue comment, a
// review body, a commit message, or a review thread's comments. It is false
// unless the PR tab has focus on such a block of the open pull request.
func (a *App) currentPRTabBlockSource() (string, bool) {
	if a.app.GetFocus() != a.prView {
		return "", false
	}
	pr := a.deps.Store.CurrentPR()
	if pr == nil {
		return "", false
	}
	return blockSource(pr, a.prView.CurrentID())
}

// blockSource resolves the PR-tab block id (see buildPRBlocks) against pr.
// Blocks with no text of their own (header, checks, events) report false.
func blockSource(pr *model.PullRequest, id string) (string, bool) {
	if id == "description" {
		return pr.Body, true
	}
	if threadID, ok := strings.CutPrefix(id, "thread:"); ok {
		for _, th := range pr.ReviewThreads {
			if th.ID == threadID {
				return threadSource(th), true
			}
		}
		return "", false
	}
	var idx int
	if n, err := fmt.Sscanf(id, "timeline:%d", &idx); n != 1 || err != nil || idx < 0 || idx >= len(pr.Timeline) {
		return "", false
	}
	item := pr.Timeline[idx]
	switch {
	case item.Kind == model.TimelineKindIssueComment && item.IssueComment != nil:
		return item.IssueComment.Body, true
	case item.Kind == model.TimelineKindReview && item.Review != nil:
		return item.Review.Body, true
	case item.Kind == model.TimelineKindCommit && item.Commit != nil:
		return item.Commit.Message, true
	}
	return "", false
}

// threadSource joins th's comments as "@<login>:\n<body>", blank-line
// separated.
func threadSource(th model.ReviewThread) string {
	parts := make([]string, len(th.Comments))
	for i, c := range th.Comments {
		parts[i] = "@" + c.Author.Login + ":\n" + c.Body
	}
	return strings.Join(parts, "\n\n")
}
