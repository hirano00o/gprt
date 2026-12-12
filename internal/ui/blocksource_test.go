package ui

import (
	"testing"

	"github.com/hirano00o/gprt/internal/model"
)

func TestBlockSource(t *testing.T) {
	t.Parallel()

	pr := &model.PullRequest{
		Body: "desc body",
		Timeline: []model.TimelineItem{
			{Kind: model.TimelineKindIssueComment, IssueComment: &model.IssueComment{Body: "issue body"}},
			{Kind: model.TimelineKindReview, Review: &model.Review{Body: "review body"}},
			{Kind: model.TimelineKindCommit, Commit: &model.Commit{Message: "commit msg"}},
			{Kind: model.TimelineKindEvent, Event: &model.Event{Type: "LabeledEvent"}},
		},
		ReviewThreads: []model.ReviewThread{{
			ID: "T1",
			Comments: []model.ReviewComment{
				{Author: model.User{Login: "alice"}, Body: "first"},
				{Author: model.User{Login: "bob"}, Body: "second"},
			},
		}},
	}
	tests := []struct {
		id     string
		want   string
		wantOK bool
	}{
		{"description", "desc body", true},
		{"timeline:0", "issue body", true},
		{"timeline:1", "review body", true},
		{"timeline:2", "commit msg", true},
		{"timeline:3", "", false},
		{"timeline:9", "", false},
		{"thread:T1", "@alice:\nfirst\n\n@bob:\nsecond", true},
		{"thread:nope", "", false},
		{"header", "", false},
		{"", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			got, ok := blockSource(pr, tc.id)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("blockSource(%q) = (%q, %v), want (%q, %v)", tc.id, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
