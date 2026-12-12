package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/hirano00o/gprt/internal/ui/editor"
	"github.com/hirano00o/gprt/internal/ui/keys"
	"github.com/hirano00o/gprt/internal/ui/theme"
)

// ClipboardWriter puts text on the user's clipboard. *clipboard.Writer
// implements it; the interface lets tests substitute a fake.
type ClipboardWriter interface {
	Write(text string) error
}

// currentScreen returns the tcell screen captured by the last draw, or a nil
// interface before the first draw. It is read from the yank callback, which
// runs on the UI goroutine — the same one that draws and writes a.screen —
// so no locking is needed. Any other goroutine must not call it.
func (a *App) currentScreen() tcell.Screen {
	return a.screen
}

// Screen is currentScreen for main's clipboard wiring (the clipboard writer
// is built before the App exists).
func (a *App) Screen() tcell.Screen { return a.currentScreen() }

// openCopyView shows the raw text of the PR-tab block under the cursor in a
// read-only editor, so part of it can be selected (v/V) and yanked (y) to
// the clipboard.
func (a *App) openCopyView() {
	source, ok := a.currentPRTabBlockSource()
	if !ok || strings.TrimSpace(source) == "" {
		a.showToast("nothing to copy in this block", theme.Warning)
		return
	}
	ref, ok := a.deps.Store.CurrentRef()
	if !ok || a.overlay != "" {
		return
	}
	a.copyViewReturnFocus = a.app.GetFocus()
	a.copyViewRef = ref
	a.overlay = "copyview"

	a.copyViewEditor = editor.New(editor.Options{
		ReadOnly: true,
		OnYank:   a.onCopyViewYank,
		OnAction: a.onCopyViewAction,
	})
	a.copyViewEditor.SetText(source)

	flex := tview.NewFlex().SetDirection(tview.FlexRow)
	flex.AddItem(a.copyViewEditor, 0, 1, true)
	flex.SetBorder(true).SetTitle(" Copy — v/V select, y copy, q close ")
	a.root.AddPage("copyview", flex, true, true)
	a.app.SetFocus(a.copyViewEditor)
}

// closeCopyView removes the copy view and restores focus. The guard is the
// view's own field, and overlay/focus are left alone while a confirm is
// stacked on top, like closeReactionPicker.
func (a *App) closeCopyView() {
	if a.copyViewEditor == nil {
		return
	}
	a.root.RemovePage("copyview")
	a.copyViewEditor = nil
	if a.overlay == "confirm" {
		return
	}
	a.overlay = ""
	if a.copyViewReturnFocus != nil {
		a.app.SetFocus(a.copyViewReturnFocus)
	}
}

// closeCopyViewIfWrongPR closes the view once the open pull request is no
// longer the one it was opened for.
func (a *App) closeCopyViewIfWrongPR() {
	if a.copyViewEditor == nil {
		return
	}
	if ref, ok := a.deps.Store.CurrentRef(); !ok || ref != a.copyViewRef {
		a.closeCopyView()
	}
}

// onCopyViewYank writes yanked text to the clipboard. It runs inside the
// editor's key handling, and closing the view there is safe: the editor
// only re-renders its own status row afterwards, and routeCopyViewKey stops
// feeding keys once copyViewEditor is nil.
func (a *App) onCopyViewYank(text string) {
	if a.deps.Clipboard == nil {
		a.showErrorToast("copy: clipboard not configured")
		return
	}
	if err := a.deps.Clipboard.Write(text); err != nil {
		a.showErrorToast("copy: " + err.Error())
		return
	}
	a.closeCopyView()
	a.showToast(fmt.Sprintf("copied %d chars", utf8.RuneCountInString(text)), theme.Success)
}

// onCopyViewAction closes the view on :q / :q!; Ctrl-s has nothing to send.
func (a *App) onCopyViewAction(act editor.Action) {
	switch act.Kind {
	case editor.CloseRequested, editor.DiscardRequested:
		a.closeCopyView()
	}
}

// routeCopyViewKey handles the "copyview" overlay: q and Esc in normal mode
// close it; everything else (including Esc in visual mode, which ends the
// selection) goes to the editor. Returns right after any close:
// keys.Normalize can expand one event into several keys.
func (a *App) routeCopyViewKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		if a.copyViewEditor == nil {
			return nil
		}
		if a.copyViewEditor.Vim().Mode() == editor.ModeNormal && (isEscKey(k) || isPlainRune(k, 'q')) {
			a.closeCopyView()
			return nil
		}
		a.copyViewEditor.HandleKey(k, ev)
	}
	return nil
}
