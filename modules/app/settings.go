// modules/app/settings.go
// The application pages: Settings (refresh, language and themes), and About.
// Used by window.go; depends on prefs.go, i18n.go, avatar.go, modules/platform and the minimal GTK binding (gtkui).
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// segmented is a row of joined buttons where exactly one is selected.
// onSelect runs with the clicked index; the returned function moves the
// selection without running it.
func segmented(labels []string, selected int, onSelect func(int)) (*gtkui.Box, func(int)) {
	row := gtkui.NewBox(false, 0)
	row.AddCSSClass("linked")
	row.SetHAlignStart()
	buttons := make([]*gtkui.Button, len(labels))
	mark := func(i int) {
		for j, b := range buttons {
			if j == i {
				b.AddCSSClass("selected")
			} else {
				b.RemoveCSSClass("selected")
			}
		}
	}
	for i, label := range labels {
		buttons[i] = gtkui.NewButtonWithLabel(label)
		buttons[i].ConnectClicked(func() {
			mark(i)
			onSelect(i)
		})
		row.Append(buttons[i])
	}
	mark(selected)
	return row, mark
}

// palettePicker builds one button per accent colour, each with a real
// Cairo-drawn circle of the colour for the active base. It returns the
// buttons' dots and a function to mark the selected palette.
func palettePicker(lang lang, dark bool, selected int,
	onSelect func(int)) (*gtkui.FlowBox, []*gtkui.ColorDot, func(int)) {
	box := gtkui.NewFlowBox()
	buttons := make([]*gtkui.Button, len(paletteChoices))
	dots := make([]*gtkui.ColorDot, len(paletteChoices))
	mark := func(choice int) {
		for j, b := range buttons {
			if j == choice {
				b.AddCSSClass("selected")
			} else {
				b.RemoveCSSClass("selected")
			}
		}
	}
	for i, id := range paletteChoices {
		row := gtkui.NewBox(false, 8)
		dot := gtkui.NewColorDot(paletteAccent(id, dark), 16)
		dots[i] = dot
		row.Append(dot)
		row.Append(newLabel(lang.t("palette."+id), ""))
		buttons[i] = gtkui.NewButton()
		buttons[i].SetChild(row)
		buttons[i].AddCSSClass("nav-item")
		buttons[i].ConnectClicked(func() {
			mark(i)
			onSelect(i)
		})
		box.Append(buttons[i])
	}
	mark(selected)
	return box, dots, mark
}

// savePrefs persists the preferences, telling the user when that fails.
func (a *app) savePrefs() {
	if err := a.prefs.save(a.prefsPath); err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
		a.statusLabel.SetText(a.tr("status.saveError"))
	}
}

// --- Settings (formerly separate Settings and Options pages) -----------------

func (a *app) buildSettings() *gtkui.Box {
	box := a.page("settings")

	refresh := titledCard(a.tr("settings.refresh"))
	auto := gtkui.NewCheckButtonWithLabel(a.tr("settings.auto"))
	auto.SetActive(a.prefs.AutoRefresh)
	auto.ConnectToggled(func() {
		a.prefs.AutoRefresh = auto.GetActive()
		a.savePrefs()
		if a.prefs.AutoRefresh {
			a.tickCount = 0
			a.refresh()
		}
	})
	refresh.Append(auto)

	refresh.Append(newLabel(a.tr("settings.interval"), "dim"))
	labels := make([]string, len(refreshChoices))
	current := 0
	for i, secs := range refreshChoices {
		labels[i] = fmt.Sprintf("%d s", secs)
		if secs == a.prefs.RefreshSecs {
			current = i
		}
	}
	intervals, markInterval := segmented(labels, current, func(i int) {
		a.prefs.RefreshSecs = refreshChoices[i]
		a.tickCount = 0
		a.savePrefs()
	})
	refresh.Append(intervals)

	language := titledCard(a.tr("settings.language"))
	names := make([]string, len(languages))
	current = 0
	for i, l := range languages {
		names[i] = l.name
		if l.code == a.prefs.Language {
			current = i
		}
	}
	choices, _ := segmented(names, current, func(i int) { a.setLanguage(languages[i].code) })
	language.Append(choices)

	theme := titledCard(a.tr("settings.theme"))
	baseCurrent := 0
	if a.theme.Dark {
		baseCurrent = 1
	}
	paletteCurrent := 0
	for i, id := range paletteChoices {
		if id == a.theme.Palette {
			paletteCurrent = i
		}
	}
	var paletteDots []*gtkui.ColorDot
	updateDots := func(dark bool) {
		for i, dot := range paletteDots {
			dot.SetColor(paletteAccent(paletteChoices[i], dark))
		}
	}
	baseCard := gtkui.NewBox(true, 6)
	baseCard.Append(newLabel(a.tr("settings.themeBase"), "dim"))
	baseLabels := []string{a.tr("theme.light"), a.tr("theme.dark")}
	baseRow, markBase := segmented(baseLabels, baseCurrent, func(i int) {
		base := themeBases[i]
		palette := a.theme.Palette
		if palette == "" {
			palette = defaultThemePalette
		}
		updateDots(base == "dark")
		a.setTheme(themeID(base, palette))
	})
	baseCard.Append(baseRow)
	theme.Append(baseCard)

	paletteBox, dots, markPalette := palettePicker(a.prefs.Language, a.theme.Dark, paletteCurrent, func(i int) {
		a.setTheme(themeID(a.theme.Base, paletteChoices[i]))
	})
	paletteDots = dots
	colorCard := gtkui.NewBox(true, 6)
	colorCard.Append(newLabel(a.tr("settings.themeColor"), "dim"))
	colorCard.Append(paletteBox)
	theme.Append(colorCard)

	source := titledCard(a.tr("settings.source"))
	infoLine(source, a.tr("settings.database"), a.dbPath)
	note := newWrapLabel(a.tr("settings.note"), "dim")

	reset := gtkui.NewButtonWithLabel(a.tr("reset"))
	reset.SetHAlignStart()
	reset.ConnectClicked(func() {
		def := defaultPrefs(a.prefs.Language)
		a.prefs.RefreshSecs, a.prefs.AutoRefresh = def.RefreshSecs, def.AutoRefresh
		markInterval(0) // the default is the first choice
		markBase(0)     // default light base; the language is kept on purpose
		markPalette(0)  // default blue palette
		updateDots(false)
		auto.SetActive(def.AutoRefresh)
		a.setTheme(def.Theme)
		a.savePrefs()
	})
	box.Append(theme)
	box.Append(refresh)
	box.Append(language)
	box.Append(source)
	box.Append(note)
	box.Append(reset)
	return box
}

