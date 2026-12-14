package ui

import (
	"sync"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/hirano00o/gprt/internal/browser"
)

// openPRTabWithBodies opens a PR whose description and first issue comment
// carry the given bodies, with a recording browser, and returns an accessor
// for the opened URLs.
func openPRTabWithBodies(t *testing.T, desc, comment string) (*App, func() []string) {
	t.Helper()
	app, _, fake, _ := newTestApp(t, nil)
	var mu sync.Mutex
	var opened []string
	act(app.app, func() {
		app.deps.Browser = &browser.Opener{
			Env:      func(string) string { return "" },
			Fallback: func(u string) error { mu.Lock(); opened = append(opened, u); mu.Unlock(); return nil },
		}
	})
	pr := fixtureDetailPR(fixtureRef(1))
	pr.Body = desc
	pr.Timeline[0].IssueComment.Body = comment
	openDetailForComposer(t, app, fake, pr)
	return app, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), opened...) }
}

func pressGX(app *App) {
	sendRune(app.app, 'g')
	sendRune(app.app, 'x')
}

func TestOpenLinkNoLinkToasts(t *testing.T) {
	t.Parallel()
	app, opened := openPRTabWithBodies(t, "no links here", "nor here")
	focusPRTabBlock(t, app, "description")
	pressGX(app)
	waitFor(t, app.app, func() bool { return containsSubstring(app.statusBar.toast, "no link in this block") })
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %v, want nothing", got)
	}
}

func TestOpenLinkSingleLinkOpensIt(t *testing.T) {
	t.Parallel()
	app, opened := openPRTabWithBodies(t, "d", "see [x](https://one.example/a)")
	focusPRTabBlock(t, app, "timeline:0")
	pressGX(app)
	waitFor(t, app.app, func() bool { return len(opened()) == 1 })
	if got := opened()[0]; got != "https://one.example/a" {
		t.Errorf("opened %q, want https://one.example/a", got)
	}
}

func TestOpenLinkSeveralLinksChooseOne(t *testing.T) {
	t.Parallel()
	app, opened := openPRTabWithBodies(t, "https://a.example and https://b.example", "c")
	focusPRTabBlock(t, app, "description")
	pressGX(app)
	waitFor(t, app.app, func() bool { return app.overlay == "choice" })
	if got := query(app.app, func() int { return app.choiceMenu.GetItemCount() }); got != 2 {
		t.Fatalf("choice items = %d, want 2", got)
	}
	act(app.app, func() { app.choiceMenu.SetCurrentItem(1) })
	sendSpecial(app.app, tcell.KeyEnter)
	waitFor(t, app.app, func() bool { return len(opened()) == 1 })
	if got := opened()[0]; got != "https://b.example" {
		t.Errorf("opened %q, want https://b.example", got)
	}
}
