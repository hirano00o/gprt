package ui

import (
	"github.com/hirano00o/gprt/internal/ui/theme"
	"github.com/hirano00o/gprt/internal/ui/widget"
)

// openLinkInCurrentBlock implements "gx" (detail.open_link): it opens the
// http(s) URL written in the PR-tab block under the cursor in the browser.
// With several URLs a choice menu picks one; with none it toasts.
func (a *App) openLinkInCurrentBlock() {
	var links []string
	if src, ok := a.currentPRTabBlockSource(); ok {
		links = widget.MarkdownLinks(src)
	}
	switch len(links) {
	case 0:
		a.showToast("no link in this block", theme.Warning)
	case 1:
		a.openLink(links[0])
	default:
		ref, _ := a.deps.Store.CurrentRef()
		a.showChoiceMenu("Open link", links, func(i int) {
			if a.stillOnPR(ref) {
				a.openLink(links[i])
			}
		})
	}
}

// openLink opens url in the browser, toasting a failure.
func (a *App) openLink(url string) {
	if err := a.deps.Browser.Open(url); err != nil {
		a.showErrorToast("open browser: " + err.Error())
	}
}
