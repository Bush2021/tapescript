package app

import (
	"cmp"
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

const bars = 5

var (
	levelBar   = s.Of(s.Width(4), s.Radius(2))
	pillColors = s.Of(s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, .25)}))
	pillStyle = s.Of(pillColors, s.Gap(10), s.Align(s.Center), s.Padding(8, 16), s.Height(48), s.Radius(24))
	// cardStyle is the pill while it shows what is said.
	cardStyle  = s.Of(pillColors, s.Width(420), s.Padding(12, 8, 6, 16), s.Gap(4), s.Radius(16))
	pillButton = s.Of(s.Width(32), s.Height(32), s.Radius(16), s.Justify(s.Center),
		s.Hover(s.Background(s.RGBA(255, 255, 255, .15))))
	recordDot = s.Of(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.Danger))
)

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

// recorder shows a recording for the library, or a dictation, while it
// goes on.
func (a *App) recorder() {
	d := a.dict
	ui.Column().Style(kit.Surface, s.Padding(16, 18), s.Gap(10), s.Justify(s.Center), s.MinHeight(startHeight)).Children(func() {
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return d.phase.Get() == dictRecording }, func() {
				ui.Box().Style(recordDot)
				a.levelBars(s.Palette.Accent)
			}, func() {
				ui.Spinner().Label(locales.DictateTranscribing())
			})
			ui.Text(func() string {
				switch {
				case d.phase.Get() != dictRecording:
					return a.transcribingText()
				case d.discard.Get():
					return locales.DictateDiscardAgain()
				case d.waiting.Get():
					return locales.DictateWhileRecording()
				case d.keeping.Get():
					return locales.RecordingNow(minutes(d.heard.Get()))
				}
				return locales.DictateListening(minutes(d.heard.Get()))
			}).Style(s.Grow(1), s.FontFeatures("tnum"))
			ui.Show(func() bool { return d.phase.Get() == dictRecording }, func() {
				ui.Button(locales.ActionCancel()).Key("cancel-dictation").OnClick(a.cancelDictation)
				ui.PrimaryButton(locales.DictateStop()).Key("stop").OnClick(a.stopDictation)
			})
		})
		ui.Show(func() bool { return d.said.Get() != "" }, func() { a.saidText(3) })
	})
}

// saidLine is the height of a line of what is said.
const saidLine = 21

// saidText shows the last lines of what was said so far.
func (a *App) saidText(lines float32) {
	ui.ScrollView().FollowEnd().Style(s.MaxHeight(lines * saidLine)).Children(func() {
		ui.Text(a.dict.said).Style(s.FontSize(14), s.LineHeight(saidLine/14.0))
	})
}

// recordProblem is what went wrong with the microphone or the typing.
func (a *App) recordProblem() {
	d := a.dict
	ui.Show(func() bool { return d.err.Get() != "" }, func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(d.err).Style(s.FontSize(13), danger, s.Grow(1), s.MinWidth(0)).Selectable()
			ui.Show(d.allowMic.Get, func() {
				ui.Button(locales.DictateMicSettings()).Key("allow-mic").OnClick(func() { a.h.AllowMic(a.checkAccess) })
			})
			ui.Show(d.allowKey.Get, func() {
				ui.Button(locales.PasteAllow()).Key("allow-keys").OnClick(func() { a.h.AllowKeys(a.checkAccess) })
			})
			kit.IconButton("dismiss-problem", cancelIcon, locales.ActionDismiss(), "").OnClick(func() { d.err.Set("") })
		})
	})
}

