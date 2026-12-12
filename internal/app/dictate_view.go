package app

import (
	"errors"
	"fmt"
	"github.com/Bush2021/mygo-kit/desk"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/textfix"
	"tapescript/locales"
)

var (
	micIcon  = kit.Icon(`<path d="M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3Z"/><path d="M19 10v2a7 7 0 0 1-14 0v-2"/><path d="M12 19v3"/>`)
	stopIcon = kit.Icon(`<rect x="6" y="6" width="12" height="12" rx="2"/>`)
	copyIcon = kit.Icon(`<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	saveIcon = kit.Icon(`<path d="M12 15V3"/><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/>`)
	playIcon = kit.Icon(`<path d="M6 4.5v15a1 1 0 0 0 1.5.86l12.5-7.5a1 1 0 0 0 0-1.72L7.5 3.64A1 1 0 0 0 6 4.5Z"/>`)
)

const (
	recordSize = 88
	bars       = 5
)

var (
	recordButton = s.Of(s.Width(recordSize), s.Height(recordSize), s.Radius(recordSize/2),
		s.Justify(s.Center), s.TextColor(s.Palette.AccentText),
		s.Hover(s.Opacity(.9)), s.Pressed(s.Opacity(.8)), s.Disabled(s.Opacity(.5)))
	recordIcon = s.Of(s.Width(36), s.Height(36))
	levelBar   = s.Of(s.Width(4), s.Radius(2))
	pillStyle  = s.Of(s.Gap(10), s.Align(s.Center), s.Padding(8, 10, 8, 16), s.Height(48), s.Radius(24),
		s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, .25)}))
	pillButton = s.Of(s.Width(32), s.Height(32), s.Radius(16), s.Justify(s.Center),
		s.Hover(s.Background(s.RGBA(255, 255, 255, .15))))
	recordDot = s.Of(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.Danger))
)

func (a *App) dictatePage() {
	kit.Page(func() {
		kit.Title(locales.PageDictate())
		a.accessPanel()
		ui.Show(func() bool { return len(a.models.Get()) == 0 }, func() {
			kit.Empty(modelIcon, locales.NoModelsTitle(), locales.NoModelsDetailDictate(), a.modelActions)
		}, func() {
			a.recorder()
			a.results(true)
		})
	})
}

// accessPanel asks for what dictation needs of the system while the app
// lacks it: the microphone, and on macOS Accessibility to type.
func (a *App) accessPanel() {
	ui.Show(func() bool { acc := a.access.Get(); return !acc.mic || !acc.keys }, func() {
		kit.Panel(func() {
			ui.Show(func() bool { return !a.access.Get().mic }, func() {
				kit.SettingRow(locales.AccessMic(), locales.AccessMicDetail(), func() {
					ui.Button(locales.PasteAllow()).Key("allow-mic").OnClick(func() { a.h.AllowMic(a.checkAccess) })
				})
			})
			ui.Show(func() bool { return !a.access.Get().keys }, func() {
				kit.SettingRow(locales.AccessKeys(), locales.AccessKeysDetail(), func() {
					ui.Button(locales.PasteAllow()).Key("allow-keys").OnClick(func() { a.h.AllowKeys(a.checkAccess) })
				})
			})
		}).Style(s.Margin(0, 0, 8))
	})
}

// recorder is the button that starts and stops dictation, what it is
// doing, and what went wrong.
func (a *App) recorder() {
	d := a.dict
	ui.Column().Style(s.Align(s.Center), s.Gap(14), s.Padding(32, 0, 8, 0)).Children(func() {
		ui.ButtonBase().Key("record").
			Label(func() string {
				if d.phase.Get() == dictRecording {
					return locales.DictateStop()
				}
				return locales.DictateStart()
			}).
			Disabled(func() bool { return d.phase.Get() == dictTranscribing }).
			OnClick(a.toggleDictation).
			Style(recordButton, s.Dynamic(func() s.Attr {
				if d.phase.Get() == dictRecording {
					// White reads on the red of either theme.
					return s.Of(s.Background(s.Palette.Danger), s.TextColor(s.RGBA(255, 255, 255, 1)))
				}
				return s.Background(s.Palette.Accent)
			})).
			Children(func() {
				ui.DynamicOn(func() bool { return d.phase.Get() == dictRecording }, func(on bool) {
					icon := micIcon
					if on {
						icon = stopIcon
					}
					ui.Icon(icon).Style(recordIcon)
				})
			})
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Height(24)).Children(func() {
			ui.Show(func() bool { return d.phase.Get() == dictRecording }, func() {
				a.levelBars(s.Palette.Accent)
			})
			ui.Show(func() bool { return d.phase.Get() == dictTranscribing }, func() {
				ui.Spinner().Label(locales.DictateTranscribing())
			})
			kit.Muted(func() string {
				switch d.phase.Get() {
				case dictRecording:
					if d.discard.Get() {
						return locales.DictateDiscardAgain()
					}
					return locales.DictateListening(minutes(d.heard.Get()))
				case dictTranscribing:
					return a.transcribingText()
				}
				if k := d.shortcut.Get(); !k.IsZero() {
					if a.settings.Get().Hold && a.h.Held != nil {
						return locales.DictateHintHold(k.String())
					}
					return locales.DictateHint(k.String())
				}
				return locales.DictateHintNoShortcut()
			})
			ui.Show(func() bool { return d.phase.Get() == dictRecording }, func() {
				ui.Button(locales.ActionCancel()).Key("cancel-dictation").OnClick(a.cancelDictation)
			})
		})
		ui.Show(func() bool { return d.err.Get() != "" }, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(d.err).Style(s.FontSize(13), danger).Selectable()
				ui.Show(d.allowMic.Get, func() {
					ui.Button(locales.DictateMicSettings()).Key("allow-mic").OnClick(func() { a.h.AllowMic(a.checkAccess) })
				})
				ui.Show(d.allowKey.Get, func() {
					ui.Button(locales.PasteAllow()).Key("allow-keys").OnClick(func() { a.h.AllowKeys(a.checkAccess) })
				})
			})
		})
	})
}

// results are what was said, to copy, with the history's controls when
// history.
func (a *App) results(history bool) {
	d := a.dict
	clearing := ui.NewSignal(false)
	query := ui.NewSignal("")
	shown := ui.NewMemoFunc(func() []spoken {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		if q == "" {
			return d.results.Get()
		}
		return slices.DeleteFunc(slices.Clone(d.results.Get()), func(r spoken) bool {
			return !strings.Contains(strings.ToLower(r.Text), q)
		})
	}, slices.Equal)
	if history {
		ui.AlertDialog(clearing, locales.HistoryClearTitle(), "",
			ui.AlertButton{Label: locales.ActionCancel()},
			ui.AlertButton{Label: locales.HistoryClear(), Destructive: true, OnClick: a.clearHistory})
	}
	ui.Show(func() bool { return len(d.results.Get()) > 0 }, func() {
		if history {
			ui.Row().Style(titleRow, s.Margin(16, 0, 0)).Children(func() {
				kit.Heading(locales.HistoryTitle()).Style(s.Grow(1), s.Margin(0))
				kit.SearchField(query).Placeholder(locales.HistorySearch()).Key("search-history").Label(locales.HistorySearch()).Style(s.Width(200))
				ui.Button(locales.HistoryClear()).Key("clear-history").OnClick(func() { clearing.Set(true) })
			})
		}
		ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
			kit.Muted(locales.HistoryNoMatch()).Style(s.Margin(8, 0, 0))
		})
		ui.Show(func() bool { return len(shown.Get()) > 0 }, func() {
			kit.Panel(func() {
				// A retry changes the dictation, and so its row.
				ui.For(shown.Get, func(r spoken) spoken { return r }, func(r spoken) {
					a.resultRow(r, history)
				})
			})
		})
	})
}

func (a *App) resultRow(r spoken, history bool) {
	d := a.dict
	path := a.audioPath(r)
	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(rowText).Children(func() {
			if r.Failed {
				ui.Text(locales.DictateFailedEntry()).Style(danger)
			} else {
				ui.Text(r.Text).Selectable()
			}
			if history {
				kit.Muted(when(r.At, time.Now()) + a.audioLeft(r, time.Now()))
			}
		})
		if history {
			retrying := func() bool { return d.retrying.Get().Equal(r.At) }
			ui.Show(retrying, func() {
				ui.Spinner().Label(locales.DictateTranscribing())
			})
		}
		if r.Failed && history {
			ui.Button(locales.DictateRetry()).Key("retry").
				Disabled(func() bool { return !d.retrying.Get().IsZero() }).
				OnClick(func() { a.retryDictation(r) })
		}
		if !r.Failed {
			kit.IconButton("copy", copyIcon, locales.DictateCopy(), locales.DictateCopy()).OnClick(func() {
				c := ui.Current()
				c.WriteClipboard(r.Text)
				c.Toast(locales.DictateCopied())
			})
		}
		if history && path != "" && a.h.OpenPath != nil {
			kit.IconButton("play", playIcon, locales.DictatePlay(), locales.DictatePlay()).OnClick(func() { a.h.OpenPath(path) })
		}
		if history && path != "" && a.h.SaveFile != nil {
			kit.IconButton("save", saveIcon, locales.DictateSave(), locales.DictateSave()).OnClick(func() { a.saveRecording(path, r.At) })
		}
		if history {
			kit.IconButton("more", moreIcon, locales.DictateMore(), locales.DictateMore()).Menu(func(m *ui.Menu) {
				if path != "" && !r.Failed {
					again := m.Item(locales.DictateTranscribeAgain()).Disabled(!d.retrying.Peek().IsZero()).OnClick(func() { a.retryDictation(r) })
					if label := a.dictationModelLabel(); label != "" {
						again.Subtitle(label)
					}
					m.Item(locales.DictateForgetAudio()).OnClick(func() { a.forgetAudio(r) })
					m.Separator()
				}
				m.Item(locales.ActionRemove()).Danger().OnClick(func() { a.forget(r) })
			})
		}
	})
}

// audioLeft says when the recording of r goes, once that is close
// enough for the user to save it first.
func (a *App) audioLeft(r spoken, now time.Time) string {
	end := r.At.Add(keepAudio)
	if r.Audio == "" || end.Sub(now) > 3*24*time.Hour {
		return ""
	}
	return " · " + locales.DictateAudioUntil(when(end, now))
}

// when writes the time t of a dictation: the time of day if today, else
// the date too.
func when(t, now time.Time) string {
	t = t.In(now.Location())
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

// levelBars show how loud the microphone hears, the newest on the right.
func (a *App) levelBars(color s.Color) {
	d := a.dict
	ui.Row().Style(s.Gap(3), s.Align(s.Center), s.Height(20)).Children(func() {
		for i := range bars {
			ui.Box().Style(levelBar, s.Background(color), s.Dynamic(func() s.Attr {
				return s.Height(4 + 16*float32(d.levels.Get()[i]))
			}))
		}
	})
}

// transcribingText says that dictation transcribes, and how far it is
// with a long recording.
func (a *App) transcribingText() string {
	if a.dict.waiting.Get() {
		return locales.DictateStillTranscribing()
	}
	if p := a.dict.progress.Get(); p >= 0 {
		return locales.StatusRunning(p)
	}
	return locales.DictateTranscribing()
}

// minutes writes d as m:ss.
func minutes(d time.Duration) string {
	sec := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// PillView is the pill at the bottom of the screen that shows dictation
// while another program is in front.
func (a *App) PillView() {
	kit.Apply()
	d := a.dict
	ui.Current().Root().Style(s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center))
	// Dragging the pill anywhere but its buttons moves it.
	ui.Row().Style(pillStyle).DragWindow().OnWindowDoubleClick(func() {}).Children(func() {
		ui.DynamicOn(func() dictPhase {
			if d.notice.Get() != "" && d.phase.Get() == dictIdle {
				return -1
			}
			return d.phase.Get()
		}, func(p dictPhase) {
			switch p {
			case dictRecording:
				ui.Box().Style(recordDot)
				ui.DynamicOn(d.discard.Get, func(asking bool) {
					if asking {
						ui.Text(locales.DictateDiscardAgain()).Style(s.FontSize(13))
						return
					}
					a.levelBars(s.Palette.InverseText)
					ui.Text(func() string { return minutes(d.heard.Get()) }).Style(s.FontSize(13), s.FontFeatures("tnum"))
				})
				ui.ButtonBase().Key("pill-stop").Label(locales.DictateStop()).OnClick(a.stopDictation).Style(pillButton).Children(func() {
					ui.Icon(stopIcon).Style(s.Width(16), s.Height(16))
				})
				ui.ButtonBase().Key("pill-cancel").Label(locales.ActionCancel()).OnClick(a.cancelDictation).Style(pillButton).Children(func() {
					ui.Icon(cancelIcon).Style(s.Width(16), s.Height(16))
				})
			case dictTranscribing:
				ui.Spinner().Label(locales.DictateTranscribing()).Style(s.TextColor(s.Palette.InverseText))
				ui.Text(a.transcribingText).Style(s.FontSize(13), s.FontFeatures("tnum"), s.Padding(0, 8, 0, 0))
			default:
				ui.Text(d.notice).Style(s.FontSize(13), s.MaxLines(2), s.Padding(0, 8, 0, 0))
			}
		})
	})
}

// dictateSettings are the settings of dictation.
func (a *App) dictateSettings() {
	d := a.dict
	kit.Heading(locales.PageDictate())
	kit.Panel(func() {
		// Dictation may use a smaller, faster model than files.
		ui.Show(func() bool { return len(a.models.Get()) > 1 }, func() {
			kit.SettingRow(locales.OptionModel(), "", func() {
				ui.Dynamic(func() {
					models := a.models.Get()
					files := []string{""}
					labels := []string{locales.DictateModelSame()}
					for _, m := range models {
						files, labels = append(files, m.File), append(labels, m.Label)
					}
					chosen := ui.NewSignal(labels[max(slices.Index(files, a.settings.Peek().DictateModel), 0)])
					kit.Select(chosen, labels, func() {
						file := files[slices.Index(labels, chosen.Peek())]
						a.setSettings(func(set *Settings) { set.DictateModel = file })
					}).Key("dictate-model").Label(locales.DictateModelLabel())
				})
			})
		})
		a.listMics()
		ui.Show(func() bool { return len(a.mics.Get()) > 0 }, func() {
			kit.SettingRow(locales.MicLabel(), "", func() {
				ui.Dynamic(func() {
					names := append([]string{""}, a.mics.Get()...)
					labels := append([]string{locales.MicDefault()}, a.mics.Get()...)
					// A microphone chosen and unplugged stays chosen, and
					// the default one records meanwhile.
					if mic := a.settings.Peek().Microphone; mic != "" && !slices.Contains(names, mic) {
						names, labels = append(names, mic), append(labels, locales.MicGone(mic))
					}
					chosen := ui.NewSignal(labels[max(slices.Index(names, a.settings.Peek().Microphone), 0)])
					kit.Select(chosen, labels, func() {
						name := names[slices.Index(labels, chosen.Peek())]
						a.setSettings(func(set *Settings) { set.Microphone = name })
					}).Key("microphone").Label(locales.MicLabel())
				})
			})
		})
		k := ui.NewSignal(d.shortcut.Peek())
		ui.DynamicOn(func() bool { return a.settings.Get().Hold }, func(hold bool) {
			detail := locales.ShortcutDetail()
			if hold {
				detail = locales.ShortcutDetailHold()
			}
			kit.SettingRow(locales.ShortcutLabel(), detail, func() {
				ui.ShortcutRecorder(k).OnRecording(d.hotkey.Suspend).Validate(checkShortcut).Key("shortcut").Label(locales.ShortcutLabel()).OnChange(func() {
					a.saveShortcut(k.Peek())
					// A shortcut another program holds is not taken up.
					if got := d.shortcut.Peek(); got != k.Peek() {
						k.Set(got)
					}
				})
			})
		})
		ui.Show(func() bool { return d.shortcutErr.Get() != "" }, func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(0, 16, 12, 16)).Children(func() {
				ui.Text(d.shortcutErr).Style(s.FontSize(12), danger, s.Grow(1)).Selectable()
				ui.Show(d.shortcutFailed.Get, func() {
					ui.Button(locales.ActionRetry()).Key("retry-shortcut").OnClick(a.RetryShortcut)
				})
			})
		})
		ui.Show(func() bool { return desk.CheckHotkey(d.shortcut.Get()) == desk.HotkeySwitchesInput }, func() {
			kit.Muted(locales.ShortcutSwitchesInput()).Style(s.Padding(0, 16, 12, 16))
		})
		if a.h.Held != nil {
			hold := ui.NewSignal(a.settings.Peek().Hold)
			kit.SettingRow(locales.HoldLabel(), "", func() {
				ui.Switch(hold, "").Key("hold").Label(locales.HoldLabel()).OnChange(func() {
					on := hold.Peek()
					a.setSettings(func(set *Settings) { set.Hold = on })
				})
			})
		}
		keep := ui.NewSignal(a.settings.Peek().KeepText)
		kit.SettingRow(locales.KeepTextLabel(), locales.KeepTextDetail(), func() {
			ui.Switch(keep, "").Key("keep-text").Label(locales.KeepTextLabel()).OnChange(func() {
				on := keep.Peek()
				a.setSettings(func(set *Settings) { set.KeepText = on })
			})
		})
		sounds := ui.NewSignal(!a.settings.Peek().NoSounds)
		kit.SettingRow(locales.SoundsLabel(), "", func() {
			ui.Switch(sounds, "").Key("sounds").Label(locales.SoundsLabel()).OnChange(func() {
				on := sounds.Peek()
				a.setSettings(func(set *Settings) { set.NoSounds = !on })
			})
		})
		if a.h.Mute != nil {
			mute := ui.NewSignal(a.settings.Peek().Mute)
			kit.SettingRow(locales.MuteLabel(), "", func() {
				ui.Switch(mute, "").Key("mute").Label(locales.MuteLabel()).OnChange(func() {
					on := mute.Peek()
					a.setSettings(func(set *Settings) { set.Mute = on })
				})
			})
		}
		fillers := ui.NewSignal(a.settings.Peek().RemoveFillers)
		kit.SettingRow(locales.FillersLabel(), locales.FillersDetail(), func() {
			ui.Switch(fillers, "").Key("fillers").Label(locales.FillersLabel()).OnChange(func() {
				on := fillers.Peek()
				a.setSettings(func(set *Settings) { set.RemoveFillers = on })
			})
		})
		afters := []string{"", "space", "enter"}
		after := ui.NewSignal(max(slices.Index(afters, a.settings.Peek().After), 0))
		kit.SettingRow(locales.AfterLabel(), "", func() {
			kit.Segmented("after", after, locales.AfterNothing(), locales.AfterSpace(), locales.AfterEnter()).Label(locales.AfterLabel()).OnChange(func() {
				v := afters[after.Peek()]
				a.setSettings(func(set *Settings) { set.After = v })
			})
		})
		typings := []string{"", "keys"}
		labels := []string{locales.TypingPaste(), locales.TypingKeys()}
		if runtime.GOOS == "windows" {
			typings = []string{"", "shift-insert", "keys"}
			labels = []string{locales.TypingPaste(), locales.TypingShiftInsert(), locales.TypingKeys()}
		}
		typing := ui.NewSignal(labels[max(slices.Index(typings, a.settings.Peek().Typing), 0)])
		kit.SettingRow(locales.TypingLabel(), locales.TypingDetail(), func() {
			kit.Select(typing, labels, func() {
				v := typings[slices.Index(labels, typing.Peek())]
				a.setSettings(func(set *Settings) { set.Typing = v })
			}).Key("typing").Label(locales.TypingLabel())
		})
	})
	a.replacements()
}

// replacements are the words dictation types in place of others.
func (a *App) replacements() {
	kit.Heading(locales.ReplaceTitle())
	kit.Muted(locales.ReplaceDetail()).Style(s.Margin(0, 0, 8))
	kit.Panel(func() {
		ui.For(func() []textfix.Replacement { return a.settings.Get().Replacements }, func(r textfix.Replacement) string { return r.Heard }, func(r textfix.Replacement) {
			ui.Row().Style(rowStyle).Children(func() {
				ui.Text(r.Heard).Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Selectable()
				ui.Text("→").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(r.Typed).Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Selectable()
				kit.IconButton("remove-replacement", removeIcon, locales.ActionRemove(), locales.ActionRemove()).OnClick(func() {
					a.setSettings(func(set *Settings) {
						set.Replacements = slices.DeleteFunc(slices.Clone(set.Replacements), func(x textfix.Replacement) bool { return x.Heard == r.Heard })
					})
				})
			})
		})
		heard, typed := ui.NewSignal(""), ui.NewSignal("")
		add := func() {
			h, t := strings.TrimSpace(heard.Peek()), strings.TrimSpace(typed.Peek())
			if h == "" {
				return
			}
			a.setSettings(func(set *Settings) {
				rs := slices.DeleteFunc(slices.Clone(set.Replacements), func(x textfix.Replacement) bool { return strings.EqualFold(x.Heard, h) })
				set.Replacements = append(rs, textfix.Replacement{Heard: h, Typed: t})
			})
			heard.Set("")
			typed.Set("")
		}
		ui.Row().Style(rowStyle).Children(func() {
			ui.TextInput(heard).OnSubmit(add).Placeholder(locales.ReplaceHeard()).Key("heard").Label(locales.ReplaceHeard()).Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
			ui.Text("→").Style(s.TextColor(s.Palette.TextMuted))
			ui.TextInput(typed).OnSubmit(add).Placeholder(locales.ReplaceTyped()).Key("typed").Label(locales.ReplaceTyped()).Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
			ui.Button(locales.ReplaceAdd()).Key("add-replacement").Disabled(func() bool { return strings.TrimSpace(heard.Get()) == "" }).OnClick(add)
		})
	})
}

// checkShortcut refuses a shortcut without Ctrl, Alt or Win (Control,
// Option or Command on a Mac): alone, its key would stop typing in every
// program.
func checkShortcut(k ui.KeyShortcut) error {
	if desk.CheckHotkey(k) == desk.HotkeyNeedsModifier {
		if runtime.GOOS == "darwin" {
			return errors.New(locales.ShortcutNeedsModifierMac())
		}
		return errors.New(locales.ShortcutNeedsModifier())
	}
	return nil
}
