package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/hirano00o/gprt/internal/model"
	"github.com/hirano00o/gprt/internal/ui/editor"
	"github.com/hirano00o/gprt/internal/ui/keys"
	"github.com/hirano00o/gprt/internal/ui/theme"
)

// handleKey is the App's single app.SetInputCapture function: every key
// event is canonicalized, normalized and routed here before any primitive
// sees it.
// Ctrl-C quits immediately, unless a mutation is in flight, in which case
// it asks for confirmation first (see quitWithConfirmIfMutating) —
// regardless of what has focus, including the composer, so a composer's
// own routing never needs to special-case it itself. Everywhere else, a
// focused text-entry field (filter or command line) gets everything
// except Esc/Enter/history keys forwarded unchanged; the composer (when
// open and focused) gets everything except its own Ctrl-w chords (see
// routeComposerKey); an open overlay only responds to q/Esc; otherwise
// every key feeds the Sequencer and resolved actions dispatch.
func (a *App) handleKey(ev *tcell.EventKey) *tcell.EventKey {
	if ev = keys.Canonicalize(ev); ev == nil {
		return nil
	}
	normalized := keys.Normalize(ev)
	if containsCtrlC(normalized) {
		// Ctrl-C bypasses routeComposerKey entirely (it is handled here,
		// before the composer-focus check below, regardless of what has
		// focus), so a Ctrl-w chord left pending from a keystroke just
		// before it must be cleared here too — left set, the next
		// ordinary key typed into the composer afterward (once any
		// confirm dialog this shows is dismissed) would otherwise be
		// misread as that chord's own continuation.
		a.composerCtrlWPending = false
		a.quitWithConfirmIfMutating()
		return nil
	}
	// Every focus, tab, filter, command-line and overlay change originates
	// from a key event, so re-rendering the status bar once per event is
	// what keeps its hint text in step with the focused pane.
	defer a.renderStatusBar(a.spinnerFrame)

	switch a.app.GetFocus() {
	case a.filterInput:
		return a.routeFilterKey(ev, normalized)
	case a.cmdLine:
		return a.routeCommandKey(ev, normalized)
	case a.searchInput:
		return a.routeSearchKey(ev, normalized)
	case a.helpSearchInput:
		return a.routeHelpSearchKey(ev, normalized)
	}
	// Not a switch case: tview.Flex.Focus (which Editor inherits, like
	// tview.Form) delegates keyboard focus straight down to its TextArea
	// child, so Application.GetFocus() itself never equals a.composerEditor
	// — see Editor.HasFocus's own doc comment.
	if a.composerEditor != nil && a.composerEditor.HasFocus() {
		return a.routeComposerKey(ev, normalized)
	}

	if a.overlay != "" {
		switch a.overlay {
		case "confirm":
			// A confirm dialog is a real focused *tview.Modal, not a
			// scrollable TextView like help/messages: returning ev lets
			// tview's own event loop hand it straight to the Modal's
			// native InputHandler (arrow keys/Enter to pick a button,
			// Escape to cancel), rather than routeOverlayKey's
			// q/Esc-only handling, which would otherwise swallow every
			// key the Modal itself needs. This is true regardless of how
			// many showConfirm frames are stacked (App.confirms) — only
			// the top one is ever focused, and tview.Pages always draws
			// (and delivers input to) the front page's own primitive.
			return ev
		case "choice":
			return a.routeChoiceKey(ev, normalized)
		case "pending":
			return a.routePendingKey(ev, normalized)
		case "threads":
			return a.routeThreadListKey(ev, normalized)
		case "reaction":
			return a.routeReactionKey(ev, normalized)
		case "copyview":
			return a.routeCopyViewKey(ev, normalized)
		case "merge":
			return a.routeMergeKey(ev, normalized)
		case "editform":
			return a.routeEditFormKey(ev, normalized)
		case "editlabels":
			return a.routeEditLabelsKey(ev, normalized)
		case "editreviewers":
			return a.routeEditReviewersKey(ev, normalized)
		case "createform":
			return a.routeCreateFormKey(ev, normalized)
		default:
			return a.routeOverlayKey(ev, normalized)
		}
	}

	// wasVisual is captured before the visual-Esc block below (which may
	// call EndVisual) so the search-clear block after it can tell "no
	// visual selection was active for this keypress" apart from "the
	// visual-Esc block above just ended one" — checking InVisual() again
	// after EndVisual has already flipped it to false would let a single
	// Esc do both jobs at once, contradicting the "only one Esc job per
	// keypress" rule both blocks document.
	wasVisual := a.app.GetFocus() == a.diffView && a.diffView.InVisual()

	// Ending an active visual selection on the diff needs its own, earlier
	// check: Esc is not a dispatchable Action, so it would never otherwise
	// reach diffView.EndVisual(). It still falls through to the Sequencer
	// feed below (rather than returning immediately) so Esc keeps doing
	// its usual job there too — resetting any pending multi-key prefix
	// (see keys.validateSequenceStart) — since skipping that would let a
	// half-typed sequence like "z" (a prefix of za/zM/zR/zh/zl) survive
	// across the Esc keypress and combine with whatever key comes next.
	if wasVisual {
		for _, k := range normalized {
			if isEscKey(k) {
				a.diffView.EndVisual()
				break
			}
		}
	}

	// Esc on the diff also clears an active "/" search highlight, for the
	// same reason as the visual-selection block above: ClearSearch is not
	// reachable through a dispatchable Action either. Gated on !wasVisual
	// (not a live InVisual() check — see wasVisual's own doc comment above):
	// only one Esc job happens per keypress, ending the visual selection
	// first if both apply, and clearing the search on a following, separate
	// Esc. searchMatches/searchPattern are deliberately left alone (see
	// DiffView.ClearSearch's own doc comment) so n/N still work afterward —
	// diffSearchStep re-enables the highlight via SetSearch before it jumps.
	// Falls through to the Sequencer below for the same reason the
	// visual-Esc block does: a half-typed prefix sequence (e.g. "z") must
	// not survive across this Esc.
	if a.app.GetFocus() == a.diffView && !wasVisual && a.diffView.HasSearch() {
		for _, k := range normalized {
			if isEscKey(k) {
				a.diffView.ClearSearch()
				break
			}
		}
	}

	ctxs := a.currentContexts()
	anyConsumed := false
	for _, k := range normalized {
		res := a.seq.Feed(k, ctxs)
		if res.Consumed {
			anyConsumed = true
			if res.Action != "" {
				a.dispatch(res.Action, res.Count)
			}
		}
	}
	if !anyConsumed {
		// No context bound (or mid-sequence toward) this key at all: let it
		// fall through to whatever has focus. list.down/up/top/bottom/
		// half_down/half_up (j/k/gg/G/Ctrl-d/Ctrl-u) are bound in every
		// movable context, including ContextFiles (see keys.defaultTable's
		// own doc comment), so they are consumed above and reach the tree
		// via focusedListPane's treeMovablePane rather than this fallthrough
		// at all. A key genuinely unbound in every context (arrows, Home/End,
		// mouse-adjacent keys, ...) still falls through here to whatever has
		// focus; for the ListView-backed list, the PR tab, the tree, and the
		// DiffView, none of which act on a forwarded key they do not already
		// bind themselves, this is harmless either way.
		return ev
	}
	return nil
}

