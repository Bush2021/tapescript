package app

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/media"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

var (
	filesIcon    = kit.Icon(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="M8 13h8M8 17h5"/>`)
	settingsIcon = kit.Icon(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	dropIcon     = kit.Icon(`<path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M5 21h14"/>`)
	modelIcon    = kit.Icon(`<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>`)
	cancelIcon   = kit.Icon(`<path d="M18 6 6 18M6 6l12 12"/>`)
	openIcon     = kit.Icon(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	folderIcon   = kit.Icon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	retryIcon    = kit.Icon(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>`)
	moreIcon     = kit.Icon(`<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>`)
	removeIcon   = kit.Icon(`<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
)

var (
	rowStyle  = s.Of(s.Gap(12), s.Align(s.Center), s.Padding(10, 16), kit.RowMotion)
	rowText   = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	danger    = s.TextColor(s.Palette.Danger)
	titleRow  = s.Of(s.Gap(12), s.Align(s.Center))
	dropFrame = s.Of(s.Grow(1), s.MinHeight(0))
)

// View is the window's view.
func (a *App) View() {
	kit.Apply()
	// After the view is made, which shows the list as it was until then.
	ui.Current().Post(a.refreshModels)
	c := ui.Current()
	ui.Watch(a.guide.Get, func(now, before guideStep) {
		// Closing the window leaves the app running, where the shortcut
		// still works.
		if now == guideDone && before != guideDone {
			c.AddToast(ui.Toast{Title: a.stayNote(), Timeout: 10 * time.Second})
		}
	})
	active := ui.Current().WindowActive()
	ui.Watch(active.Get, func(now, _ bool) {
		a.front = now
		a.syncPill()
		if now {
			a.refreshModels()
			a.checkAccess()
		}
	})
	ui.AlertDialog(a.asking, locales.QuitTitle(), locales.QuitMessage(),
		ui.AlertButton{Label: locales.QuitKeep()},
		ui.AlertButton{Label: locales.QuitButton(), Destructive: true, OnClick: a.quit})
	ui.AlertDialog(a.askingClear, locales.HistoryClearTitle(), locales.HistoryClearMessage(),
		ui.AlertButton{Label: locales.ActionCancel()},
		ui.AlertButton{Label: locales.HistoryClear(), Destructive: true, OnClick: a.clearHistory})
	ui.AlertDialog(a.askingDictation, locales.QuitDictationTitle(), locales.QuitDictationMessage(),
		ui.AlertButton{Label: locales.QuitDictationKeep()},
		ui.AlertButton{Label: locales.QuitButton(), Destructive: true, OnClick: a.quit})
	ui.Show(func() bool { return a.guide.Get() == guideDone }, a.shell, a.guideView)
}

// shell is the window once the guide is done.
func (a *App) shell() {
	kit.Shell(a.sidebar, func() {
		type shown struct {
			page string
			doc  *document
		}
		ui.DynamicOn(func() shown {
			if p := a.page.Get(); p != pageLibrary {
				return shown{page: p}
			}
			return shown{pageLibrary, a.opened.Get()}
		}, func(now shown) {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), kit.PageEnter).Children(func() {
				switch {
				case now.page == pageSettings:
					kit.NarrowPage(a.settingsPage)
				case now.doc != nil:
					a.documentPage(now.doc)
				default:
					a.libraryPage()
				}
			})
		})
	})
}

func (a *App) sidebar() {
	kit.SidebarHeader(locales.AppTitle(), "")
	ui.Sidebar(a.page, func() {
		// From a document's page it leads back to the list.
		kit.NavItem(a.page, pageLibrary, filesIcon, locales.PageLibrary(), nil).OnPressInside(a.showLibrary)
		kit.NavItem(a.page, pageSettings, settingsIcon, locales.PageSettings(), nil)
	}).Style(s.Grow(1), s.Background(s.Transparent)).Label(locales.AppTitle())
}

// modelActions offer the model that suggested returns, and show its
// download, or another's started elsewhere. other leads to the other models.
func (a *App) modelActions(suggested func() offer, other func()) {
	ui.Dynamic(func() {
		o := suggested()
		for _, x := range slices.Concat(offers, []offer{tinyOffer(ui.Untrack(a.speaks))}, packOffers) {
			if a.fetches[x.Name].active.Get() {
				o = x
				break
			}
		}
		f := a.fetches[o.Name]
		if f.active.Peek() {
			ui.Column().Style(s.Gap(8), s.Width(360), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Text(o.Label).Style(s.Grow(1))
					kit.Figure(kit.Muted(func() string { return locales.ModelDownloading(f.progress.Get()) }))
				})
				ui.ProgressBar(f.progress).Label(o.Label).Style(s.Width(s.Fill))
				ui.Button(locales.ActionCancelDownload()).Key("cancel-download").Style(s.Margin(4, 0, 0)).OnClick(func() { a.cancelDownload(o) })
			})
			return
		}
		ui.Column().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return f.err.Get() != "" }, func() {
				ui.Text(func() string { return locales.ModelFailed(f.err.Get()) }).Style(s.FontSize(12), s.TextAlign(s.Center), danger).Selectable()
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton(locales.ModelDownloadButton(o.Label, kit.Size(o.size()))).Key("download-first").OnClick(func() { a.download(o) })
				ui.Button(locales.ModelsOther()).Key("other-models").OnClick(other)
			})
		})
	})
}

