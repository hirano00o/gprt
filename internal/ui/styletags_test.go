// styletags_test.go covers that text coming from GitHub or from fixed
// markers (bracketed words such as "[x]", "[resolved]" or "[id].tsx") is
// drawn literally instead of being consumed as a tview style tag. Existing
// tests read GetItemText/node text, which never goes through tview's tag
// parser, so these tests assert on the rendered screen cells instead.
package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/hirano00o/gprt/internal/gh"
	"github.com/hirano00o/gprt/internal/model"
)

func TestEditLabelsDrawsSelectedMarkerAndBracketedNames(t *testing.T) {
	t.Parallel()

	app, _, fake, screen := newTestApp(t, nil)
	ref := fixtureRef(1)
	pr := editablePR(ref)
	pr.Labels = []model.Label{{ID: "L_backend", Name: "backend"}}
	openDetailForComposer(t, app, fake, pr)
	fake.SetLabels(ref.Repo, []model.Label{{ID: "L_backend", Name: "backend"}, {ID: "L_wip", Name: "[wip] draft"}})

	sendRune(app.app, 'E')
	waitFor(t, app.app, func() bool { return app.editForm != nil })
	act(app.app, func() { app.openEditLabelsOverlay() })
	waitFor(t, app.app, func() bool { return app.editLabelsView.GetItemCount() == 2 })

	// Plain text first: a miss below then means the brackets were eaten,
	// not that the overlay never drew.
	waitFor(t, app.app, func() bool { return screenContains(screen, "backend") })
	for _, want := range []string{"[x] backend", "[ ] [wip] draft"} {
		waitFor(t, app.app, func() bool { return screenContains(screen, want) })
	}
}

func TestEditReviewersDrawsSelectedMarkerAndBracketedLogins(t *testing.T) {
	t.Parallel()

	app, _, fake, screen := newTestApp(t, nil)
	ref := fixtureRef(1)
	fake.SetMentionableUsers(ref.Repo, []model.User{{ID: "U_bot", Login: "[bot]"}})
	openDetailForComposer(t, app, fake, editablePR(ref)) // bob is requested
	waitFor(t, app.app, func() bool { return len(app.deps.Store.MentionableUsers()) == 1 })

	sendRune(app.app, 'E')
	waitFor(t, app.app, func() bool { return app.editForm != nil })
	act(app.app, func() { app.openEditReviewersOverlay() })
	waitFor(t, app.app, func() bool { return app.overlay == "editreviewers" })

	waitFor(t, app.app, func() bool { return screenContains(screen, "@bob") })
	for _, want := range []string{"[x] @bob (user)", "[ ] @[bot] (user)"} {
		waitFor(t, app.app, func() bool { return screenContains(screen, want) })
	}
}

func TestThreadListDrawsResolvedAndOutdatedFlags(t *testing.T) {
	t.Parallel()

	app, _, screen, _ := openFilesTabForFixture(t)

	sendRune(app.app, 't')
	waitFor(t, app.app, func() bool { return app.overlay == "threads" })

	waitFor(t, app.app, func() bool { return screenContains(screen, "@alice") })
	for _, want := range []string{"[resolved] @alice", "[outdated] @dave"} {
		waitFor(t, app.app, func() bool { return screenContains(screen, want) })
	}
}

func TestFileTreeDrawsBracketedPathSegments(t *testing.T) {
	t.Parallel()

	app, _, screen, _ := openFilesTabWith(t, fixtureFilesPR(fixtureRef(1)), []gh.FilesResult{{Files: []model.ChangedFile{
		{Path: "src/[locale]/[id].tsx", Status: model.FileStatusModified, Additions: 1, HasPatch: true, Patch: exampleGoPatch},
	}}}, "src/[locale]/[id].tsx")

	for _, want := range []string{"[locale]", "[id].tsx"} {
		waitFor(t, app.app, func() bool { return screenContains(screen, want) })
	}
}

func TestPendingListDrawsBracketedCommentAndReviewBody(t *testing.T) {
	t.Parallel()

	pr := reviewThreadsPR(fixtureRef(1))
	pr.PendingReview = &model.Review{ID: "PVR_1", Body: "[wip] overall"}
	for i := range pr.ReviewThreads {
		for j := range pr.ReviewThreads[i].Comments {
			if pr.ReviewThreads[i].Comments[j].ID == "RC_pending" {
				pr.ReviewThreads[i].Comments[j].Body = "fix [red] part"
			}
		}
	}
	app, _, screen, _ := openFilesTabWith(t, pr, fixtureFilesPages(), "pkg/example.go")
	waitFor(t, app.app, func() bool { return app.deps.Store.PendingReview() != nil })

	sendRune(app.app, 'p')
	waitFor(t, app.app, func() bool { return app.overlay == "pending" })

	waitFor(t, app.app, func() bool { return screenContains(screen, "overall") })
	for _, want := range []string{"Pending: [wip] overall", "fix [red] part"} {
		waitFor(t, app.app, func() bool { return screenContains(screen, want) })
	}
}

func TestReviewCommentChoiceMenuDrawsBracketedBody(t *testing.T) {
	t.Parallel()

	app, _, _, screen := newTestApp(t, nil)
	act(app.app, func() {
		app.showReviewCommentChoiceMenu("Delete which comment?", []model.ReviewComment{
			{ID: "RC_1", Author: model.User{Login: "octocat"}, Body: "fix [red] part"},
		}, func(model.ReviewComment) {})
	})

	waitFor(t, app.app, func() bool { return screenContains(screen, "@octocat") })
	waitFor(t, app.app, func() bool { return screenContains(screen, "@octocat: fix [red] part") })
}

// openFilesTabWith opens pr's Files tab with the given REST pages and waits
// for wantPath to be loaded.
func openFilesTabWith(t *testing.T, pr model.PullRequest, pages []gh.FilesResult, wantPath string) (*App, *fakeGitHub, tcell.SimulationScreen, model.PRRef) {
	t.Helper()
	app, _, fake, screen := newTestApp(t, nil)
	ref := fixtureRef(1)
	pr.Ref = ref
	fake.SetPRResult(ref, gh.DetailResult{PR: pr})
	fake.SetFilesPages(ref, pages)

	sendSpecial(app.app, tcell.KeyEnter)
	waitFor(t, app.app, func() bool { return app.deps.Store.CurrentPR() != nil })
	sendRune(app.app, 'g')
	sendRune(app.app, 't')
	waitFor(t, app.app, func() bool { return app.currentTab == "files" })
	waitFor(t, app.app, func() bool {
		_, ok := app.deps.Store.FileByPath(wantPath)
		return ok
	})
	return app, fake, screen, ref
}
