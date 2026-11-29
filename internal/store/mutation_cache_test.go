package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hirano00o/gprt/internal/cache"
	"github.com/hirano00o/gprt/internal/gh"
	"github.com/hirano00o/gprt/internal/model"
)

// seedPRCaches stores a detail entry and a files page-1 entry (with an ETag)
// for ref, the two entries a pull request's cache directory ever holds.
func seedPRCaches(t *testing.T, s *Store, ref model.PRRef) (detail, files cache.Key) {
	t.Helper()
	var err error
	if detail, err = cache.PRKey(s.deps.Host, "tester", ref, detailCacheRest); err != nil {
		t.Fatalf("PRKey(detail): %v", err)
	}
	if files, err = cache.PRKey(s.deps.Host, "tester", ref, filesPageCacheRest(1)); err != nil {
		t.Fatalf("PRKey(files): %v", err)
	}
	detailBody, err := json.Marshal(model.PullRequest{ID: "PR_1", Ref: ref, Title: "stale"})
	if err != nil {
		t.Fatalf("marshal detail: %v", err)
	}
	filesBody, err := json.Marshal(cachedFilesPage{Files: []model.ChangedFile{changedFile("a.go", "@@ -1 +1 @@\n-a\n+b")}})
	if err != nil {
		t.Fatalf("marshal files: %v", err)
	}
	if err := s.deps.Cache.Put(detail, cache.Entry{Body: detailBody, FetchedAt: s.deps.Now()}); err != nil {
		t.Fatalf("seed detail: %v", err)
	}
	if err := s.deps.Cache.Put(files, cache.Entry{Body: filesBody, ETag: `"files-etag"`, FetchedAt: s.deps.Now()}); err != nil {
		t.Fatalf("seed files: %v", err)
	}
	return detail, files
}

// failDetail makes every detail refetch fail, so a detail cache entry that
// is still present afterwards was not rewritten by the refetch and can only
// have survived invalidation.
func failDetail(gitHub *fakeGitHub) {
	gitHub.setDetailFunc(func(context.Context, model.PRRef, string) (gh.DetailResult, error) {
		return gh.DetailResult{}, errors.New("detail down")
	})
}

func TestMutation_Comment_KeepsFilesPagesAndETag(t *testing.T) {
	t.Parallel()

	gitHub := newFakeGitHub()
	disp := newFakeDispatcher()
	ref := filesTestRef()
	s := newFilesTestStore(t, gitHub, disp, ref, "head1")
	detailKey, filesKey := seedPRCaches(t, s, ref)
	failDetail(gitHub)
	gitHub.setAddCommentFunc(func(_ context.Context, _, body string) (model.IssueComment, error) {
		return model.IssueComment{ID: "IC_1", Body: body}, nil
	})

	s.AddComment("hello")
	runUntilIdle(t, disp)

	if got := gitHub.detailCallCount(); got != 1 {
		t.Errorf("detail calls = %d, want 1 (the post-mutation refetch)", got)
	}
	if _, ok, _ := s.deps.Cache.Get(detailKey); ok {
		t.Error("detail cache entry survived the mutation, want it invalidated")
	}
	if e, ok, _ := s.deps.Cache.Get(filesKey); !ok || e.ETag != `"files-etag"` {
		t.Errorf("files page entry = (%+v, ok=%v), want it kept with its ETag", e, ok)
	}

	gitHub.setFilesFunc(func(context.Context, model.PRRef, int, string) (gh.FilesResult, error) {
		return gh.FilesResult{NotModified: true}, nil
	})
	s.LoadFiles(false)
	runUntilIdle(t, disp)
	calls := gitHub.filesCallsSnapshot()
	if len(calls) != 1 || calls[0].etag != `"files-etag"` {
		t.Errorf("files calls = %+v, want one request sending the kept ETag", calls)
	}
}

// TestMutation_DiffChanging_InvalidatesWholePR pins the mutations whose
// result can change the diff: a new base branch changes it outright, and
// reopening re-evaluates the diff against the current base. LoadFiles only
// notices a moved head OID, never a moved base, so these must still drop
// the cached files pages.
func TestMutation_DiffChanging_InvalidatesWholePR(t *testing.T) {
	t.Parallel()

	newBase := "release"
	tests := []struct {
		name string
		run  func(s *Store, gitHub *fakeGitHub)
	}{
		{"update base branch", func(s *Store, gitHub *fakeGitHub) {
			gitHub.setUpdatePullRequestFunc(func(context.Context, string, gh.UpdatePullRequestInput) (model.PullRequest, error) {
				return model.PullRequest{BaseRefName: newBase}, nil
			})
			s.UpdatePullRequestMeta(gh.UpdatePullRequestInput{BaseRefName: &newBase})
		}},
		{"reopen", func(s *Store, gitHub *fakeGitHub) {
			gitHub.setReopenPullRequestFunc(func(context.Context, string) (model.PRState, error) {
				return model.PRStateOpen, nil
			})
			s.Reopen()
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			gitHub := newFakeGitHub()
			disp := newFakeDispatcher()
			ref := filesTestRef()
			s := newFilesTestStore(t, gitHub, disp, ref, "head1")
			detailKey, filesKey := seedPRCaches(t, s, ref)
			failDetail(gitHub)

			tc.run(s, gitHub)
			runUntilIdle(t, disp)

			if _, ok, _ := s.deps.Cache.Get(detailKey); ok {
				t.Error("detail cache entry survived, want it invalidated")
			}
			if _, ok, _ := s.deps.Cache.Get(filesKey); ok {
				t.Error("files page entry survived, want the whole PR invalidated")
			}
		})
	}
}

// A metadata edit that does not touch the base branch cannot change the diff.
func TestMutation_UpdateWithoutBase_KeepsFilesPages(t *testing.T) {
	t.Parallel()

	gitHub := newFakeGitHub()
	disp := newFakeDispatcher()
	ref := filesTestRef()
	s := newFilesTestStore(t, gitHub, disp, ref, "head1")
	_, filesKey := seedPRCaches(t, s, ref)
	failDetail(gitHub)
	gitHub.setUpdatePullRequestFunc(func(context.Context, string, gh.UpdatePullRequestInput) (model.PullRequest, error) {
		return model.PullRequest{Title: "new"}, nil
	})

	title := "new"
	s.UpdatePullRequestMeta(gh.UpdatePullRequestInput{Title: &title})
	runUntilIdle(t, disp)

	if _, ok, _ := s.deps.Cache.Get(filesKey); !ok {
		t.Error("files page entry was dropped by a title-only edit, want it kept")
	}
}