func containsCtrlC(normalized []keys.Key) bool {
	for _, k := range normalized {
		if k.Kind == keys.KindRune && k.Rune == 'c' && k.Mod == tcell.ModCtrl {
			return true
		}
	}
	return false
}

func isEscKey(k keys.Key) bool {
	return k.Kind == keys.KindSpecial && k.Special == tcell.KeyEsc
}

func isEnterKey(k keys.Key) bool {
	return k.Kind == keys.KindSpecial && k.Special == tcell.KeyEnter
}

// routeFilterKey handles the filter InputField: Esc clears and closes it,
// Enter keeps the typed filter and closes it, everything else is left to
// the InputField's own InputHandler.
func (a *App) routeFilterKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		switch {
		case isEscKey(k):
			a.closeFilter(false)
			return nil
		case isEnterKey(k):
			a.closeFilter(true)
			return nil
		}
	}
	return ev
}

// routeCommandKey handles the ":" command InputField: Esc cancels, Enter
// submits, Up/Down cycle through history; everything else is left to the
// InputField's own InputHandler.
func (a *App) routeCommandKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		switch {
		case isEscKey(k):
			a.closeCommandLine()
			return nil
		case isEnterKey(k):
			a.submitCommand()
			return nil
		case k.Kind == keys.KindSpecial && k.Special == tcell.KeyUp:
			a.historyPrev()
			return nil
		case k.Kind == keys.KindSpecial && k.Special == tcell.KeyDown:
			a.historyNext()
			return nil
		}
	}
	return ev
}

