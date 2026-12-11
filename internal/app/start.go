package app

import (
	"runtime"

	"github.com/Bush2021/mygo-kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/locales"
)

var (
	startIcon = kit.Icon(`<path d="m3 17 2 2 4-4"/><path d="m3 7 2 2 4-4"/><path d="M13 6h8"/><path d="M13 12h8"/><path d="M13 18h8"/>`)
	checkIcon = kit.Icon(`<path d="M20 6 9 17l-5-5"/>`)
)

// startPage takes a first run through what dictation needs: a model, the
// system's leave, and a try. Files need only the model.
func (a *App) startPage() {
	kit.Title(locales.PageStart())
	haveModel := func() bool { return len(a.models.Get()) > 0 }
	step(locales.StartModel(), haveModel)
	a.offerPanel(nil)
	if acc := a.access.Peek(); !acc.mic || !acc.keys {
		step(locales.StartAllow(), func() bool { acc := a.access.Get(); return acc.mic && acc.keys })
		kit.Panel(func() {
			kit.SettingRow(locales.StartMic(), locales.StartMicDetail(), func() {
				a.allowButton("allow-mic", func() bool { return a.access.Get().mic }, a.h.AllowMic)
			})
			if a.h.KeysAllowed != nil {
				kit.SettingRow(locales.StartKeys(), locales.StartKeysDetail(), func() {
					a.allowButton("allow-keys", func() bool { return a.access.Get().keys }, a.h.AllowKeys)
				})
			}
		})
	}
	step(locales.StartTry(), func() bool { return len(a.dict.results.Get()) > 0 })
	kit.Card(func() {
		ui.Show(haveModel, a.recorder, func() {
			kit.Muted(locales.DictateNoModel()).Style(s.Padding(24, 0), s.TextAlign(s.Center), s.Width(s.Fill))
		})
	})
	a.results(false)
	ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(16), s.Margin(8, 0, 0)).Children(func() {
		kit.Muted(a.stayNote()).Style(s.Grow(1))
		ui.PrimaryButton(locales.StartDone()).Key("start-done").OnClick(a.finishStart)
	})
}

// step names a part of the Get started page, marked once it is done.
func step(title string, done func() bool) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Margin(12, 0, 0), kit.Flow).Children(func() {
		ui.Text(title).Style(s.FontWeight(600))
		ui.Show(done, func() {
			ui.Icon(checkIcon).Label(locales.StatusDone()).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Success))
		})
	})
}

// allowButton asks the system for what allowed reports, until it is
// given.
func (a *App) allowButton(key string, allowed func() bool, allow func(done func())) {
	ui.DynamicOn(allowed, func(ok bool) {
		if ok {
			kit.Muted(locales.StartAllowed())
			return
		}
		ui.Button(locales.PasteAllow()).Key(key).OnClick(func() { allow(a.checkAccess) })
	})
}

// stayNote says that closing the window leaves the app running, where
// the shortcut still works.
func (a *App) stayNote() string {
	mac := runtime.GOOS == "darwin"
	if k := a.dict.shortcut.Peek(); !k.IsZero() {
		if mac {
			return locales.StartStayMenuBar(k.String())
		}
		return locales.StartStayTray(k.String())
	}
	if mac {
		return locales.StartStayMenuBarNoShortcut()
	}
	return locales.StartStayTrayNoShortcut()
}

// finishStart puts the Get started page away for good.
func (a *App) finishStart() {
	a.setSettings(func(set *Settings) { set.Welcomed = true })
	a.page.Set(pageFiles)
}
