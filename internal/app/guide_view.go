package app

import (
	"slices"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/locales"
)

// guideStep is a step of the first run.
type guideStep int

const (
	guideDone guideStep = iota
	// guideLanguages asks for languages, and gets a model for them.
	guideLanguages
	// guideTry has the user dictate, which checks the shortcut and the
	// microphone.
	guideTry
)

// commonLanguages are offered first, after those of the system.
var commonLanguages = []string{"en", "zh", "ja", "ko", "es", "fr", "de", "ru"}

var (
	guideWidth = s.Of(s.Width(s.Fill), s.MaxWidth(640), s.Gap(12), s.AlignSelf(s.Center))
	chip       = s.Of(s.Padding(6, 14), s.Radius(16), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), kit.RowMotion)
	chipOn = s.Of(s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	dot    = s.Of(s.Width(16), s.Height(16), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted), s.NoShrink(true))
	dotOn  = s.Of(s.BorderWidth(5), s.BorderColor(s.Palette.Accent))
)

// systemLanguages are the languages of the user's system that a model
// hears, as codes.
func (a *App) systemLanguages() []string {
	var out []string
	for _, tag := range a.h.Languages {
		code, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if code == "nb" {
			code = "no"
		}
		if slices.Contains(allLanguages, code) && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

// speaks are the languages the user chose, else those of the system.
func (a *App) speaks() []string {
	if l := a.settings.Get().Speaks; len(l) > 0 {
		return l
	}
	return a.systemLanguages()
}

// wanted is the offer the user chose, else the one the app suggests.
func (a *App) wanted() offer {
	if o, ok := a.offerNamed(a.settings.Get().Model); ok {
		return o
	}
	return suggest(a.speaks())[0]
}

// offerNamed is the offer of a model's file, TinyASR's with the packs for
// the user's languages.
func (a *App) offerNamed(name string) (offer, bool) {
	if name == tinyDir {
		return tinyOffer(a.speaks()), true
	}
	if i := slices.IndexFunc(offers, func(o offer) bool { return o.Name == name }); i >= 0 {
		return offers[i], true
	}
	return offer{}, false
}

// guideView leads through the first run.
func (a *App) guideView() {
	speaks := ui.NewSignalFunc(ui.Untrack(a.speaks), slices.Equal)
	// A model chosen before the window was closed stays chosen.
	chosen := ui.Untrack(a.wanted).Name
	if few := suggest(speaks.Peek()); !slices.ContainsFunc(few, func(o offer) bool { return o.Name == chosen }) {
		chosen = few[0].Name
	}
	choice := ui.NewSignal(chosen)
	bar := ui.Current().TitleBar()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(a.guide.Get, func(step guideStep) {
			if step == guideTry {
				a.guideTry(choice)
				return
			}
			a.guideLanguages(speaks, choice)
		})
		// Between the window buttons, over what moves the window.
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(func() float32 { return bar.Get().Left }),
			s.Right(func() float32 { return bar.Get().Right }), s.Height(kit.Top)).DragWindow()
	})
}

// guidePage lays out a step under its title, with the buttons that leave
// it below, where they stay as the step scrolls.
func guidePage(step guideStep, title, detail string, body, buttons func()) {
	kit.NarrowPage(func() {
		ui.Column().Style(guideWidth).Children(func() {
			ui.Row().Style(s.Gap(6), s.Justify(s.Center), s.Padding(8, 0)).Children(func() {
				for i := guideLanguages; i <= guideTry; i++ {
					bar := ui.Box().Style(s.Width(16), s.Height(4), s.Radius(2), s.Background(s.Palette.Border))
					if i == step {
						bar.Style(s.Width(28), s.Background(s.Palette.Accent))
					}
				}
			})
			ui.Text(title).Style(s.FontSize(kit.TitleSize), s.FontWeight(600), s.TextAlign(s.Center))
			kit.Muted(detail).Style(s.TextAlign(s.Center), s.Margin(0, 0, 8))
			body()
		})
	})
	ui.Row().Style(s.Padding(12, kit.PageSide, 20), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(guideWidth, s.Align(s.Center)).Children(buttons)
	})
}