// routeSearchKey handles the "/" diff-search InputField: Esc cancels
// (closeDiffSearch, leaving any already-active search untouched), Enter
// runs it (submitDiffSearch); everything else is left to the InputField's
// own InputHandler. Mirrors routeCommandKey, minus history — a diff search
// has no equivalent of the command line's Up/Down recall.
func (a *App) routeSearchKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		switch {
		case isEscKey(k):
			a.closeDiffSearch()
			return nil
		case isEnterKey(k):
			a.submitDiffSearch()
			return nil
		}
	}
	return ev
}

// routeHelpSearchKey handles the help overlay's own "/" search InputField:
// Esc returns focus to the help TextView (closeHelpSearch — not
// restoreFocus, since the outer overlay's own savedFocus must survive
// until the overlay itself closes), Enter runs it (submitHelpSearch);
// everything else is left to the InputField's own InputHandler.
func (a *App) routeHelpSearchKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		switch {
		case isEscKey(k):
			a.closeHelpSearch()
			return nil
		case isEnterKey(k):
			a.submitHelpSearch()
			return nil
		}
	}
	return ev
}

// routeOverlayKey handles a help/messages overlay: q or Esc close it
// (pressing "?" again also closes the help overlay specifically, toggling
// it like the key that opened it); every other key is returned unchanged
// so the overlay's own scrollable TextView can handle it (j/k/gg/G,
// PgUp/PgDn, ...).
func (a *App) routeOverlayKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	// "/"/n/N inside the help overlay open/cycle its own search, checked
	// before the close handling below so they never fall through to it —
	// "messages" (the only other overlay routed here) has no search of its
	// own and is untouched.
	if a.overlay == "help" {
		for _, k := range normalized {
			isRune := k.Kind == keys.KindRune && k.Mod == tcell.ModNone
			switch {
			case isRune && k.Rune == '/':
				a.openHelpSearch()
				return nil
			case isRune && k.Rune == 'n' && a.helpMatchCount > 0:
				a.helpSearchStep(1)
				return nil
			case isRune && k.Rune == 'N' && a.helpMatchCount > 0:
				a.helpSearchStep(-1)
				return nil
			}
		}
	}
	for _, k := range normalized {
		isRune := k.Kind == keys.KindRune && k.Mod == tcell.ModNone
		closes := isEscKey(k) ||
			(isRune && k.Rune == 'q') ||
			(a.overlay == "help" && isRune && k.Rune == '?')
		if closes {
			a.closeOverlay()
			return nil
		}
	}
	return ev
}

// routeChoiceKey handles the "choice" overlay (dialogs.go's
// showChoiceMenu): j/k move the selection, Enter chooses the current item,
// q/Esc cancel. Every key is consumed (nil returned) while the menu is
// open, matching routeOverlayKey's own confirm-dialog-adjacent shape.
//
// A close (Enter/q/Esc) returns immediately instead of continuing the loop:
// keys.Normalize can expand one raw event into more than one Key (Alt+rune
// -> [Esc, rune], and tcell itself reports a printable key typed within
// ~50ms of Esc as Alt+that-key on some terminals) — continuing after
// closeChoiceMenu has nilled a.choiceMenu would feed the remaining key(s)
// to moveListSelection/GetCurrentItem against a nil *tview.List.
func (a *App) routeChoiceKey(_ *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		switch {
		case isEscKey(k), isPlainRune(k, 'q'):
			a.closeChoiceMenu(false, -1)
			return nil
		case isEnterKey(k):
			a.closeChoiceMenu(true, a.choiceMenu.GetCurrentItem())
			return nil
		case isPlainRune(k, 'j'):
			moveListSelection(a.choiceMenu, 1)
		case isPlainRune(k, 'k'):
			moveListSelection(a.choiceMenu, -1)
		}
	}
	return nil
}

