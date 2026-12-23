// modules/app/settings.go
// The application pages: Settings (appearance, options, refresh, language) and About.
// Used by window.go; depends on prefs.go, style.go, extra_themes.go, i18n.go, avatar.go, modules/platform and gtkui.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

// segmented is a row of joined buttons where exactly one is selected.
// onSelect runs with the clicked index; the returned function moves the
// selection without running it (pass -1 to clear all selections).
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
// buttons' dots and a function to mark the selected palette (-1 clears).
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
		buttons[i].AddCSSClass("palette-option")
		buttons[i].ConnectClicked(func() {
			mark(i)
			onSelect(i)
		})
		box.Append(buttons[i])
	}
	mark(selected)
	return box, dots, mark
}

// extraPicker lists the unlockable pop-culture themes with their accent dot.
// mark receives the selected theme id, or "" to clear every selection.
func extraPicker(lang lang, selected string,
	onSelect func(string)) (*gtkui.FlowBox, func(string)) {
	box := gtkui.NewFlowBox()
	buttons := make([]*gtkui.Button, len(extraThemes))
	mark := func(id string) {
		for j, b := range buttons {
			if extraThemes[j].ID == id && id != "" {
				b.AddCSSClass("selected")
			} else {
				b.RemoveCSSClass("selected")
			}
		}
	}
	for i, ex := range extraThemes {
		row := gtkui.NewBox(false, 8)
		row.Append(gtkui.NewColorDot(ex.Colors["accent"], 16))
		row.Append(newLabel(lang.t(ex.NameKey), ""))
		buttons[i] = gtkui.NewButton()
		buttons[i].SetChild(row)
		buttons[i].AddCSSClass("theme-choice")
		buttons[i].SetTooltipText(lang.t("extra.tip", lang.t(ex.NameKey)))
		buttons[i].ConnectClicked(func() {
			mark(ex.ID)
			onSelect(ex.ID)
		})
		box.Append(buttons[i])
	}
	mark(selected)
	return box, mark
}

// themeBaseIndex returns the segmented index of a base identifier.
func themeBaseIndex(base string) int {
	for i, id := range themeBaseChoices {
		if id == base {
			return i
		}
	}
	return 0
}

