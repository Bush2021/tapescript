package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/media"
	"tapescript/internal/sendto"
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
	if !a.settings.Peek().TrayTold {
		// Once, on the first run: closing the window leaves the app
		// running, where the shortcut still works.
		// After the view is made: the toast is a signal.
		c := ui.Current()
		c.Post(func() {
			c.AddToast(ui.Toast{Title: a.stayNote(), Timeout: 10 * time.Second})
			a.setSettings(func(set *Settings) { set.TrayTold = true })
		})
	}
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
	ui.AlertDialog(a.askingDictation, locales.QuitDictationTitle(), locales.QuitDictationMessage(),
		ui.AlertButton{Label: locales.QuitDictationKeep()},
		ui.AlertButton{Label: locales.QuitButton(), Destructive: true, OnClick: a.quit})
	kit.Shell(a.sidebar, func() {
		ui.DynamicOn(a.page.Get, func(page string) {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), kit.PageEnter).Children(func() {
				switch page {
				case pageSettings:
					kit.NarrowPage(a.settingsPage)
				case pageDictate:
					a.dictatePage()
				default:
					a.filesPage()
				}
			})
		})
	})
}

func (a *App) sidebar() {
	kit.SidebarHeader(locales.AppTitle(), "")
	ui.Sidebar(a.page, func() {
		kit.NavItem(a.page, pageFiles, filesIcon, locales.PageFiles(), nil)
		kit.NavItem(a.page, pageDictate, micIcon, locales.PageDictate(), nil)
		kit.NavItem(a.page, pageSettings, settingsIcon, locales.PageSettings(), nil)
	}).Style(s.Grow(1), s.Background(s.Transparent)).Label(locales.AppTitle())
}

func (a *App) filesPage() {
	over := ui.NewSignal(false)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Of(dropFrame, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		}
		return dropFrame
	})).OnFileDragOver(over.Set).OnFileDrop(a.add).Children(func() {
		kit.Page(func() {
			ui.Row().Style(titleRow).Children(func() {
				kit.Title(locales.PageFiles()).Style(s.Grow(1))
				ui.Show(a.busy, func() {
					ui.Button(locales.FilesCancelAll()).Key("cancel-all").OnClick(a.cancelAll)
				})
				ui.PrimaryButton(locales.FilesAdd()).Key("add").OnClick(a.pickFiles)
			})
			ui.Show(func() bool { return len(a.models.Get()) == 0 }, func() {
				// Files dropped before there is a model wait for it.
				ui.Show(func() bool { return len(a.jobs.Get()) == 0 }, func() {
					kit.Empty(dropIcon, locales.EmptyTitle(), locales.NoModelsDetailFirst(), a.modelActions)
				}, func() {
					kit.Empty(modelIcon, locales.NoModelsTitle(), locales.NoModelsDetailDownload(), a.modelActions)
					kit.Panel(a.outputRows)
					a.queue()
				})
			}, func() {
				a.options()
				ui.Show(func() bool { return len(a.jobs.Get()) == 0 }, func() {
					kit.Empty(dropIcon, locales.EmptyTitle(), locales.EmptyDetail(), nil)
				}, a.queue)
			})
		})
	})
}

// modelActions offer the model the app suggests, and show its download,
// or another's started in Settings, where it is.
func (a *App) modelActions() {
	ui.Dynamic(func() {
		o := offers[0]
		for _, x := range offers {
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
				ui.PrimaryButton(locales.ModelDownloadButton(o.Label, kit.Size(o.Download.Size))).Key("download-first").OnClick(func() { a.download(o) })
				ui.Button(locales.ModelsOther()).Key("other-models").OnClick(func() { a.page.Set(pageSettings) })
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
	var exts []string
	for _, e := range media.Extensions {
		exts = append(exts, e[1:])
	}
	exts = append(exts, "srt", "vtt")
	if files := a.h.PickFiles(locales.FilesPickTitle(), locales.FilesMedia(), exts); len(files) > 0 {
		a.add(files)
	}
}

// options are the choices for the files that have not started.
func (a *App) options() {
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
					name := i18n.Autonym(l)
					if name == "" {
						name = l
					}
					codes, labels = append(codes, l), append(labels, name)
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
			lang := a.settings.Get().Language
			return slices.Contains(a.info.Get().Languages, "zh") && (lang == "" || lang == "zh")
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
		a.outputRows()
	})
}

// outputRows choose the files each transcription writes. Files waiting
// for a model show them too: they start once it is downloaded.
func (a *App) outputRows() {
	chosen := a.settings.Peek().formats()
	on := make([]*ui.Signal[bool], len(transcript.Formats))
	for i, f := range transcript.Formats {
		on[i] = ui.NewSignal(slices.Contains(chosen, f))
	}
	subtitles := func() bool { return on[0].Get() || on[1].Get() }
	// Seven boxes take the row's width, so they go under the label.
	ui.Column().Style(s.Padding(12, 16), s.Gap(10), kit.RowMotion).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(locales.OptionOutput())
			kit.Muted(outputDetail())
		})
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