// moveListSelection moves list's current item by delta (+1/-1), clamped to
// its item range — j/k navigation for the small tview.List-backed overlays
// (the choice menu, the pending list) that do not otherwise bind j/k
// themselves.
func moveListSelection(list *tview.List, delta int) {
	count := list.GetItemCount()
	if count == 0 {
		return
	}
	next := list.GetCurrentItem() + delta
	if next < 0 {
		next = 0
	}
	if next >= count {
		next = count - 1
	}
	list.SetCurrentItem(next)
}

// currentContexts returns the context list Sequencer.Feed resolves the
// current keypress against: whatever pane has focus, falling back to
// ContextGlobal.
func (a *App) currentContexts() []keys.Context {
	switch a.app.GetFocus() {
	case a.listView:
		return []keys.Context{keys.ContextList, keys.ContextGlobal}
	case a.prView:
		// ContextPR first: it and ContextComment carry identical
		// bindings for comment/thread actions (diff.comment,
		// comment.edit, comment.delete, comment.react — see
		// keys.defaultTable), so resolving through ContextPR alone
		// covers both without needing to first determine whether the
		// cursor is actually on a comment block.
		return []keys.Context{keys.ContextPR, keys.ContextDetail, keys.ContextGlobal}
	case a.treeView:
		return []keys.Context{keys.ContextFiles, keys.ContextGlobal}
	case a.diffView:
		// ContextDiff first, so "c" (bound in both ContextDiff, as
		// diff.comment, and ContextThread, as thread.reply) always
		// resolves to diff.comment here — dispatch's own ActionDiffComment
		// case then decides between "new comment"/"reply" from the
		// cursor's actual row (see diffCommentOrReply), matching
		// docs/KEYBINDINGS.md footnote 2 ("one physical key ... does not
		// introduce a third action ID"). ContextThread/ContextComment are
		// always included (not only when the cursor happens to be on a
		// thread row) so "r"/"x"/"e"/"d" — none of which ContextDiff binds
		// at all — resolve to their thread/comment actions regardless of
		// cursor position; each handler itself toasts when the cursor is
		// not actually on a thread, rather than the key falling through
		// unconsumed with no feedback at all.
		return []keys.Context{keys.ContextDiff, keys.ContextThread, keys.ContextComment, keys.ContextGlobal}
	default:
		return []keys.Context{keys.ContextGlobal}
	}
}

// movablePane is the subset of widget.ListView's/widget.DiffView's movement
// API (plus treeMovablePane's native-key-synthesising adaptation of it) that
// list.down/up/top/bottom/half_down/half_up/page_down/page_up dispatch to,
// so those actions route to whichever movable pane currently has focus (the
// PR list, the PR tab's DetailView, the Files tab's tree, or its DiffView)
// rather than always moving the list.
type movablePane interface {
	MoveBy(n int)
	MoveTop()
	MoveBottom()
	MoveHalfPage(dir int)
	MovePage(dir int)
}

// noopMovablePane discards every movement: the default focusedListPane
// result when no movable pane has focus at all, so a list movement key
// bound in ContextDetail/ContextDiff does nothing rather than silently
// moving the PR list in the background.
type noopMovablePane struct{}

func (noopMovablePane) MoveBy(int)       {}
func (noopMovablePane) MoveTop()         {}
func (noopMovablePane) MoveBottom()      {}
func (noopMovablePane) MoveHalfPage(int) {}
func (noopMovablePane) MovePage(int)     {}

