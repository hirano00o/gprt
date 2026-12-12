package ui

import (
	"errors"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v2"
)

type fakeClipboard struct {
	mu    sync.Mutex
	texts []string
	err   error
}

func (f *fakeClipboard) Write(text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.texts = append(f.texts, text)
	return nil
}

func (f *fakeClipboard) written() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

// openCopyViewFor opens a PR whose description and first comment carry the
// given bodies, with fake as the clipboard, and focuses block.
func openCopyViewFor(t *testing.T, desc, comment, block string, fake *fakeClipboard) *App {
	t.Helper()
	app, _, store, _ := newTestApp(t, nil)
	act(app.app, func() { app.deps.Clipboard = fake })
	pr := fixtureDetailPR(fixtureRef(1))
	pr.Body = desc
	pr.Timeline[0].IssueComment.Body = comment
	openDetailForComposer(t, app, store, pr)
	focusPRTabBlock(t, app, block)
	sendRune(app.app, 'y')
	return app
}

// copyViewOpen and toastHas read App state directly: call them on the UI
// goroutine (inside waitFor), or through viewOpenNow outside it.
func copyViewOpen(app *App) bool {
	return app.overlay == "copyview" && app.copyViewEditor != nil
}

func toastHas(app *App, s string) bool {
	return containsSubstring(app.statusBar.toast, s)
}

func viewOpenNow(app *App) bool {
	return query(app.app, func() bool { return copyViewOpen(app) })
}

func TestCopyViewOpensWithBlockText(t *testing.T) {
	t.Parallel()
	app := openCopyViewFor(t, "line one\nline two", "c", "description", &fakeClipboard{})
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	if got := query(app.app, func() string { return app.copyViewEditor.Text() }); got != "line one\nline two" {
		t.Errorf("text = %q", got)
	}
	if !query(app.app, func() bool { return app.copyViewEditor.HasFocus() }) {
		t.Error("editor not focused")
	}
}

func TestCopyViewEmptyBlockToasts(t *testing.T) {
	t.Parallel()
	app := openCopyViewFor(t, "  \n", "c", "description", &fakeClipboard{})
	waitFor(t, app.app, func() bool { return toastHas(app, "nothing to copy") })
	if viewOpenNow(app) {
		t.Error("copy view opened for an empty block")
	}
}

func TestCopyViewLinewiseYank(t *testing.T) {
	t.Parallel()
	fake := &fakeClipboard{}
	app := openCopyViewFor(t, "line one\nline two", "c", "description", fake)
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	sendRune(app.app, 'V')
	sendRune(app.app, 'y')
	waitFor(t, app.app, func() bool { return len(fake.written()) == 1 })
	if got := fake.written()[0]; got != "line one\n" && got != "line one" {
		t.Errorf("copied %q, want the first line", got)
	}
	waitFor(t, app.app, func() bool { return !copyViewOpen(app) && toastHas(app, "copied ") })
	if query(app.app, func() bool { return app.overlay != "" || app.app.GetFocus() != app.prView }) {
		t.Error("focus/overlay not restored to the PR tab")
	}
}

func TestCopyViewCharwiseYank(t *testing.T) {
	t.Parallel()
	fake := &fakeClipboard{}
	app := openCopyViewFor(t, "hello world", "c", "description", fake)
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	sendRune(app.app, 'v')
	sendRune(app.app, 'e')
	sendRune(app.app, 'y')
	waitFor(t, app.app, func() bool { return len(fake.written()) == 1 })
	if got := fake.written()[0]; got != "hello" {
		t.Errorf("copied %q, want hello", got)
	}
	waitFor(t, app.app, func() bool { return toastHas(app, "copied 5 chars") })
}

func TestCopyViewWriteErrorKeepsViewOpen(t *testing.T) {
	t.Parallel()
	fake := &fakeClipboard{err: errors.New("boom")}
	app := openCopyViewFor(t, "hello", "c", "description", fake)
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	sendRune(app.app, 'V')
	sendRune(app.app, 'y')
	waitFor(t, app.app, func() bool { return toastHas(app, "copy: boom") })
	if !viewOpenNow(app) {
		t.Error("view closed after a failed copy")
	}
}

func TestCopyViewNilClipboardToasts(t *testing.T) {
	t.Parallel()
	app := openCopyViewFor(t, "hello", "c", "description", nil)
	act(app.app, func() { app.deps.Clipboard = nil })
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	sendRune(app.app, 'V')
	sendRune(app.app, 'y')
	waitFor(t, app.app, func() bool { return toastHas(app, "clipboard not configured") })
	if !viewOpenNow(app) {
		t.Error("view closed without a clipboard")
	}
}

func TestCopyViewQuitKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		send func(app *App)
	}{
		{"q", func(app *App) { sendRune(app.app, 'q') }},
		{"esc", func(app *App) { sendSpecial(app.app, tcell.KeyEsc) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := openCopyViewFor(t, "hello", "c", "description", &fakeClipboard{})
			waitFor(t, app.app, func() bool { return copyViewOpen(app) })
			tc.send(app)
			waitFor(t, app.app, func() bool { return !copyViewOpen(app) })
			if query(app.app, func() bool { return app.app.GetFocus() != app.prView }) {
				t.Error("focus not back on the PR tab")
			}
		})
	}
}

func TestCopyViewEscInVisualOnlyEndsSelection(t *testing.T) {
	t.Parallel()
	app := openCopyViewFor(t, "hello", "c", "description", &fakeClipboard{})
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	sendRune(app.app, 'v')
	sendSpecial(app.app, tcell.KeyEsc)
	if !viewOpenNow(app) {
		t.Fatal("Esc in visual mode closed the view")
	}
	sendSpecial(app.app, tcell.KeyEsc)
	waitFor(t, app.app, func() bool { return !copyViewOpen(app) })
}

func TestCopyViewIsReadOnly(t *testing.T) {
	t.Parallel()
	app := openCopyViewFor(t, "hello", "c", "description", &fakeClipboard{})
	waitFor(t, app.app, func() bool { return copyViewOpen(app) })
	sendRune(app.app, 'i')
	sendRune(app.app, 'x')
	sendRune(app.app, 'x')
	if got := query(app.app, func() string { return app.copyViewEditor.Text() }); got != "hello" {
		t.Errorf("text = %q, want unchanged", got)
	}
}