// stayNote says that closing the window leaves the app running, where
// the shortcut still works.
func (a *App) stayNote() string {
	mac := runtime.GOOS == "darwin"
	if k := a.dict.shortcut.Peek(); !k.IsZero() {
		if mac {
			return locales.StayMenuBar(k.String())
		}
		return locales.StayTray(k.String())
	}
	if mac {
		return locales.StayMenuBarNoShortcut()
	}
	return locales.StayTrayNoShortcut()
}

func (a *App) openModels() {
	dir := a.modelsDir()
	if err := os.MkdirAll(dir, 0o755); err == nil {
		a.h.OpenPath(dir)
	}
}

func (a *App) pickFiles() {
	if files := a.chooseFiles(); len(files) > 0 {
		a.add(files)
	}
}

// chooseFiles asks for files to transcribe.
func (a *App) chooseFiles() []string {
	var exts []string
	for _, e := range media.Extensions {
		exts = append(exts, e[1:])
	}
	exts = append(exts, "srt", "vtt")
	return a.h.PickFiles(locales.FilesPickTitle(), locales.FilesMedia(), exts)
}

// transcribeSettings are how recordings and files are transcribed.
func (a *App) transcribeSettings() {
	kit.Heading(locales.SettingsTranscribe())
	kit.Panel(func() {
		kit.SettingRow(locales.OptionModel(), "", func() {
			ui.Dynamic(func() {
				models := a.models.Get()
				labels := make([]string, len(models))
				for i, m := range models {
					labels[i] = m.Label
				}
				label := func(file string) string {
					if i := slices.IndexFunc(models, func(m Model) bool { return m.File == file }); i >= 0 {
						return labels[i]
					}
					return ""
				}
				chosen := ui.NewSignal(label(a.chosenModel()))
				ui.Watch(a.chosenModel, func(file, _ string) { chosen.Set(label(file)) })
				kit.Select(chosen, labels, func() {
					i := slices.Index(labels, chosen.Peek())
					a.setSettings(func(set *Settings) { set.Model = models[i].File })
					a.readInfo()
				}).Key("model").Label(locales.OptionModel())
			})
		})
		kit.SettingRow(locales.OptionLanguage(), "", func() {
			ui.Dynamic(func() {
				info := a.info.Get()
				var codes, labels []string
				if info.Detects || len(info.Languages) == 0 {
					codes, labels = append(codes, ""), append(labels, locales.OptionLanguageDetect())
				}
				for _, l := range info.Languages {
					codes, labels = append(codes, l), append(labels, languageName(l))
				}
				chosen := ui.NewSignal(labels[max(slices.Index(codes, ui.Untrack(a.language)), 0)])
				kit.Select(chosen, labels, func() {
					code := codes[slices.Index(labels, chosen.Peek())]
					a.setSettings(func(set *Settings) { set.Language = code })
				}).Key("language").Label(locales.OptionLanguage())
			})
		})
		// Chinese, said or detected, in the characters the user reads.
		ui.Show(func() bool {
			said := a.info.Get().Languages
			if l := a.language(); l != "" {
				said = []string{l}
			}
			return slices.Contains(said, "zh") || slices.Contains(said, "yue")
		}, func() {
			trad := ui.NewSignal(index(a.traditional()))
			kit.SettingRow(locales.ChineseLabel(), "", func() {
				kit.Segmented("chinese", trad, locales.ChineseSimplified(), locales.ChineseTraditional()).Label(locales.ChineseLabel()).OnChange(func() {
					v := "simplified"
					if trad.Peek() == 1 {
						v = "traditional"
					}
					a.setSettings(func(set *Settings) { set.Chinese = v })
				})
			})
		})
		auto := ui.NewSignal(a.settings.Peek().AutoSave)
		kit.SettingRow(locales.AutoSaveLabel(), autoSaveDetail(), func() {
			ui.Switch(auto, "").Key("auto-save").Label(locales.AutoSaveLabel()).OnChange(func() {
				on := auto.Peek()
				a.setSettings(func(set *Settings) { set.AutoSave = on })
			})
		})
		ui.Show(auto, a.outputRows)
	})
}