// focusedListPane returns the movable pane that currently has focus (the PR
// list, the PR tab's DetailView, the Files tab's tree — wrapped in a
// treeMovablePane, see files.go — or its DiffView), or a no-op pane when
// none does.
func (a *App) focusedListPane() movablePane {
	switch a.app.GetFocus() {
	case a.listView:
		return a.listView
	case a.prView:
		return a.prView
	case a.treeView:
		return treeMovablePane{tree: a.treeView}
	case a.diffView:
		return a.diffView
	default:
		return noopMovablePane{}
	}
}

// dispatch runs the effect of a resolved Action.
func (a *App) dispatch(action keys.Action, count int) {
	switch action {
	case keys.ActionListDown:
		a.focusedListPane().MoveBy(count)
	case keys.ActionListUp:
		a.focusedListPane().MoveBy(-count)
	case keys.ActionListTop:
		a.focusedListPane().MoveTop()
	case keys.ActionListBottom:
		a.focusedListPane().MoveBottom()
	case keys.ActionListHalfDown:
		a.focusedListPane().MoveHalfPage(1)
	case keys.ActionListHalfUp:
		a.focusedListPane().MoveHalfPage(-1)
	case keys.ActionListPageDown:
		a.focusedListPane().MovePage(1)
	case keys.ActionListPageUp:
		a.focusedListPane().MovePage(-1)
	case keys.ActionListFilter:
		a.openFilter()
	case keys.ActionListOpen:
		if a.app.GetFocus() == a.treeView {
			a.treeOpen()
		} else {
			a.listView.Select()
		}
	case keys.ActionGlobalFocusLeft:
		a.focusPrevPane()
	case keys.ActionGlobalFocusRight:
		a.focusNextPane()
	case keys.ActionGlobalToggleList:
		a.toggleListColumn()
	case keys.ActionGlobalReload:
		a.reload()
	case keys.ActionGlobalOpenBrowser:
		a.openCurrentInBrowser()
	case keys.ActionGlobalHelp:
		a.openHelp()
	case keys.ActionGlobalQuit:
		a.quitWithConfirmIfMutating()
	case keys.ActionGlobalCommand:
		a.openCommandLine()
	case keys.ActionDetailOpenLink:
		if a.app.GetFocus() == a.prView {
			a.openLinkInCurrentBlock()
		}
	case keys.ActionDetailCopy:
		if a.app.GetFocus() == a.prView {
			a.openCopyView()
		}
	case keys.ActionDetailTabNext:
		a.nextTab()
	case keys.ActionDetailTabPrev:
		a.prevTab()
	case keys.ActionFilesToggleTree:
		a.toggleTree()
	case keys.ActionDiffExpand:
		a.expandGapAtCursor()
	case keys.ActionDiffVisual:
		// V toggles, as vim's own visual-line mode does.
		if a.diffView.InVisual() {
			a.diffView.EndVisual()
		} else {
			a.diffView.StartVisual()
		}
	case keys.ActionDiffFold:
		a.diffView.ToggleFoldAtCursor()
	case keys.ActionDiffUnfoldAll:
		a.diffView.FoldAll(false)
	case keys.ActionDiffFoldAll:
		a.diffView.FoldAll(true)
	case keys.ActionDiffScrollLeft, keys.ActionDiffScrollRight:
		step := diffScrollStep
		if action == keys.ActionDiffScrollLeft {
			step = -step
		}
		if !a.diffView.ScrollHorizontal(step) {
			msg := "horizontal scroll is off while wrapping"
			if key, ok := a.deps.Keymap.DisplaySequence(keys.ContextDiff, keys.ActionDiffToggleWrap); ok {
				msg += " (" + key + " to unwrap)"
			}
			a.showToast(msg, theme.Warning)
		}
	case keys.ActionDiffToggleWrap:
		a.diffView.ToggleWrap()
	case keys.ActionDiffToggleSplit:
		a.diffView.ToggleSplit()
		if a.diffView.Split() && !a.diffView.SplitShown() {
			a.showToast("pane too narrow for split view", theme.Warning)
		}
	case keys.ActionDiffCursorLeft:
		a.diffView.SetCursorSide(model.DiffSideLeft)
	case keys.ActionDiffCursorRight:
		a.diffView.SetCursorSide(model.DiffSideRight)
	case keys.ActionDiffNextThread:
		if !a.diffView.NextThread() {
			a.stepThread(1)
		}
	case keys.ActionDiffPrevThread:
		if !a.diffView.PrevThread() {
			a.stepThread(-1)
		}
	case keys.ActionDiffNextFile:
		a.stepFile(1)
	case keys.ActionDiffPrevFile:
		a.stepFile(-1)
	case keys.ActionDiffSearch:
		a.openDiffSearch()
	case keys.ActionDiffSearchNext:
		a.diffSearchStep(1)
	case keys.ActionDiffSearchPrev:
		a.diffSearchStep(-1)
	case keys.ActionGlobalFocusDown, keys.ActionGlobalFocusUp:
		a.toggleComposerFocus()
	case keys.ActionDiffComment:
		switch a.app.GetFocus() {
		case a.prView:
			if th, ok := a.currentPRTabThread(); ok {
				a.replyToThread(th)
			} else {
				a.openGeneralCommentComposer()
			}
		case a.diffView:
			a.diffCommentOrReply()
		}
	case keys.ActionDiffCommentFile:
		if a.app.GetFocus() == a.diffView {
			a.diffCommentFile()
		}
	case keys.ActionThreadReply:
		switch a.app.GetFocus() {
		case a.prView:
			a.onPRTabThread(a.replyToThread)
		case a.diffView:
			a.replyToCurrentThread()
		}
	case keys.ActionThreadToggleResolved:
		switch a.app.GetFocus() {
		case a.prView:
			a.onPRTabThread(a.toggleThreadResolved)
		case a.diffView:
			a.toggleCurrentThreadResolved()
		}
	case keys.ActionCommentEdit:
		switch a.app.GetFocus() {
		case a.prView:
			if th, ok := a.currentPRTabThread(); ok {
				a.editThreadComment(th)
			} else {
				a.editCurrentComment()
			}
		case a.diffView:
			a.editCurrentThreadComment()
		}
	case keys.ActionCommentDelete:
		switch a.app.GetFocus() {
		case a.prView:
			if th, ok := a.currentPRTabThread(); ok {
				a.deleteThreadComment(th)
			} else {
				a.deleteCurrentComment()
			}
		case a.diffView:
			a.deleteCurrentThreadComment()
		}
	case keys.ActionPRPending:
		a.openPendingList()
	case keys.ActionPRThreads:
		a.openThreadList()
	case keys.ActionPRSubmit:
		a.openSubmitReviewDialog()
	case keys.ActionPREdit:
		a.openEditPRForm()
	case keys.ActionListNewPR:
		a.openCreatePRForm()
	case keys.ActionCommentReact:
		switch a.app.GetFocus() {
		case a.prView:
			if th, ok := a.currentPRTabThread(); ok {
				a.reactToThreadComment(th)
			} else {
				a.reactToCurrentPRTabBlock()
			}
		case a.diffView:
			a.reactToCurrentThreadComment()
		}
	}
}

