package store

import (
	"context"
	"testing"

	"github.com/hirano00o/gprt/internal/gh"
	"github.com/hirano00o/gprt/internal/model"
)

// prRequestCounts is how many requests tied to the open pull request (as
// opposed to the list) the fake has recorded so far.
type prRequestCounts struct{ detail, files, mentionable, repository int }

func countPRRequests(gitHub *fakeGitHub) prRequestCounts {
	return prRequestCounts{
		detail:      gitHub.detailCallCount(),
		files:       len(gitHub.filesCallsSnapshot()),
		mentionable: len(gitHub.mentionableUsersCallsSnapshot()),
		repository:  len(gitHub.repositoryCallsSnapshot()),
	}
}

// newStoreWithOpenPRAndFiles returns a store with a pull request open whose
// Files tab has been used, settled, so every PR-scoped fetch a reload could
// start has already been counted.
func newStoreWithOpenPRAndFiles(t *testing.T) (*Store, *fakeGitHub, *fakeDispatcher) {
	t.Helper()
	gitHub := newFakeGitHub()
	disp := newFakeDispatcher()
	ref := filesTestRef()
	s := newFilesTestStore(t, gitHub, disp, ref, "head1")
	gitHub.setDetailFunc(func(context.Context, model.PRRef, string) (gh.DetailResult, error) {
		return gh.DetailResult{PR: model.PullRequest{ID: "PR_1", Ref: ref, HeadOID: "head1"}}, nil
	})
	gitHub.setFilesFunc(func(context.Context, model.PRRef, int, string) (gh.FilesResult, error) {
		return gh.FilesResult{Files: []model.ChangedFile{changedFile("a.go", "")}}, nil
	})
	s.LoadFiles(false)
	runUntilIdle(t, disp)
	return s, gitHub, disp
}

func TestSetFilter_StateChangeLeavesOpenPullRequestAlone(t *testing.T) {
	t.Parallel()

	s, gitHub, disp := newStoreWithOpenPRAndFiles(t)
	before := countPRRequests(gitHub)
	searchesBefore := len(gitHub.searchCalls())

	s.SetFilter("state:closed")
	runUntilIdle(t, disp)

	if got := countPRRequests(gitHub); got != before {
		t.Errorf("PR-scoped requests after a state filter change = %+v, want unchanged %+v", got, before)
	}
	wantQuery := gh.BuildSearchQuery(model.SectionKindDirectReview, "", "closed")
	var sawClosed bool
	for _, c := range gitHub.searchCalls()[searchesBefore:] {
		if c.query == wantQuery && c.cursor == "" {
			sawClosed = true
		}
	}
	if !sawClosed {
		t.Errorf("no page-1 search with %q after the state change; calls = %+v", wantQuery, gitHub.searchCalls())
	}
}

func TestReload_StillReloadsOpenPullRequest(t *testing.T) {
	t.Parallel()

	s, gitHub, disp := newStoreWithOpenPRAndFiles(t)
	before := countPRRequests(gitHub)

	s.Reload()
	runUntilIdle(t, disp)

	got := countPRRequests(gitHub)
	if got.detail <= before.detail || got.files <= before.files ||
		got.mentionable <= before.mentionable || got.repository <= before.repository {
		t.Errorf("PR-scoped requests after Reload = %+v, want every count above %+v", got, before)
	}
}