// paletteIndex returns the index of a palette in paletteChoices.
func paletteIndex(palette string) int {
	for i, id := range paletteChoices {
		if id == palette {
			return i
		}
	}
	return 0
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

	currentBase := a.theme.Base
	if a.theme.Extra || a.theme.Base == "" || a.theme.Base == "extra" {
		currentBase = defaultThemeBase
	}
	currentPalette := a.theme.Palette
	if _, ok := palettes[currentPalette]; !ok {
		currentPalette = defaultThemePalette
	}
	selectedExtra := ""
	if a.theme.Extra {
		selectedExtra = a.theme.ID
	}
	var markBase func(int)
	var markPalette func(int)
	var markExtra func(string)
	var paletteDots []*gtkui.ColorDot
	var updateDots func(string)

	theme := titledCard(a.tr("settings.theme"))
	baseCard := gtkui.NewBox(true, 6)
	baseCard.Append(newLabel(a.tr("settings.themeBase"), "dim"))
	baseLabels := make([]string, len(themeBaseChoices))
	for i, id := range themeBaseChoices {
		baseLabels[i] = a.tr("theme." + id)
	}
	baseRow, mb := segmented(baseLabels, themeBaseIndex(currentBase), func(i int) {
		currentBase = themeBaseChoices[i]
		if _, ok := palettes[currentPalette]; !ok {
			currentPalette = defaultThemePalette
		}
		updateDots(currentBase)
		if markPalette != nil {
			markPalette(paletteIndex(currentPalette))
		}
		if markExtra != nil {
			markExtra("")
		}
		a.setTheme(themeID(currentBase, currentPalette))
	})
	markBase = mb
	if selectedExtra != "" {
		markBase(-1)
	}
	baseCard.Append(baseRow)
	theme.Append(baseCard)

	updateDots = func(base string) {
		dark := baseIsDark(base, gtkui.SystemPrefersDark())
		for i, dot := range paletteDots {
			dot.SetColor(paletteAccent(paletteChoices[i], dark))
		}
	}
	paletteBox, dots, mp := palettePicker(a.prefs.Language,
		baseIsDark(currentBase, gtkui.SystemPrefersDark()), paletteIndex(currentPalette),
		func(i int) {
			currentPalette = paletteChoices[i]
			if markBase != nil {
				markBase(themeBaseIndex(currentBase))
			}
			if markExtra != nil {
				markExtra("")
			}
			a.setTheme(themeID(currentBase, currentPalette))
		})
	paletteDots = dots
	markPalette = mp
	if selectedExtra != "" {
		markPalette(-1)
	}
	colorCard := gtkui.NewBox(true, 6)
	colorCard.Append(newLabel(a.tr("settings.themeColor"), "dim"))
	colorCard.Append(paletteBox)
	theme.Append(colorCard)

	extras := gtkui.NewBox(true, 8)
	extras.AddCSSClass("card")
	extras.Append(newLabel(a.tr("settings.extras"), "card-title"))
	extras.Append(newWrapLabel(a.tr("settings.extrasHint"), "dim"))
	extraBox, me := extraPicker(a.prefs.Language, selectedExtra, func(id string) {
		if markBase != nil {
			markBase(-1)
		}
		if markPalette != nil {
			markPalette(-1)
		}
		a.setTheme(id)
	})
	markExtra = me
	extras.Append(extraBox)
	extras.SetVisible(a.prefs.ExtrasUnlocked)
	a.extrasCard = extras

	options := titledCard(a.tr("settings.options"))
	compact := gtkui.NewCheckButtonWithLabel(a.tr("settings.compact"))
	compact.SetActive(a.prefs.Compact)
	compact.ConnectToggled(func() {
		a.prefs.Compact = compact.GetActive()
		a.applyTheme()
		a.savePrefs()
	})
	options.Append(compact)
	motion := gtkui.NewCheckButtonWithLabel(a.tr("settings.reduceMotion"))
	motion.SetActive(a.prefs.ReduceMotion)
	motion.ConnectToggled(func() {
		a.prefs.ReduceMotion = motion.GetActive()
		a.applyTheme()
		a.savePrefs()
	})
	options.Append(motion)
	fill := gtkui.NewCheckButtonWithLabel(a.tr("settings.chartFill"))
	fill.SetActive(a.prefs.ChartFill)
	fill.ConnectToggled(func() {
		a.prefs.ChartFill = fill.GetActive()
		a.applyTheme()
		a.savePrefs()
	})
	options.Append(fill)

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
	startPaused := gtkui.NewCheckButtonWithLabel(a.tr("settings.startPaused"))
	startPaused.SetActive(a.prefs.StartPaused)
	startPaused.ConnectToggled(func() {
		a.prefs.StartPaused = startPaused.GetActive()
		a.paused = a.prefs.StartPaused
		a.updatePauseButton()
		a.savePrefs()
	})
	refresh.Append(startPaused)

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

	source := titledCard(a.tr("settings.source"))
	infoLine(source, a.tr("settings.database"), a.dbPath)
	note := newWrapLabel(a.tr("settings.note"), "dim")

	reset := gtkui.NewButtonWithLabel(a.tr("reset"))
	reset.SetHAlignStart()
	reset.ConnectClicked(func() {
		unlocked := a.prefs.ExtrasUnlocked
		def := defaultPrefs(a.prefs.Language)
		a.prefs = def
		a.prefs.ExtrasUnlocked = unlocked
		markInterval(0)
		markBase(themeBaseIndex(defaultThemeBase))
		markPalette(0)
		markExtra("")
		updateDots(defaultThemeBase)
		auto.SetActive(def.AutoRefresh)
		startPaused.SetActive(def.StartPaused)
		compact.SetActive(def.Compact)
		motion.SetActive(def.ReduceMotion)
		fill.SetActive(def.ChartFill)
		a.paused = false
		a.updatePauseButton()
		a.setTheme(def.Theme)
		a.savePrefs()
	})
	box.Append(theme)
	box.Append(extras)
	box.Append(options)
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

// socialButton builds a compact web link with an icon and a short visible name.
func socialButton(uri, icon, label string) *gtkui.LinkButton {
	content := gtkui.NewBox(false, 8)
	content.Append(gtkui.NewImageFromIconName(icon))
	content.Append(newLabel(label, "social-name"))
	link := gtkui.NewLinkButtonWithChild(uri, content)
	link.AddCSSClass("social-link")
	link.AddCSSClass("social-repo")
	link.SetHAlignStart()
	link.SetTooltipText(uri)
	return link
}

// socialCard builds a homogeneous link card with an icon, network name and
// handle so every social profile has the same height and readable layout.
func socialCard(uri, icon, name, handle string) *gtkui.LinkButton {
	content := gtkui.NewBox(true, 4)
	content.SetHExpand(true)
	top := gtkui.NewBox(false, 8)
	top.SetHExpand(true)
	top.Append(gtkui.NewImageFromIconName(icon))
	title := newLabel(name, "social-name")
	title.SetHExpand(true)
	top.Append(title)
	content.Append(top)
	content.Append(newLabel(handle, "social-handle"))
	link := gtkui.NewLinkButtonWithChild(uri, content)
	link.AddCSSClass("social-link")
	link.AddCSSClass("social-card")
	link.SetHExpand(true)
	link.SetTooltipText(uri)
	return link
}

// fillAvatar loads the cached GitHub photo into the clipped avatar widget.
func (a *app) fillAvatar() {
	if a.avatarView != nil && a.avatarPath != "" {
		a.avatarView.Load(a.avatarPath)
	}
}

// clickAvatar counts taps on the developer photo. On the tenth tap it unlocks
// the extra themes and spins the portrait one full turn.
func (a *app) clickAvatar() {
	_, triggered := a.avatarEgg.Click()
	if !triggered {
		return
	}
	if !a.prefs.ExtrasUnlocked {
		a.prefs.ExtrasUnlocked = true
		a.savePrefs()
	}
	if a.extrasCard != nil {
		a.extrasCard.SetVisible(a.prefs.ExtrasUnlocked)
	}
	if a.aboutUnlock != nil {
		a.aboutUnlock.SetText(a.tr("about.extrasUnlocked"))
		a.aboutUnlock.SetVisible(true)
	}
	if a.avatarView == nil || a.prefs.ReduceMotion || a.avatarAnimating {
		if a.avatarView != nil && a.prefs.ReduceMotion {
			a.avatarView.SetAngle(0)
		}
		return
	}
	view := a.avatarView
	a.avatarAnimating = true
	a.avatarAnimStart = time.Now()
	gtkui.FrameAdd(func() bool {
		if a.closed || a.avatarView != view {
			a.avatarAnimating = false
			if view != nil {
				view.SetAngle(0)
			}
			return false
		}
		progress := time.Since(a.avatarAnimStart).Seconds() / 0.9
		if progress >= 1 {
			view.SetAngle(0)
			a.avatarAnimating = false
			return false
		}
		view.SetAngle(spinAngle(progress))
		return true
	})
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

	a.motif = gtkui.NewMotif(112)
	a.motif.AddCSSClass("extra-banner")
	box.Append(a.motif)
	a.styleMotif()

	project := titledCard(a.tr("about.project"))
	project.Append(newLabel("Network Inspector", "title-big"))
	project.Append(newWrapLabel(a.tr("about.description"), ""))
	infoLine(project, a.tr("about.name"), a.tr("about.nameValue"))
	infoLine(project, a.tr("about.version"), appVersion())
	infoLine(project, a.tr("about.status"), a.tr("about.statusText"))
	infoLine(project, a.tr("about.platform"), "Linux")
	infoLine(project, a.tr("about.tech"), "Go, GTK 4, SQLite")
	project.Append(socialButton("https://github.com/dansrubio/dsrnet-sentinel",
		"web-browser-symbolic", a.tr("about.repo")))
	box.Append(project)

	developer := titledCard(a.tr("about.developer"))
	devRow := gtkui.NewBox(false, 22)
	a.avatarBtn = gtkui.NewButton()
	a.avatarBtn.AddCSSClass("avatar-button")
	a.avatarBtn.SetHAlignStart()
	a.avatarView = gtkui.NewAvatar(132)
	a.avatarView.SetColors(a.theme.Colors["bg"], a.theme.Colors["accent"], a.theme.Colors["text"])
	a.avatarBtn.SetChild(a.avatarView)
	a.avatarBtn.SetTooltipText(a.tr("about.avatar"))
	a.avatarBtn.ConnectClicked(a.clickAvatar)
	devRow.Append(a.avatarBtn)
	a.fillAvatar()

	devInfo := gtkui.NewBox(true, 8)
	devInfo.SetVExpand(true)
	devInfo.SetHExpand(true)
	devInfo.Append(newLabel("dansrubio", "title-big"))
	devInfo.Append(newLabel(a.tr("about.role"), "dim"))
	devInfo.Append(newWrapLabel(a.tr("about.bio"), "dim"))
	socialRow := gtkui.NewBox(false, 10)
	socialRow.SetHomogeneous(true)
	socialRow.AddCSSClass("social-row")
	socialRow.Append(socialCard("https://github.com/dansrubio", "web-browser-symbolic",
		a.tr("about.github"), "@dansrubio"))
	socialRow.Append(socialCard("https://t.me/dansrubio", "mail-send-symbolic",
		a.tr("about.telegram"), "@dansrubio"))
	socialRow.Append(socialCard("https://www.instagram.com/dansrubio/", "camera-photo-symbolic",
		a.tr("about.instagram"), "@dansrubio"))
	devInfo.Append(socialRow)
	a.aboutUnlock = newLabel(a.tr("about.extrasUnlocked"), "unlock-badge")
	a.aboutUnlock.SetHAlignStart()
	a.aboutUnlock.SetVisible(a.prefs.ExtrasUnlocked)
	devInfo.Append(a.aboutUnlock)
	devRow.Append(devInfo)
	developer.Append(devRow)
	box.Append(developer)

	features := titledCard(a.tr("about.features"))
	for _, pair := range [][2]string{
		{"about.featureCharts", "about.featureChartsText"},
		{"about.featureDiag", "about.featureDiagText"},
		{"about.featureLocal", "about.featureLocalText"},
	} {
		row := gtkui.NewBox(true, 3)
		row.AddCSSClass("feature-row")
		row.Append(newLabel(a.tr(pair[0]), "row-title"))
		row.Append(newWrapLabel(a.tr(pair[1]), "dim"))
		features.Append(row)
	}
	box.Append(features)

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