// quitWithConfirmIfMutating quits immediately, unless a mutation is
// currently in flight (a comment being sent, edited, or deleted), in
// which case it asks for confirmation first so Ctrl-C can never silently
// discard a mutation the user cannot tell has not landed yet. A second
// Ctrl-C while that confirm is already the top of App.confirms does not
// stack a duplicate — showConfirm itself rejects an identical message
// already on top, rather than this function tracking its own "already
// shown" state.
func (a *App) quitWithConfirmIfMutating() {
	if !a.deps.Store.Mutating() {
		a.quit()
		return
	}
	a.showConfirm("A comment is still being sent. Quit anyway?", "Quit", a.quit)
}

// isPlainRune reports whether k is r typed with no modifier.
func isPlainRune(k keys.Key, r rune) bool {
	return k.Kind == keys.KindRune && k.Rune == r && k.Mod == 0
}

// isCtrlW reports whether k is Ctrl-w.
func isCtrlW(k keys.Key) bool {
	return k.Kind == keys.KindRune && k.Rune == 'w' && k.Mod == tcell.ModCtrl
}

// routeComposerKey handles every key while the composer's editor has
// focus: a pending Ctrl-w (composerCtrlWPending) resolves its own
// h/l/j/k continuation exactly like the rest of the app's Ctrl-w chords
// (focusPrevPane/focusNextPane/toggleComposerFocus) and drops any other
// continuation; a fresh Ctrl-w arms that pending state; everything else —
// including keys that are otherwise global bindings elsewhere, such as
// "q" or "?", which are plain vim keys inside the editor (:q is how the
// composer itself closes) — goes straight to Editor.Handle. Ctrl-C is
// handled earlier, in handleKey, before focus is even considered.
func (a *App) routeComposerKey(ev *tcell.EventKey, normalized []keys.Key) *tcell.EventKey {
	for _, k := range normalized {
		if a.composerCtrlWPending {
			a.composerCtrlWPending = false
			// A form body composer (isFormBodyComposer — the create/edit-PR
			// form's own body composer; the create form is described below,
			// the edit form's own "editform" page behaves the same way) is a
			// no-op for every direction of this chord: even
			// though its containing "createform" root page now stays
			// mounted while the composer is open (see createform.go's
			// openCreatePRBodyComposer), focusPrevPane/focusNextPane are
			// global pane-focus functions with no notion of an open
			// overlay at all — they would still hand focus to the main
			// list/detail layout underneath it, leaving the composer's
			// Flex mounted but unreachable (a.overlay still reads
			// "createform", so the *next* key would then reach
			// routeCreateFormKey instead, a real bug found in review: Ctrl-s
			// from there fell through to the outer form's own Submit). j/k
			// were already safe (toggleComposerFocus is a no-op when
			// composerReturnFocus is nil, cleared for this kind on open),
			// but h/l call the global pane-focus functions directly, with
			// no such guard of their own.
			if a.composerTarget == nil || !isFormBodyComposer(a.composerTarget.kind) {
				switch {
				case isPlainRune(k, 'h'):
					a.focusPrevPane()
				case isPlainRune(k, 'l'):
					a.focusNextPane()
				case isPlainRune(k, 'j'), isPlainRune(k, 'k'):
					a.toggleComposerFocus()
				}
			}
			continue
		}
		// The focus chord only applies outside insert mode: vim's own
		// Ctrl-w there deletes the word before the cursor (already in
		// Vim's insert whitelist, forwarded straight to TextArea, which
		// implements it natively), and every composer test that types
		// through insert mode would otherwise never reach it at all.
		if isCtrlW(k) && a.composerEditor.Vim().Mode() != editor.ModeInsert {
			a.composerCtrlWPending = true
			continue
		}
		// HandleKey, not Handle: ev may itself normalize to more than one
		// key (Alt+rune -> [Esc, rune]), and normalized already reflects
		// that full expansion — calling Handle(ev) again per key here
		// would re-normalize and reprocess the same event once per key
		// already produced from it. Stop as soon as an earlier key in
		// that sequence closes the composer (":q"/Ctrl-s/...), since
		// there would be nothing left to feed the rest to.
		a.composerEditor.HandleKey(k, ev)
		if a.composerEditor == nil {
			break
		}
	}
	return nil
}

// toggleComposerFocus implements Ctrl-w j/Ctrl-w k: it moves focus into
// the composer's editor from wherever composerReturnFocus was captured
// when it opened, or back out to that pane when the editor already has
// focus. A no-op when no composer is open.
func (a *App) toggleComposerFocus() {
	if a.composerEditor == nil {
		return
	}
	if a.composerEditor.HasFocus() {
		if a.composerReturnFocus != nil {
			a.app.SetFocus(a.composerReturnFocus)
		}
		return
	}
	a.app.SetFocus(a.composerEditor)
}