// --- About -------------------------------------------------------------------

// infoLine appends an aligned "label  value" row to box.
func infoLine(box *gtkui.Box, label, value string) {
	row := gtkui.NewBox(false, 12)
	name := newWrapLabel(label, "dim")
	name.SetSizeRequest(230, -1)
	row.Append(name)
	text := newWrapLabel(value, "")
	text.SetHExpand(true)
	row.Append(text)
	box.Append(row)
}

// socialButton builds a web link with an icon and a short visible name.
func socialButton(uri, icon, label string) *gtkui.LinkButton {
	content := gtkui.NewBox(false, 8)
	content.Append(gtkui.NewImageFromIconName(icon))
	content.Append(newLabel(label, ""))
	link := gtkui.NewLinkButtonWithChild(uri, content)
	link.AddCSSClass("social-link")
	link.SetHAlignStart()
	link.SetTooltipText(uri)
	return link
}

// fillAvatar replaces the contents of the About profile slot with the cached
// GitHub photo, or keeps the neutral placeholder when there is none yet.
func (a *app) fillAvatar() {
	if a.avatarSlot == nil {
		return
	}
	if a.avatarChild != nil {
		a.avatarSlot.Remove(a.avatarChild)
		a.avatarChild = nil
	}
	if a.avatarPath != "" {
		if pic := gtkui.NewPictureFromFile(a.avatarPath, 124); pic != nil {
			pic.SetTooltipText(a.tr("about.avatar"))
			a.avatarSlot.Append(pic)
			a.avatarChild = pic
			return
		}
	}
	placeholder := gtkui.NewImageFromIconName("avatar-default-symbolic")
	placeholder.AddCSSClass("dim")
	placeholder.SetSizeRequest(124, 124)
	placeholder.SetTooltipText(a.tr("about.avatar"))
	a.avatarSlot.Append(placeholder)
	a.avatarChild = placeholder
}

// appVersion returns the link-time version or, for development builds, the
// short VCS revision when available.
func appVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 8 {
			return "dev (" + s.Value[:8] + ")"
		}
	}
	return version
}

func (a *app) buildAbout() *gtkui.Box {
	box := a.page("about")

	project := titledCard(a.tr("about.project"))
	project.Append(newLabel("Network Inspector", "title-big"))
	project.Append(newWrapLabel(a.tr("about.description"), ""))
	infoLine(project, a.tr("about.name"), a.tr("about.nameValue"))
	infoLine(project, a.tr("about.version"), appVersion())
	infoLine(project, a.tr("about.status"), a.tr("about.statusText"))
	infoLine(project, a.tr("about.platform"), "Linux")
	infoLine(project, a.tr("about.tech"), "Go, GTK 4, SQLite")
	repoRow := gtkui.NewBox(false, 8)
	repoRow.Append(socialButton("https://github.com/dansrubio/dsrnet-sentinel", "web-browser-symbolic", a.tr("about.repo")))
	project.Append(repoRow)
	box.Append(project)

	developer := titledCard(a.tr("about.developer"))
	devRow := gtkui.NewBox(false, 22)
	avatar := gtkui.NewBox(true, 0)
	avatar.AddCSSClass("avatar")
	avatar.SetHAlignStart()
	a.avatarSlot = avatar
	a.avatarChild = nil
	devRow.Append(avatar)

	devInfo := gtkui.NewBox(true, 8)
	devInfo.SetVExpand(true)
	devInfo.SetHExpand(true)
	devInfo.Append(newLabel("dansrubio", "title-big"))
	devInfo.Append(newLabel(a.tr("about.role"), "dim"))
	links := gtkui.NewFlowBox()
	links.Append(socialButton("https://github.com/dansrubio", "web-browser-symbolic", a.tr("about.github")))
	links.Append(socialButton("https://t.me/dansrubio", "mail-send-symbolic", a.tr("about.telegram")))
	devInfo.Append(links)
	devRow.Append(devInfo)
	developer.Append(devRow)
	a.fillAvatar()
	box.Append(developer)

	info := titledCard(a.tr("about.app"))
	infoLine(info, a.tr("about.version"), appVersion())
	infoLine(info, a.tr("about.python"), a.tr("about.noPython"))
	infoLine(info, a.tr("about.os"), runtime.GOOS)
	infoLine(info, a.tr("about.kernel"), platform.KernelRelease())
	infoLine(info, a.tr("about.arch"), runtime.GOARCH)
	infoLine(info, a.tr("about.deps"), "Go (stdlib), GTK 4, SQLite (modernc)")
	box.Append(info)
	return box
}