func (a *App) guideLanguages(speaks *ui.Signal[[]string], choice *ui.Signal[string]) {
	here := func(name string) bool {
		few := suggest(speaks.Get())
		i := slices.IndexFunc(few, func(o offer) bool { return o.Name == name })
		return i >= 0 && few[i].in(a.models.Get())
	}
	guidePage(guideLanguages, locales.GuideLanguages(), locales.GuideLanguagesDetail(), func() {
		more := ui.NewSignal(false)
		first := with(a.systemLanguages(), commonLanguages)
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.Justify(s.Center), s.Margin(0, 0, 8)).Children(func() {
			ui.For(func() []string {
				if more.Get() {
					return with(first, allLanguages)
				}
				return with(first, speaks.Get())
			}, func(l string) string { return l }, func(l string) {
				on := func() bool { return slices.Contains(speaks.Get(), l) }
				name := languageName(l)
				ui.ButtonBase().Key("speaks-"+l).Label(name).Role(ui.RoleToggleButton).Checked(on).OnClick(func() {
					now := slices.Clone(speaks.Peek())
					if i := slices.Index(now, l); i >= 0 {
						now = slices.Delete(now, i, i+1)
					} else {
						now = append(now, l)
					}
					speaks.Set(now)
					choice.Set(suggest(now)[0].Name)
				}).Style(chip, s.When(on, chipOn)).Children(func() { ui.Text(name) })
			})
			ui.Show(func() bool { return !more.Get() }, func() {
				ui.ButtonBase().Key("more-languages").Label(locales.GuideMoreLanguages()).OnClick(func() { more.Set(true) }).Style(chip).
					Children(func() { ui.Text(locales.GuideMoreLanguages()) })
			})
		})
		ui.RadioGroup(func() {
			ui.DynamicOn(func() string {
				var key strings.Builder
				for _, o := range suggest(speaks.Get()) {
					key.WriteString(o.Name + kit.Size(o.size()) + " ")
				}
				return key.String()
			}, func(string) {
				for i, o := range suggest(speaks.Peek()) {
					on := func() bool { return choice.Get() == o.Name }
					ui.RadioBase(choice, o.Name).Key(o.Name).Label(o.Label).Style(rowStyle).Children(func() {
						ui.Box().Style(dot, s.When(on, dotOn))
						ui.Column().Style(rowText).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Text(o.Label)
								if i == 0 {
									ui.Text(locales.GuideSuggested()).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
								}
							})
							kit.Muted(o.Note())
						})
						kit.Muted(func() string {
							if here(o.Name) {
								return locales.GuideHere()
							}
							return kit.Size(o.size())
						})
					})
				}
			})
		}).Label(locales.GuideModel()).Style(kit.Surface, s.Gap(0)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border})
		kit.Muted(locales.GuidePrivate())
		// The shortcut works here too.
		ui.Show(func() bool { return a.dict.phase.Get() != dictIdle }, a.recorder)
		a.recordProblem()
	}, func() {
		save := func() {
			a.setSettings(func(set *Settings) { set.Speaks = speaks.Peek() })
		}
		ui.Button(locales.GuideSkip()).Key("guide-skip").OnClick(func() { save(); a.endGuide() })
		ui.Box().Style(s.Grow(1))
		ui.PrimaryButton(func() string {
			if here(choice.Get()) {
				return locales.GuideNext()
			}
			return locales.GuideDownload()
		}).Key("guide-next").OnClick(func() {
			save()
			a.takeOffer(choice.Peek())
			a.guide.Set(guideTry)
		})
	})
}

// takeOffer makes the offer of the name the model used, downloading it if
// it is not here, in place of what the guide downloaded before.
func (a *App) takeOffer(name string) {
	a.setSettings(func(set *Settings) { set.Model = name })
	for _, o := range slices.Concat(offers, []offer{tinyOffer(ui.Untrack(a.speaks))}) {
		if o.Name != name {
			a.cancelDownload(o)
		} else if !o.in(a.models.Peek()) {
			a.download(o)
		}
	}
	a.readInfo()
}

func (a *App) guideTry(choice *ui.Signal[string]) {
	d := a.dict
	began := time.Now()
	how := func() string {
		k := d.shortcut.Get()
		switch {
		case k.IsZero() || d.shortcutFailed.Get():
			return locales.GuideTryButton()
		case a.h.Held == nil:
			return locales.GuideTryPress(k.String())
		}
		return locales.GuideTryHold(k.String())
	}
	files := func(paths []string) {
		a.add(paths)
		a.endGuide()
	}
	guidePage(guideTry, locales.GuideTry(), locales.GuideTryAnywhere(), func() {
		ui.Column().Style(s.Gap(12)).OnFileDrop(files).Children(func() {
			a.accessPanel()
			// The model chosen, while it is on its way.
			ui.Show(func() bool {
				f := a.fetches[choice.Get()]
				return len(a.models.Get()) == 0 || f.active.Get() || f.err.Get() != ""
			}, func() {
				ui.Column().Style(kit.Surface, s.Padding(20, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return len(a.models.Get()) == 0 }, func() { kit.Muted(locales.GuideTryWaiting()) })
					a.modelActions(func() offer {
						o, _ := a.offerNamed(choice.Get())
						return o
					}, func() { a.guide.Set(guideLanguages) })
				})
			})
			ui.Show(func() bool { return len(a.models.Get()) > 0 }, func() {
				ui.Show(func() bool { return d.phase.Get() == dictIdle }, func() {
					ui.Row().Style(kit.Surface, s.Padding(16, 18), s.Gap(14), s.Align(s.Center), s.MinHeight(startHeight)).Children(func() {
						ui.Text(func() string {
							if r := d.results.Get(); len(r) > 0 && r[0].At.After(began) && r[0].Text != "" {
								return r[0].Text
							}
							return how()
						}).Style(s.Grow(1), s.MinWidth(0))
						ui.Button(locales.DictateStart()).Key("guide-dictate").OnClick(a.startDictation)
					})
				}, a.recorder)
			})
			a.recordProblem()
			kit.Panel(func() {
				a.shortcutSetting("")
				a.micSetting()
			})
			kit.Panel(func() {
				kit.SettingRow(locales.GuideFiles(), locales.GuideFilesDetail(), func() {
					ui.Button(locales.GuidePick()).Key("guide-files").OnClick(func() {
						if picked := a.chooseFiles(); len(picked) > 0 {
							files(picked)
						}
					})
				})
			})
		})
	}, func() {
		ui.Button(locales.GuideBack()).Key("guide-back").OnClick(func() { a.guide.Set(guideLanguages) })
		ui.Box().Style(s.Grow(1))
		ui.PrimaryButton(locales.GuideStart()).Key("guide-start").OnClick(a.endGuide)
	})
}

// endGuide opens the library, for good.
func (a *App) endGuide() {
	if a.guide.Peek() == guideDone {
		return
	}
	a.setSettings(func(set *Settings) { set.Guided = true })
	a.guide.Set(guideDone)
}