func (a *App) queue() {
	kit.Panel(func() {
		ui.For(a.jobs, func(j *job) int { return j.id }, a.jobRow)
	})
}

func (a *App) jobRow(j *job) {
	name := filepath.Base(j.path)
	ui.Column().Style(kit.RowMotion).Children(func() {
		ui.Row().Style(rowStyle).Children(func() {
			ui.Column().Style(rowText).Children(func() {
				ui.Text(name).Style(s.MaxLines(1))
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Show(func() bool { return j.duration.Get() > 0 }, func() {
						kit.Muted(func() string { return clock(j.duration.Get()) + " ·" })
					})
					ui.Text(func() string { return a.statusText(j) }).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
						if j.status.Get() == failed {
							return danger
						}
						return s.TextColor(s.Palette.TextMuted)
					})).Selectable()
				})
			})
			ui.DynamicOn(j.status.Get, func(st status) {
				ui.Row().Style(s.Gap(4)).Children(func() {
					switch st {
					case queued, running:
						kit.IconButton("cancel", cancelIcon, locales.ActionCancel(), "").OnClick(func() { a.cancel(j) })
					case done:
						kit.IconButton("open", openIcon, locales.ActionOpen(), "").OnClick(func() { a.h.OpenPath(j.outputs[0]) })
						kit.IconButton("show", folderIcon, locales.ActionShow(), "").OnClick(func() { a.h.ShowItem(j.outputs[len(j.outputs)-1]) })
						kit.IconButton("remove", removeIcon, locales.ActionRemove(), "").OnClick(func() { a.remove(j) })
					case failed, canceled:
						kit.IconButton("retry", retryIcon, locales.ActionRetry(), "").OnClick(func() { a.retry(j) })
						kit.IconButton("remove", removeIcon, locales.ActionRemove(), "").OnClick(func() { a.remove(j) })
					}
				})
			})
		})
		ui.Show(func() bool { return j.status.Get() == running }, func() {
			ui.ProgressBar(func() float64 { return j.progress.Get() }).Label(name).Style(s.Margin(0, 16, 10))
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
	case done:
		return locales.StatusDone()
	case failed:
		return locales.StatusFailed(j.err.Get())
	case canceled:
		return locales.StatusCanceled()
	}
	if len(a.models.Get()) == 0 && !transcript.IsSubtitles(j.path) {
		return locales.StatusNoModel()
	}
	return locales.StatusQueued()
}

// outputDetail says where outputs go and where a file they replace goes.
func outputDetail() string {
	if runtime.GOOS == "darwin" {
		return locales.OptionOutputDetailMac()
	}
	return locales.OptionOutputDetail()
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
		if sendto.Supported {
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

// offerPanel is the models the app downloads, each with its download or
// its deletion, and what more comes after them.
func (a *App) offerPanel(more func()) {
	deleting := ui.NewSignal(false)
	target := ui.NewSignal("")
	ui.AlertDialog(deleting, func() string { return locales.ModelDeleteTitle(target.Get()) }, locales.ModelDeleteMessage(),
		ui.AlertButton{Label: locales.ActionCancel()},
		ui.AlertButton{Label: locales.ModelDelete(), Destructive: true, OnClick: func() {
			if i := slices.IndexFunc(offers, func(o offer) bool { return o.Label == target.Peek() }); i >= 0 {
				a.deleteModel(offers[i].Name)
			}
		}})
	kit.Panel(func() {
		for _, o := range offers {
			a.offerRow(o, func() {
				target.Set(o.Label)
				deleting.Set(true)
			})
		}
		if more != nil {
			more()
		}
	})
}

// offerRow is a model the app downloads: what it is, and the download or
// its deletion.
func (a *App) offerRow(o offer, askDelete func()) {
	f := a.fetches[o.Name]
	have := func() bool {
		return slices.ContainsFunc(a.models.Get(), func(m Model) bool { return m.File == o.Name })
	}
	ui.Column().Style(s.Gap(8), s.Padding(12, 16), kit.RowMotion).Children(func() {
		ui.Row().Style(titleRow).Children(func() {
			ui.Column().Style(rowText).Children(func() {
				ui.Text(o.Label)
				kit.Muted(func() string {
					if f.active.Get() {
						return locales.ModelDownloading(f.progress.Get())
					}
					return kit.Size(o.Download.Size) + " · " + o.Note()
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