// spokenRow is a dictation in the library's list: a click on its text
// shows it whole.
func (a *App) spokenRow(r spoken) {
	d := a.dict
	path := a.audioPath(r)
	whole := ui.NewSignal(false)
	ui.Row().Style(rowStyle).Children(func() {
		ui.Icon(micIcon).Style(rowIcon)
		ui.ButtonBase().Key("text").Style(rowBody).OnClick(func() { whole.Set(!whole.Peek()) }).Children(func() {
			if r.Failed {
				ui.Text(locales.DictateFailedEntry()).Style(danger)
			} else {
				ui.Text(r.Text).Style(s.When(func() bool { return !whole.Get() }, s.MaxLines(2)))
			}
			note := r.At.Local().Format("15:04")
			if r.Unsent {
				note += " · " + locales.DictateUnsent()
			}
			kit.Muted(note + a.audioLeft(r, time.Now()))
		})
		ui.Show(func() bool { return d.retrying.Get().Equal(r.At) }, func() {
			ui.Spinner().Label(locales.DictateTranscribing())
		})
		if r.Failed {
			ui.Button(locales.DictateRetry()).Key("retry").
				Disabled(func() bool { return !d.retrying.Get().IsZero() }).
				OnClick(func() { a.retryDictation(r) })
		} else {
			kit.IconButton("copy", copyIcon, locales.DictateCopy(), locales.DictateCopy()).OnClick(func() {
				c := ui.Current()
				c.WriteClipboard(r.Text)
				c.Toast(locales.DictateCopied())
			})
		}
		if path != "" {
			pl := newPlayer(path, ui.NewSignal(time.Duration(0)))
			pl.button()
			ui.Watch(pl.err.Get, func(err, _ string) {
				if err != "" {
					pl.c.Toast(err)
				}
			})
		}
		kit.IconButton("more", moreIcon, locales.DictateMore(), locales.DictateMore()).Menu(func(m *ui.Menu) {
			if path != "" {
				if a.h.SaveFile != nil {
					m.Item(locales.DictateSave()).OnClick(func() { a.saveRecording(path, r.At) })
				}
				if !r.Failed {
					again := m.Item(locales.DictateTranscribeAgain()).Disabled(!d.retrying.Peek().IsZero()).OnClick(func() { a.retryDictation(r) })
					if label := a.dictationModelLabel(); label != "" {
						again.Subtitle(label)
					}
					m.Item(locales.DictateForgetAudio()).OnClick(func() { a.forgetAudio(r) })
				}
				m.Separator()
			}
			m.Item(locales.ActionDelete()).Danger().OnClick(func() { a.askedSaid.Set(r); a.askingForget.Set(true) })
		})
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
// while another program is in front: a card with what is said, or a short
// notice.
func (a *App) PillView() {
	kit.Apply()
	d := a.dict
	ui.Current().Root().Style(s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.End), s.Padding(0, 0, 10))
	ui.DynamicOn(func() pillShape {
		switch p := d.phase.Get(); {
		case p != dictIdle && (d.said.Get() != "" || p == dictRecording && d.following.Get()):
			return pillCard
		case p == dictRecording:
			return pillMeter
		case p == dictTranscribing:
			return pillBusy
		}
		return pillNotice
	}, func(shape pillShape) {
		// Dragging the pill anywhere but its buttons moves it.
		if shape == pillCard {
			ui.Column().Style(cardStyle).DragWindow().OnWindowDoubleClick(func() {}).Children(a.pillCard)
			return
		}
		ui.Row().Style(pillStyle).DragWindow().OnWindowDoubleClick(func() {}).Children(func() {
			switch shape {
			case pillMeter:
				a.pillMeter()
			case pillBusy:
				a.pillBusy()
			default:
				ui.Text(d.notice).Style(s.FontSize(13), s.MaxLines(2))
			}
		})
	})
}

// pillShape is what the pill shows.
type pillShape int

const (
	pillNotice pillShape = iota
	pillMeter
	pillBusy
	pillCard
)

// pillBusy says that the recording is transcribed.
func (a *App) pillBusy() {
	ui.Spinner().Label(locales.DictateTranscribing()).Style(s.TextColor(s.Palette.InverseText))
	ui.Text(a.transcribingText).Style(s.FontSize(13), s.FontFeatures("tnum"))
}

// pillCard shows what is said over how the recording goes.
func (a *App) pillCard() {
	d := a.dict
	ui.Column().Style(s.Height(2 * saidLine)).Children(func() {
		ui.Show(func() bool { return d.said.Get() != "" }, func() { a.saidText(2) }, func() {
			ui.Text(locales.DictateSpeak()).Style(s.FontSize(14), s.LineHeight(saidLine/14.0), s.Opacity(.6))
		})
	})
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Height(32)).Children(func() {
		ui.Show(func() bool { return d.phase.Get() == dictRecording }, a.pillMeter, a.pillBusy)
	})
}

// pillMeter shows that the microphone hears, with buttons to end it.
func (a *App) pillMeter() {
	d := a.dict
	ui.Box().Style(recordDot)
	a.levelBars(s.Palette.InverseText)
	ui.Text(func() string {
		switch {
		case d.discard.Get():
			return locales.DictateDiscardAgain()
		case d.waiting.Get():
			return locales.DictateWhileRecording()
		}
		return minutes(d.heard.Get())
	}).Style(s.FontSize(13), s.FontFeatures("tnum"), s.Grow(1))
	ui.ButtonBase().Key("pill-stop").Label(locales.DictateStop()).OnClick(a.stopDictation).Style(pillButton).Children(func() {
		ui.Icon(stopIcon).Style(s.Width(16), s.Height(16))
	})
	ui.ButtonBase().Key("pill-cancel").Label(locales.ActionCancel()).OnClick(a.cancelDictation).Style(pillButton).Children(func() {
		ui.Icon(cancelIcon).Style(s.Width(16), s.Height(16))
	})
}

// dictateSettings are the settings of dictation.
func (a *App) dictateSettings() {
	d := a.dict
	kit.Heading(locales.PageDictate())
	a.accessPanel()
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
		a.micSetting()
		detail := locales.ShortcutDetail()
		if a.h.Held != nil {
			detail = locales.ShortcutDetailHold()
		}
		a.shortcutSetting(detail)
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
		typings := []string{"keys", "paste"}
		labels := []string{locales.TypingKeys(), locales.TypingPaste()}
		if runtime.GOOS == "windows" {
			typings, labels = append(typings, "shift-insert"), append(labels, locales.TypingShiftInsert())
		}
		typing := ui.NewSignal(labels[max(slices.Index(typings, cmp.Or(a.settings.Peek().Typing, defaultTyping())), 0)])
		kit.SettingRow(locales.TypingLabel(), locales.TypingDetail(), func() {
			kit.Select(typing, labels, func() {
				v := typings[slices.Index(labels, typing.Peek())]
				a.setSettings(func(set *Settings) { set.Typing = v })
			}).Key("typing").Label(locales.TypingLabel())
		})
		ui.Show(func() bool { return len(d.results.Get()) > 0 }, func() {
			kit.SettingRow(locales.HistoryClearLabel(), "", func() {
				ui.Button(locales.HistoryClear()).Key("clear-history").OnClick(func() { a.askingClear.Set(true) })
			})
		})
	})
	a.replacements()
}

// micSetting is the row of the microphone, while there is one.
func (a *App) micSetting() {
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
}

// shortcutSetting is the row of the shortcut, with what is wrong with it.
func (a *App) shortcutSetting(detail string) {
	d := a.dict
	k := ui.NewSignal(d.shortcut.Peek())
	kit.SettingRow(locales.ShortcutLabel(), detail, func() {
		ui.ShortcutRecorder(k).OnRecording(d.hotkey.Suspend).Validate(checkShortcut).Key("shortcut").Label(locales.ShortcutLabel()).OnChange(func() {
			a.saveShortcut(k.Peek())
			// A shortcut another program holds is not taken up.
			if got := d.shortcut.Peek(); got != k.Peek() {
				k.Set(got)
			}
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