// outputRows choose the files AutoSave writes.
func (a *App) outputRows() {
	chosen := a.settings.Peek().formats()
	on := make([]*ui.Signal[bool], len(transcript.Formats))
	for i, f := range transcript.Formats {
		on[i] = ui.NewSignal(slices.Contains(chosen, f))
	}
	subtitles := func() bool { return on[0].Get() || on[1].Get() }
	// Seven boxes take the row's width, so they go under the label.
	ui.Column().Style(s.Padding(12, 16), s.Gap(10), kit.RowMotion).Children(func() {
		ui.Text(locales.OptionOutput())
		ui.Row().Style(s.Gap(20), s.Wrap(true)).Children(func() {
			for i, f := range transcript.Formats {
				// One format at least stays chosen.
				only := func() bool {
					return on[i].Get() && !slices.ContainsFunc(on, func(o *ui.Signal[bool]) bool { return o != on[i] && o.Get() })
				}
				kit.Checkbox(on[i], strings.ToUpper(string(f))).Key(string(f)).Disabled(only).OnChange(func() {
					var fs []transcript.Format
					for i, f := range transcript.Formats {
						if on[i].Peek() {
							fs = append(fs, f)
						}
					}
					a.setSettings(func(set *Settings) { set.Formats = fs })
				})
			}
		})
	})
	ui.Show(subtitles, func() {
		short := ui.NewSignal(index(a.settings.Peek().ShortCues))
		kit.SettingRow(locales.OptionCues(), locales.OptionCuesDetail(), func() {
			kit.Segmented("cues", short, locales.OptionCuesStandard(), locales.OptionCuesShort()).Label(locales.OptionCues()).OnChange(func() {
				on := short.Peek() == 1
				a.setSettings(func(set *Settings) { set.ShortCues = on })
			})
		})
	})
}

func (a *App) statusText(j *job) string {
	switch j.status.Get() {
	case running:
		p := j.progress.Get()
		if p <= 0 {
			return locales.StatusStarting()
		}
		// The time left, once there is enough done to tell it.
		if spent := time.Since(j.started); p >= 0.02 && spent >= 10*time.Second {
			left := time.Duration(float64(spent) * (1 - p) / p)
			return locales.StatusLeft(p, max(1, int((left+time.Minute-1)/time.Minute)))
		}
		return locales.StatusRunning(p)
	case failed:
		return locales.StatusFailed(j.err.Get())
	case canceled:
		return locales.StatusCanceled()
	}
	if len(a.models.Get()) == 0 && !transcript.IsSubtitles(j.doc.source) {
		return locales.StatusNoModel()
	}
	return locales.StatusQueued()
}

// autoSaveDetail says where the files go that a new one replaces.
func autoSaveDetail() string {
	if runtime.GOOS == "darwin" {
		return locales.AutoSaveDetailMac()
	}
	return locales.AutoSaveDetail()
}

