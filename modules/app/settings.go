// modules/app/settings.go
// The application pages: Settings (appearance, options, refresh, language) and About.
// Used by window.go; depends on prefs.go, style.go, extra_themes.go, i18n.go, avatar.go, modules/platform and gtkui.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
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

// extraPicker lists the unlocked special themes with their accent dot.
// mark receives the selected theme id, or "" to clear every selection.
func extraPicker(lang lang, unlocked []string, selected string,
	onSelect func(string)) (*gtkui.FlowBox, func(string)) {
	box := gtkui.NewFlowBox()
	shown := make([]extraTheme, 0, len(unlocked))
	for _, ex := range extraThemes {
		if slices.Contains(unlocked, ex.ID) {
			shown = append(shown, ex)
		}
	}
	buttons := make([]*gtkui.Button, len(shown))
	mark := func(id string) {
		for j, b := range buttons {
			if shown[j].ID == id && id != "" {
				b.AddCSSClass("selected")
			} else {
				b.RemoveCSSClass("selected")
			}
		}
	}
	for i := range shown {
		ex := shown[i]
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

// applyAppearanceProfile copies a profile into the active preferences and
// applies the resulting theme and interface options.
func (a *app) applyAppearanceProfile(p appearanceProfile) {
	a.prefs.Theme = normalizeThemeID(p.Theme)
	a.prefs.Compact = p.Compact
	a.prefs.ReduceMotion = p.ReduceMotion
	a.prefs.ChartFill = p.ChartFill
	a.applyTheme()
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
	extrasSlot := gtkui.NewBox(true, 0)
	extras.Append(extrasSlot)
	extrasEmpty := newWrapLabel(a.tr("settings.extrasEmpty"), "dim")
	extras.Append(extrasEmpty)
	var renderExtras func()
	renderExtras = func() {
		for _, child := range extrasSlot.Children() {
			extrasSlot.Remove(child)
		}
		selected := ""
		if a.theme.Extra {
			selected = a.theme.ID
		}
		extraBox, me := extraPicker(a.prefs.Language, a.prefs.UnlockedThemes, selected, func(id string) {
			if markBase != nil {
				markBase(-1)
			}
			if markPalette != nil {
				markPalette(-1)
			}
			a.setTheme(id)
		})
		markExtra = me
		extrasSlot.Append(extraBox)
		extrasEmpty.SetVisible(len(a.prefs.UnlockedThemes) == 0)
	}
	renderExtras()
	extras.SetVisible(a.prefs.ExtrasUnlocked)
	a.extrasCard = extras

	redeem := titledCard(a.tr("settings.redeemTitle"))
	redeem.Append(newWrapLabel(a.tr("settings.redeemHint"), "dim"))
	redeemRow := gtkui.NewBox(false, 8)
	redeemEntry := gtkui.NewEntry("")
	redeemEntry.SetPlaceholder(a.tr("settings.redeemPlaceholder"))
	redeemEntry.SetHExpand(true)
	redeemBtn := gtkui.NewButtonWithLabel(a.tr("settings.redeemButton"))
	redeemStatus := newWrapLabel("", "dim")
	redeemBtn.ConnectClicked(func() {
		name := strings.TrimSpace(redeemEntry.GetText())
		if name == "" {
			redeemStatus.SetText(a.tr("settings.redeemEmpty"))
			return
		}
		ex, ok := findExtraThemeByName(name)
		if !ok {
			redeemStatus.SetText(a.tr("settings.redeemUnknown"))
			return
		}
		list, added := addUnlockedTheme(a.prefs.UnlockedThemes, ex.ID)
		if !added {
			redeemStatus.SetText(a.tr("settings.redeemAlready", a.tr(ex.NameKey)))
			return
		}
		a.prefs.UnlockedThemes = list
		a.prefs.ExtrasUnlocked = true
		a.savePrefs()
		renderExtras()
		redeemEntry.SetText("")
		redeemStatus.SetText(a.tr("settings.redeemUnlocked", a.tr(ex.NameKey)))
	})
	redeemRow.Append(redeemEntry)
	redeemRow.Append(redeemBtn)
	redeem.Append(redeemRow)
	redeem.Append(redeemStatus)
	redeem.SetVisible(a.prefs.ExtrasUnlocked)
	a.redeemCard = redeem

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

	syncAppearance := func() {
		base := a.theme.Base
		if a.theme.Extra || base == "" || base == "extra" {
			base = defaultThemeBase
		}
		pal := a.theme.Palette
		if _, ok := palettes[pal]; !ok {
			pal = defaultThemePalette
		}
		if a.theme.Extra {
			markBase(-1)
			markPalette(-1)
			markExtra(a.theme.ID)
		} else {
			markBase(themeBaseIndex(base))
			markPalette(paletteIndex(pal))
			markExtra("")
			updateDots(base)
		}
		compact.SetActive(a.prefs.Compact)
		motion.SetActive(a.prefs.ReduceMotion)
		fill.SetActive(a.prefs.ChartFill)
	}

	profiles := titledCard(a.tr("settings.profiles"))
	profiles.Append(newWrapLabel(a.tr("settings.profilesHint"), "dim"))
	profilesBox := gtkui.NewFlowBox()
	profiles.Append(profilesBox)
	profileStatus := newWrapLabel("", "dim")
	profileEntry := gtkui.NewEntry("")
	profileEntry.SetPlaceholder(a.tr("settings.profilePlaceholder"))
	profileEntry.SetHExpand(true)
	profileRow := gtkui.NewBox(false, 8)
	profileRow.Append(profileEntry)
	profileSave := gtkui.NewButtonWithLabel(a.tr("settings.profileSave"))
	profileRow.Append(profileSave)
	profiles.Append(profileRow)
	profiles.Append(profileStatus)
	var renderProfiles func()
	renderProfiles = func() {
		profilesBox.Clear()
		for i := range builtinProfilePresets {
			p := builtinProfile(a.prefs.Language, i)
			btn := gtkui.NewButtonWithLabel(p.Name)
			btn.AddCSSClass("theme-choice")
			btn.SetTooltipText(a.tr("settings.profileApplyTip", p.Name))
			btn.ConnectClicked(func() {
				a.applyAppearanceProfile(p)
				syncAppearance()
				a.savePrefs()
				profileStatus.SetText(a.tr("settings.profileApplied", p.Name))
			})
			profilesBox.Append(btn)
		}
		for _, custom := range a.prefs.Profiles {
			p := custom
			row := gtkui.NewBox(false, 4)
			row.AddCSSClass("profile-item")
			btn := gtkui.NewButtonWithLabel(p.Name)
			btn.AddCSSClass("theme-choice")
			btn.SetTooltipText(a.tr("settings.profileApplyTip", p.Name))
			btn.ConnectClicked(func() {
				a.applyAppearanceProfile(p)
				syncAppearance()
				a.savePrefs()
				profileStatus.SetText(a.tr("settings.profileApplied", p.Name))
			})
			row.Append(btn)
			del := gtkui.NewButtonWithLabel("×")
			del.AddCSSClass("profile-delete")
			del.SetTooltipText(a.tr("settings.profileDelete", p.Name))
			del.SetAccessibleLabel(a.tr("settings.profileDelete", p.Name))
			del.ConnectClicked(func() {
				a.prefs.Profiles = removeAppearanceProfile(a.prefs.Profiles, p.Name)
				renderProfiles()
				profileStatus.SetText(a.tr("settings.profileDeleted", p.Name))
				a.savePrefs()
			})
			row.Append(del)
			profilesBox.Append(row)
		}
	}
	profileSave.ConnectClicked(func() {
		name := normalizeProfileName(profileEntry.GetText())
		if name == "" {
			profileStatus.SetText(a.tr("settings.profileNeedName"))
			return
		}
		p := appearanceProfile{
			Name: name, Theme: a.prefs.Theme, Compact: a.prefs.Compact,
			ReduceMotion: a.prefs.ReduceMotion, ChartFill: a.prefs.ChartFill,
		}
		a.prefs.Profiles = upsertAppearanceProfile(a.prefs.Profiles, p)
		profileEntry.SetText("")
		renderProfiles()
		profileStatus.SetText(a.tr("settings.profileSaved", name))
		a.savePrefs()
	})
	renderProfiles()

	thresholds := titledCard(a.tr("settings.thresholds"))
	thresholds.Append(newWrapLabel(a.tr("settings.thresholdsHint"), "dim"))
	thresholdStatus := newWrapLabel("", "bad")
	thresholdStatus.SetVisible(false)
	addThresholdRow := func(label, value string, apply func(entry *gtkui.Entry) bool) *gtkui.Entry {
		row := gtkui.NewBox(false, 12)
		text := newLabel(label, "")
		text.SetHExpand(true)
		row.Append(text)
		entry := gtkui.NewEntry(value)
		entry.SetPlaceholder("0")
		entry.SetSizeRequest(120, -1)
		entry.ConnectChanged(func() {
			if apply(entry) {
				thresholdStatus.SetVisible(false)
			} else {
				thresholdStatus.SetText(a.tr("settings.thresholdInvalid"))
				thresholdStatus.SetVisible(true)
			}
		})
		row.Append(entry)
		thresholds.Append(row)
		return entry
	}
	var trafficEntry, latencyEntry *gtkui.Entry
	trafficEntry = addThresholdRow(a.tr("settings.thresholdTraffic"),
		formatThresholdInput(a.prefs.TrafficThresholdMib), func(entry *gtkui.Entry) bool {
			v, ok := parseThresholdInput(entry.GetText(), maxTrafficThreshold)
			if !ok {
				return false
			}
			a.prefs.TrafficThresholdMib = v
			a.applyChartThresholds()
			a.savePrefs()
			return true
		})
	latencyEntry = addThresholdRow(a.tr("settings.thresholdLatency"),
		formatThresholdInput(a.prefs.LatencyThresholdMS), func(entry *gtkui.Entry) bool {
			v, ok := parseThresholdInput(entry.GetText(), maxLatencyThreshold)
			if !ok {
				return false
			}
			a.prefs.LatencyThresholdMS = v
			a.applyChartThresholds()
			a.savePrefs()
			return true
		})
	thresholds.Append(thresholdStatus)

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
		unlockedThemes := slices.Clone(a.prefs.UnlockedThemes)
		def := defaultPrefs(a.prefs.Language)
		a.prefs = def
		a.prefs.ExtrasUnlocked = unlocked
		a.prefs.UnlockedThemes = unlockedThemes
		markInterval(0)
		auto.SetActive(def.AutoRefresh)
		startPaused.SetActive(def.StartPaused)
		trafficEntry.SetText("0")
		latencyEntry.SetText("0")
		thresholdStatus.SetVisible(false)
		a.paused = false
		a.updatePauseButton()
		a.setTheme(def.Theme)
		syncAppearance()
		profileEntry.SetText("")
		profileStatus.SetText("")
		renderProfiles()
		a.savePrefs()
	})
	box.Append(theme)
	box.Append(extras)
	box.Append(redeem)
	box.Append(profiles)
	box.Append(options)
	box.Append(thresholds)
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

// socialButton builds a compact web link with a centred icon and a short
// visible name. The description is shown as tooltip and accessible label.
func socialButton(uri, icon, label, description string) *gtkui.LinkButton {
	content := gtkui.NewBox(false, 8)
	content.SetVAlignCenter()
	img := gtkui.NewImageFromIconName(icon)
	img.SetVAlignCenter()
	content.Append(img)
	text := newLabel(label, "social-name")
	text.SetVAlignCenter()
	content.Append(text)
	link := gtkui.NewLinkButtonWithChild(uri, content)
	link.AddCSSClass("social-link")
	link.AddCSSClass("social-repo")
	link.SetHAlignStart()
	link.SetTooltipText(description)
	link.SetAccessibleLabel(description)
	return link
}

// socialCard builds a homogeneous link card with a centred icon, network name
// and handle so every social profile has the same height and readable layout.
func socialCard(uri, icon, name, handle, description string) *gtkui.LinkButton {
	content := gtkui.NewBox(true, 4)
	content.SetHAlignCenter()
	content.SetVAlignCenter()
	top := gtkui.NewBox(false, 8)
	top.SetHAlignCenter()
	top.SetVAlignCenter()
	img := gtkui.NewImageFromIconName(icon)
	img.SetVAlignCenter()
	top.Append(img)
	title := newLabel(name, "social-name")
	title.SetVAlignCenter()
	top.Append(title)
	content.Append(top)
	handleLabel := newLabel(handle, "social-handle")
	handleLabel.SetXAlign(0.5)
	content.Append(handleLabel)
	link := gtkui.NewLinkButtonWithChild(uri, content)
	link.AddCSSClass("social-link")
	link.AddCSSClass("social-card")
	link.SetHExpand(true)
	link.SetTooltipText(description)
	link.SetAccessibleLabel(description)
	return link
}

// fillAvatar loads the cached GitHub photo into the clipped avatar widget.
func (a *app) fillAvatar() {
	if a.avatarView != nil && a.avatarPath != "" {
		a.avatarView.Load(a.avatarPath)
	}
}

// clickAvatar counts taps on the developer photo. On the tenth tap it unlocks
// the extra themes, keeps the portrait visible and spins it one full turn.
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
	if a.redeemCard != nil {
		a.redeemCard.SetVisible(a.prefs.ExtrasUnlocked)
	}
	if a.aboutUnlock != nil {
		a.aboutUnlock.SetText(a.tr("about.extrasUnlocked"))
		a.aboutUnlock.SetVisible(true)
	}
	if a.avatarBtn != nil {
		a.avatarBtn.SetVisible(true)
		a.avatarBtn.SetSensitive(true)
	}
	view := a.avatarView
	if view != nil {
		view.SetVisible(true)
		view.SetSensitive(true)
		a.fillAvatar()
	}
	if view == nil || a.prefs.ReduceMotion {
		if view != nil {
			view.SetAngle(0)
		}
		return
	}
	if a.avatarAnimating {
		return
	}
	view.SetAngle(0)
	a.avatarAnimSeq++
	seq := a.avatarAnimSeq
	a.avatarAnimating = true
	a.avatarAnimStart = time.Now()
	gtkui.FrameAdd(func() bool {
		// A page rebuild or a newer spin retires this callback without touching
		// a widget that may already have been destroyed.
		if a.closed || a.avatarAnimSeq != seq || a.avatarView != view {
			return false
		}
		angle, done := avatarSpinStep(time.Since(a.avatarAnimStart))
		if done {
			view.SetAngle(0)
			a.avatarAnimating = false
			return false
		}
		view.SetAngle(angle)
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
		"web-browser-symbolic", a.tr("about.repo"), a.tr("about.openRepo")))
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
		a.tr("about.github"), "@dansrubio", a.tr("about.openGithub")))
	socialRow.Append(socialCard("https://t.me/dansrubio", "mail-send-symbolic",
		a.tr("about.telegram"), "@dansrubio", a.tr("about.openTelegram")))
	socialRow.Append(socialCard("https://www.instagram.com/dansrubio/", "camera-photo-symbolic",
		a.tr("about.instagram"), "@dansrubio", a.tr("about.openInstagram")))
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
