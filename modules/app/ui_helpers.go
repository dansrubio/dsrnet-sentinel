// modules/app/ui_helpers.go
// Reusable interactive controls: search fields, copy chips and filter summaries.
// Used by the page builders; depends on gtkui and the app translations.
package main

import (
	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
)

// searchEntry builds a full-width search field that calls onChanged with the
// current text every time it changes. Entering text never rebuilds the field.
func (a *app) searchEntry(initial string, onChanged func(string)) *gtkui.Entry {
	entry := gtkui.NewEntry(initial)
	entry.SetPlaceholder(a.tr("search.placeholder"))
	entry.SetHExpand(true)
	entry.ConnectChanged(func() { onChanged(entry.GetText()) })
	return entry
}

// searchToolbar wraps a search field (and optional extra controls) in a light
// toolbar card so every list shares the same visual rhythm.
func searchToolbar(entry *gtkui.Entry, extra ...gtkui.Widgetter) *gtkui.Box {
	bar := card()
	bar.AddCSSClass("toolbar")
	bar.Append(entry)
	for _, w := range extra {
		bar.Append(w)
	}
	return bar
}

// newCopyChip creates a compact "Copy" button. title and text are evaluated
// when clicked and when the tooltip is refreshed, so reused rows can update
// their data without rebuilding the button.
func (a *app) newCopyChip(title, text func() string) *gtkui.Button {
	btn := gtkui.NewButton()
	btn.AddCSSClass("copy-chip")
	content := gtkui.NewBox(false, 6)
	content.Append(gtkui.NewImageFromIconName("edit-copy-symbolic"))
	content.Append(newLabel(a.tr("row.copy"), ""))
	btn.SetChild(content)
	btn.ConnectClicked(func() {
		if a.win != nil {
			a.win.CopyText(text())
		}
		if a.statusLabel != nil {
			a.statusLabel.SetText(a.tr("row.copied"))
		}
	})
	return btn
}

// filteredSummary appends the "X of Y" count when a query hides some rows.
func (a *app) filteredSummary(base string, shown, total int) string {
	if shown == total {
		return base
	}
	return joinNonEmpty(" · ", base, a.tr("list.filtered", shown, total))
}

// noMatchesText is the empty-state message used when a filter hides all rows.
func (a *app) noMatchesText(query string) string {
	return a.tr("list.noMatches", query)
}