// index is the place of the second of two choices when on, of the first
// when not.
func index(on bool) int {
	if on {
		return 1
	}
	return 0
}

// clock writes d as 1:02:03, or 2:03 under an hour.
func clock(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func (a *App) settingsPage() {
	kit.Title(locales.PageSettings())
	if a.store.Unread() {
		ui.Text(locales.SettingsUnread()).Style(danger).Selectable()
	}
	kit.Heading(locales.SettingsLook())
	kit.Panel(func() {
		themes := []string{"", "light", "dark"}
		theme := ui.NewSignal(max(slices.Index(themes, a.settings.Peek().Theme), 0))
		kit.SettingRow(locales.ThemeLabel(), "", func() {
			kit.Segmented("theme", theme, locales.ThemeSystem(), locales.ThemeLight(), locales.ThemeDark()).Label(locales.ThemeLabel()).OnChange(func() {
				name := themes[theme.Peek()]
				a.setSettings(func(set *Settings) { set.Theme = name })
				a.h.SetTheme(name)
			})
		})
		tags := append([]string{""}, locales.Catalog.Languages()...)
		labels := make([]string, len(tags))
		for i, tag := range tags {
			labels[i] = locales.LanguageSystem()
			if tag != "" {
				labels[i] = i18n.Autonym(tag)
			}
		}
		lang := ui.NewSignal(max(slices.Index(tags, a.h.Language), 0))
		kit.SettingRow(locales.LanguageLabel(), "", func() {
			kit.Segmented("language", lang, labels...).Label(locales.LanguageLabel()).OnChange(func() {
				a.h.Language = tags[lang.Peek()]
				a.h.SetLanguage(a.h.Language)
			})
		})
	})
	a.transcribeSettings()
	a.dictateSettings()
	kit.Heading(locales.SettingsModels())
	a.listDevices()
	a.offerPanel(func() {
		ui.Show(func() bool { return len(a.devices.Get()) > 1 }, func() {
			ui.Dynamic(func() {
				devices := a.devices.Get()
				keys := []string{""}
				labels := []string{locales.DeviceAuto()}
				for _, d := range devices {
					keys, labels = append(keys, d.Key), append(labels, d.Name)
				}
				chosen := ui.NewSignal(labels[max(slices.Index(keys, a.settings.Peek().Device), 0)])
				kit.SettingRow(locales.DeviceLabel(), locales.DeviceDetail(), func() {
					kit.Select(chosen, labels, func() {
						a.setDevice(keys[slices.Index(labels, chosen.Peek())])
					}).Key("device").Label(locales.DeviceLabel())
				})
			})
		})
		dir := ui.NewMemo(func() string { a.settings.Get(); return a.modelsDir() })
		ui.Column().Style(s.Gap(8), s.Padding(12, 16)).Children(func() {
			ui.Row().Style(titleRow).Children(func() {
				ui.Column().Style(rowText).Children(func() {
					ui.Text(locales.ModelsFolder())
					kit.Muted(dir).Style(s.Font("monospace")).Selectable()
				})
				ui.Button(locales.ModelsOpen()).Key("open-models").OnClick(a.openModels)
				ui.Button(locales.ModelsChange()).Key("change-models").OnClick(func() {
					if d := a.h.PickFolder(locales.ModelsPickTitle(), a.modelsDir()); d != "" {
						a.setSettings(func(set *Settings) {
							set.Models = d
							if d == a.o.Models {
								set.Models = ""
							}
						})
						a.refreshModels()
					}
				})
			})
		})
	})
	kit.Heading(locales.SettingsSystem())
	kit.Panel(func() {
		if a.h.SetOpenAtLogin != nil {
			login := ui.NewSignal(a.login.Peek())
			note := locales.LoginDetailTray()
			if runtime.GOOS == "darwin" {
				note = locales.LoginDetailMenuBar()
			}
			kit.SettingRow(locales.LoginLabel(), note, func() {
				ui.Switch(login, "").Key("login").Label(locales.LoginLabel()).OnChange(func() {
					a.setLogin(login.Peek())
					login.Set(a.login.Peek())
				})
			})
		}
		if a.h.SetSendTo != nil {
			on := ui.NewSignal(a.sendTo.Peek())
			kit.SettingRow(locales.SendToLabel(), locales.SendToDetail(locales.AppTitle()), func() {
				ui.Switch(on, "").Key("send-to").Label(locales.SendToLabel()).OnChange(func() {
					a.setSendTo(on.Peek())
					on.Set(a.sendTo.Peek())
				})
			})
		}
	})
	kit.Heading(locales.SettingsAbout())
	kit.Panel(func() {
		if a.o.Version != "" {
			kit.SettingRow(locales.AboutVersion(), "", func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					kit.Figure(ui.Text(a.o.Version).Selectable())
					if a.h.Updates != nil {
						a.h.Updates()
					}
				})
			})
		}
		kit.SettingRow(locales.AboutLicenses(), "", func() {
			ui.Button(locales.AboutShow()).Key("licenses").OnClick(func() { a.h.OpenPath(a.o.Licenses) })
		})
		kit.SettingRow(locales.AboutDiagnostics(), "", func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button(locales.DictateCopy()).Key("copy-diagnostics").OnClick(func() {
					c := ui.Current()
					c.WriteClipboard(a.diagnostics())
					c.Toast(locales.DictateCopied())
				})
				if a.o.Logs != "" {
					ui.Button(locales.AboutLogs()).Key("open-logs").OnClick(func() { a.h.OpenPath(a.o.Logs) })
				}
			})
		})
	})
}

