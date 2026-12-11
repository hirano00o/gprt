package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/hirano00o/gprt/internal/drafts"
	"github.com/hirano00o/gprt/internal/model"
)

// openPRTabWithReviewThreads opens reviewThreadsPR with the PR tab focused.
func openPRTabWithReviewThreads(t *testing.T) (*App, *fakeGitHub, model.PRRef) {
	t.Helper()
	app, _, fake, _ := newTestApp(t, nil)
	ref := fixtureRef(1)
	pr := reviewThreadsPR(ref)
	pr.ViewerCanReact = true
	openDetailForComposer(t, app, fake, pr)
	return app, fake, ref
}

// focusPRTabBlock moves the PR tab's cursor onto the block with the given ID.
func focusPRTabBlock(t *testing.T, app *App, id string) {
	t.Helper()
	act(app.app, func() {
		idx := detailSelectableIndex(app.prView.Rows(), id)
		if idx < 0 {
			t.Errorf("PR tab has no selectable block %q", id)
			return
		}
		app.prView.SetCursor(idx)
	})
}

// TestPRTabReplyOnThreadBlock covers "r" and "c" on a thread block, and
// that sending goes through AddThreadReply for that thread.
func TestPRTabReplyOnThreadBlock(t *testing.T) {
	t.Parallel()

	for _, key := range []rune{'r', 'c'} {
		t.Run(string(key), func(t *testing.T) {
			t.Parallel()
			app, fake, ref := openPRTabWithReviewThreads(t)
			focusPRTabBlock(t, app, "thread:t-single")

			sendRune(app.app, key)
			waitFor(t, app.app, func() bool { return composerOpen(app) })

			if got := query(app.app, func() string { return app.composerTitle.GetText(false) }); got != "Reply to @octocat" {
				t.Fatalf("composer title = %q, want %q", got, "Reply to @octocat")
			}
			wantKey := drafts.Key{PR: ref.Key(), Kind: drafts.KindReply, Anchor: "t-single"}
			if got := query(app.app, func() drafts.Key { return app.composerTarget.draftKey }); got != wantKey {
				t.Fatalf("composer draft key = %+v, want %+v", got, wantKey)
			}

			typeAndSend(app, "thanks")
			waitFor(t, app.app, func() bool { return app.overlay == "choice" })
			sendSpecial(app.app, tcell.KeyEnter)
			waitFor(t, app.app, func() bool { return len(fake.AddThreadReplyCalls()) == 1 })
			if got := fake.AddThreadReplyCalls()[0].threadID; got != "t-single" {
				t.Fatalf("AddThreadReply threadID = %q, want t-single", got)
			}
		})
	}
}

// TestPRTabXTogglesResolvedOnThreadBlock covers "x" both ways.
func TestPRTabXTogglesResolvedOnThreadBlock(t *testing.T) {
	t.Parallel()

	app, fake, _ := openPRTabWithReviewThreads(t)

	focusPRTabBlock(t, app, "thread:t-single")
	sendRune(app.app, 'x')
	waitFor(t, app.app, func() bool { return len(fake.ResolveThreadIDs()) == 1 })
	if got := fake.ResolveThreadIDs()[0]; got != "t-single" {
		t.Fatalf("ResolveThread id = %q, want t-single", got)
	}

	focusPRTabBlock(t, app, "thread:t-resolved")
	sendRune(app.app, 'x')
	waitFor(t, app.app, func() bool { return len(fake.UnresolveThreadIDs()) == 1 })
	if got := fake.UnresolveThreadIDs()[0]; got != "t-resolved" {
		t.Fatalf("UnresolveThread id = %q, want t-resolved", got)
	}
}

// TestPRTabEditDeleteReactOnThreadBlock covers "e", "d" and "a" on a thread
// with a single own comment.
func TestPRTabEditDeleteReactOnThreadBlock(t *testing.T) {
	t.Parallel()

	t.Run("edit", func(t *testing.T) {
		t.Parallel()
		app, _, _ := openPRTabWithReviewThreads(t)
		focusPRTabBlock(t, app, "thread:t-single")
		sendRune(app.app, 'e')
		waitFor(t, app.app, func() bool { return composerOpen(app) })
		if got := query(app.app, func() string { return composerText(app) }); got != "own comment" {
			t.Fatalf("edit composer text = %q, want the comment body", got)
		}
	})
	t.Run("delete", func(t *testing.T) {
		t.Parallel()
		app, _, _ := openPRTabWithReviewThreads(t)
		focusPRTabBlock(t, app, "thread:t-single")
		sendRune(app.app, 'd')
		waitFor(t, app.app, func() bool { return app.overlay == "confirm" })
	})
	t.Run("react", func(t *testing.T) {
		t.Parallel()
		app, _, _ := openPRTabWithReviewThreads(t)
		focusPRTabBlock(t, app, "thread:t-single")
		sendRune(app.app, 'a')
		waitFor(t, app.app, func() bool { return app.overlay == "reaction" })
		if got := query(app.app, func() string { return app.reactionSubjectID }); got != "RC_own" {
			t.Fatalf("reaction subject = %q, want RC_own", got)
		}
	})
}

// TestPRTabThreadKeysOffThreadBlock covers "r"/"x" toasting off a thread
// block and "c" still opening the general comment composer.
func TestPRTabThreadKeysOffThreadBlock(t *testing.T) {
	t.Parallel()

	for _, key := range []rune{'r', 'x'} {
		t.Run(string(key), func(t *testing.T) {
			t.Parallel()
			app, fake, _ := openPRTabWithReviewThreads(t)
			focusPRTabBlock(t, app, "description")
			sendRune(app.app, key)
			waitFor(t, app.app, func() bool { return containsSubstring(app.statusBar.toast, "not on a comment thread") })
			if composerOpen(app) || len(fake.ResolveThreadIDs())+len(fake.UnresolveThreadIDs()) != 0 {
				t.Fatal("must neither open a composer nor resolve anything")
			}
		})
	}

	t.Run("c", func(t *testing.T) {
		t.Parallel()
		app, _, ref := openPRTabWithReviewThreads(t)
		focusPRTabBlock(t, app, "description")
		sendRune(app.app, 'c')
		waitFor(t, app.app, func() bool { return composerOpen(app) })
		if got := query(app.app, func() drafts.Key { return app.composerTarget.draftKey }); got.Kind == drafts.KindReply || got.PR != ref.Key() {
			t.Fatalf("draft key = %+v, want the general comment key", got)
		}
	})
}