// offerPanel is the models the app downloads, and what more comes after
// them.
func (a *App) offerPanel(more func()) {
	kit.Panel(func() {
		a.offerRows(offers)
		a.tinyRow()
		if more != nil {
			more()
		}
	})
}

// offerRows are offers, each with its download or its deletion.
func (a *App) offerRows(offers []offer) {
	deleting := ui.NewSignal(false)
	target := ui.NewSignal("")
	ui.AlertDialog(deleting, func() string { return locales.ModelDeleteTitle(target.Get()) }, locales.ModelDeleteMessage(),
		ui.AlertButton{Label: locales.ActionCancel()},
		ui.AlertButton{Label: locales.ModelDelete(), Destructive: true, OnClick: func() {
			i := slices.IndexFunc(offers, func(o offer) bool { return o.Label == target.Peek() })
			switch {
			case i < 0:
			case strings.HasPrefix(offers[i].Name, tinyDir+"/"):
				a.deletePack(offers[i].Name)
			default:
				a.deleteModel(offers[i].Name)
			}
		}})
	for _, o := range offers {
		a.offerRow(o, func() {
			target.Set(o.Label)
			deleting.Set(true)
		})
	}
}

// offerRow is a model the app downloads: what it is, and the download or
// its deletion.
func (a *App) offerRow(o offer, askDelete func()) {
	f := a.fetches[o.Name]
	have := func() bool { return o.in(a.models.Get()) }
	ui.Column().Style(s.Gap(8), s.Padding(12, 16), kit.RowMotion).Children(func() {
		ui.Row().Style(titleRow).Children(func() {
			ui.Column().Style(rowText).Children(func() {
				ui.Text(o.Label)
				kit.Muted(func() string {
					if f.active.Get() {
						return locales.ModelDownloading(f.progress.Get())
					}
					if o.Note == nil {
						return kit.Size(o.size())
					}
					return kit.Size(o.size()) + " · " + o.Note()
				})
				ui.Show(func() bool { return f.err.Get() != "" }, func() {
					ui.Text(func() string { return locales.ModelFailed(f.err.Get()) }).Style(s.FontSize(12), danger).Selectable()
				})
			})
			ui.Dynamic(func() {
				switch {
				case f.active.Get():
					ui.Button(locales.ActionCancelDownload()).Key("cancel-download").OnClick(func() { a.cancelDownload(o) })
				case have():
					ui.Button(locales.ModelDelete()).Key("delete").Disabled(a.busy).OnClick(askDelete)
				default:
					ui.Button(locales.ModelDownload()).Key("download").OnClick(func() { a.download(o) })
				}
			})
		})
		ui.Show(f.active.Get, func() {
			ui.ProgressBar(f.progress).Label(o.Label)
		})
	})
}
