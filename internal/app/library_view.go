package app

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/locales"
)

// startHeight is the height of what starts a transcript, which the
// recorder takes the place of.
const startHeight = 72

// shownMore is how many entries the list shows, and how many more each
// time the user asks.
const shownMore = 100

var (
	rowIcon = s.Of(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
	rowBody = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start))
	starter = s.Of(kit.Surface, s.Grow(1), s.Basis(0), s.MinHeight(startHeight), s.Padding(16, 18), s.Gap(14), s.Align(s.Center), s.Justify(s.Start),
		s.Hover(s.Background(s.Palette.SurfaceHover)), kit.Tint)
)

// entry is a row of the library's list: a document or a dictation.
type entry struct {
	doc  *document
	said spoken
}

func (e entry) at() time.Time {
	if e.doc != nil {
		return e.doc.at
	}
	return e.said.At
}

// day names the day of t beside now.
func day(t, now time.Time) string {
	t = t.In(now.Location())
	date := t.Format(time.DateOnly)
	switch date {
	case now.Format(time.DateOnly):
		return locales.DayToday()
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return locales.DayYesterday()
	}
	return date
}

// entries are the documents and dictations that hold query, newest first.
func (a *App) entries(query string) []entry {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []entry
	for _, d := range a.docs.Get() {
		if q == "" || strings.Contains(strings.ToLower(d.title()), q) || d.find(q) >= 0 {
			out = append(out, entry{doc: d})
		}
	}
	for _, r := range a.dict.results.Get() {
		if q == "" || strings.Contains(strings.ToLower(r.Text), q) {
			out = append(out, entry{said: r})
		}
	}
	slices.SortStableFunc(out, func(x, y entry) int { return y.at().Compare(x.at()) })
	return out
}

// find is the first line of d that holds q, in lower case, or -1.
func (d *document) find(q string) int {
	if q == "" {
		return -1
	}
	for i, l := range d.lines.Get() {
		if strings.Contains(strings.ToLower(l.Text), q) {
			return i
		}
	}
	return -1
}

func (a *App) libraryPage() {
	over := ui.NewSignal(false)
	query := a.query
	limit := ui.NewSignal(shownMore)
	all := ui.NewMemoFunc(func() []entry { return a.entries(query.Get()) }, slices.Equal)
	some := func() []entry { e := all.Get(); return e[:min(len(e), limit.Get())] }
	any := func() bool { return len(a.docs.Get()) > 0 || len(a.dict.results.Get()) > 0 }
	noModel := func() bool { return len(a.models.Get()) == 0 }
	ui.Column().Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Of(dropFrame, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		}
		return dropFrame
	})).OnFileDragOver(over.Set).OnFileDrop(a.add).Children(func() {
		kit.Page(func() {
			ui.Row().Style(titleRow).Children(func() {
				kit.Title(locales.PageLibrary()).Style(s.Grow(1))
				ui.Show(a.busy, func() {
					ui.Button(locales.FilesCancelAll()).Key("cancel-all").OnClick(a.cancelAll)
				})
				ui.Show(any, func() {
					search := kit.SearchField(query).Placeholder(locales.HistorySearch())
					search.Key("search").Label(locales.HistorySearch()).Style(s.Width(200))
					ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
				})
			})
			ui.Show(func() bool { return a.dict.phase.Get() == dictIdle }, func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Stretch)).Children(func() {
					start(filesIcon, "add", locales.StartFiles(), locales.StartFilesDetail(), a.pickFiles)
					start(micIcon, "record", locales.StartRecording(), locales.StartRecordingDetail(), a.startRecording)
				})
			}, a.recorder)
			a.recordProblem()
			ui.Show(func() bool { return a.unread.Get() > 0 }, func() {
				ui.Text(func() string { return locales.LibraryUnread(a.unread.Get()) }).Style(s.FontSize(13), danger).Selectable()
			})
			ui.Show(noModel, func() {
				kit.Empty(modelIcon, locales.NoModelsTitle(), locales.NoModelsDetailFirst(), func() {
					a.modelActions(a.wanted, func() { a.page.Set(pageSettings) })
				}).Style(s.Grow(0))
			})
			ui.Show(func() bool { return !any() && !noModel() && a.dict.phase.Get() == dictIdle }, func() {
				kit.Empty(filesIcon, locales.EmptyTitle(), locales.EmptyDetail(), nil)
			})
			ui.Show(func() bool { return any() && len(all.Get()) == 0 }, func() {
				ui.DynamicOn(query.Get, func(q string) {
					kit.Empty(filesIcon, locales.HistoryNoMatch(q), "", func() {
						ui.Button(locales.SearchClear()).Key("clear-search").OnClick(func() { query.Set("") })
					})
				})
			})
			days := ui.NewMemoFunc(func() []string {
				var out []string
				for _, e := range some() {
					if d := day(e.at(), time.Now()); len(out) == 0 || out[len(out)-1] != d {
						out = append(out, d)
					}
				}
				return out
			}, slices.Equal)
			ui.For(days, func(d string) string { return d }, func(d string) {
				kit.Heading(d)
				kit.Panel(func() {
					ui.For(func() []entry {
						return slices.DeleteFunc(slices.Clone(some()), func(e entry) bool { return day(e.at(), time.Now()) != d })
					}, func(e entry) entry { return e }, func(e entry) {
						if e.doc != nil {
							a.documentRow(e.doc)
						} else {
							a.spokenRow(e.said)
						}
					})
				})
			})
			ui.Show(func() bool { return len(all.Get()) > limit.Get() }, func() {
				ui.Button(locales.ShowMore()).Key("more-entries").OnClick(func() { limit.Set(limit.Peek() + shownMore) })
			})
		})
	})
	a.dialogs()
}

// start is one of the two ways to a new transcript.
func start(icon *ui.SVG, key, label, detail string, fn func()) {
	ui.ButtonBase().Key(key).Label(label).OnClick(fn).Style(starter).Children(func() {
		ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
		ui.Column().Style(rowText).Children(func() {
			ui.Text(label).Style(s.FontWeight(600))
			kit.Muted(detail)
		})
	})
}

// documentRow is a document in the list: how far its transcription is, or
// what it says.
func (a *App) documentRow(d *document) {
	icon := filesIcon
	if d.source == "" {
		icon = tapeIcon
	}
	place := func() *job { return d.job.Get() }
	ui.Column().Style(kit.RowMotion).Children(func() {
		ui.Row().Style(rowStyle).Children(func() {
			ui.Icon(icon).Style(rowIcon)
			ui.ButtonBase().Key("open").Label(d.title).Style(rowBody).OnClick(func() { a.openDocument(d) }).Children(func() {
				ui.Text(d.title).Style(s.MaxLines(1))
				ui.Text(func() string { return a.documentNote(d) }).Style(s.FontSize(12), s.MaxLines(1), s.Dynamic(func() s.Attr {
					if j := place(); d.problem.Get() != "" || j != nil && j.status.Get() == failed {
						return danger
					}
					return s.TextColor(s.Palette.TextMuted)
				}))
			})
			ui.Show(func() bool { return d.length.Get() > 0 }, func() {
				kit.Figure(kit.Muted(func() string { return clock(d.length.Get()) }))
			})
			ui.DynamicOn(place, func(j *job) {
				if j == nil {
					kit.IconButton("more", moreIcon, locales.DictateMore(), locales.DictateMore()).Menu(func(m *ui.Menu) { a.documentMenu(m, d) })
					return
				}
				ui.DynamicOn(j.status.Get, func(st status) {
					ui.Row().Style(s.Gap(4)).Children(func() {
						if st == queued || st == running {
							kit.IconButton("cancel", cancelIcon, locales.ActionCancel(), "").OnClick(func() { a.cancel(j) })
							return
						}
						kit.IconButton("retry", retryIcon, locales.ActionRetry(), "").OnClick(func() { a.retry(j) })
						kit.IconButton("remove", removeIcon, locales.ActionRemove(), "").OnClick(func() { a.askDismiss(j) })
					})
				})
			})
		})
		ui.Show(func() bool { j := place(); return j != nil && j.status.Get() == running }, func() {
			ui.ProgressBar(func() float64 {
				if j := place(); j != nil {
					return j.progress.Get()
				}
				return 1
			}).Label(d.title).Style(s.Margin(0, 16, 10, 46))
		})
	})
}

// documentNote is the line under a document's title: its place in the
// queue, what went wrong, or what it says, from the words searched for.
func (a *App) documentNote(d *document) string {
	if j := d.job.Get(); j != nil {
		return a.statusText(j)
	}
	if p := d.problem.Get(); p != "" {
		return p
	}
	lines := d.lines.Get()
	if len(lines) == 0 {
		return locales.DictateHeardNothing()
	}
	from := max(d.find(strings.ToLower(strings.TrimSpace(a.query.Get()))), 0)
	var texts []string
	for _, l := range lines[from:min(len(lines), from+3)] {
		texts = append(texts, l.Text)
	}
	return excerpt(strings.Join(texts, " "), 160)
}

// openDocument shows the page of d, at the words searched for, once there
// is something on it.
func (a *App) openDocument(d *document) {
	if len(d.lines.Peek()) == 0 && !d.kept {
		return
	}
	a.opened.Set(d)
}

// documentMenu is what a document offers beside its page.
func (a *App) documentMenu(m *ui.Menu, d *document) {
	m.Item(locales.DocumentCopy()).Disabled(len(d.lines.Peek()) == 0).OnClick(func() { a.copyDocument(d) })
	m.Submenu(locales.DocumentExport(), func(m *ui.Menu) { a.exportItems(m, d) }).Disabled(len(d.lines.Peek()) == 0)
	if d.source != "" && a.h.ShowItem != nil {
		m.Item(locales.ActionShow()).OnClick(func() { a.h.ShowItem(d.source) })
	}
	if d.source == "" && a.h.SaveFile != nil {
		m.Item(locales.DictateSave()).OnClick(func() { a.saveRecording(a.sound(d), d.at) })
	}
	m.Item(locales.DocumentRename()).Disabled(!d.kept).OnClick(func() { a.naming.Set(d) })
	if a.hasSound(d) {
		again := m.Item(locales.DictateTranscribeAgain()).Disabled(ui.Untrack(d.active)).OnClick(func() { a.askAgain(d) })
		if label := a.modelLabel(); label != "" {
			again.Subtitle(label)
		}
	}
	m.Separator()
	m.Item(locales.ActionDelete()).Danger().OnClick(func() { a.asked.Set(d); a.askingDelete.Set(true) })
}

// askAgain transcribes d again, asking first when that loses what the
// user wrote.
func (a *App) askAgain(d *document) {
	if !d.edited {
		a.transcribeAgain(d)
		return
	}
	a.asked.Set(d)
	a.askingAgain.Set(true)
}

// askDismiss takes a job out of the queue, asking first when a recording
// would go with it.
func (a *App) askDismiss(j *job) {
	if j.doc.kept || j.doc.source != "" {
		a.dismiss(j)
		return
	}
	a.asked.Set(j.doc)
	a.askingDelete.Set(true)
}

// nameDialog asks what to call a document.
func (a *App) nameDialog() {
	c := ui.Current()
	ui.DialogFor(a.naming, func(d *document, _ ui.Element) {
		title := ui.Untrack(d.title)
		name := ui.NewSignal(title)
		save := func() {
			a.naming.Set(nil)
			if err := a.rename(d, name.Peek()); err != nil {
				c.Toast(locales.ErrorKeep(explain(err)))
			}
		}
		ui.Column().Style(s.Width(360), s.Gap(14)).Children(func() {
			ui.Text(locales.RenameTitle()).Style(s.FontWeight(600))
			field := ui.TextInput(name).OnSubmit(save)
			field.Key("name").Label(locales.RenameName()).AutoFocus()
			// The extension of a file's name stays, as in a file manager.
			field.SetTextSelection(0, len([]rune(strings.TrimSuffix(title, filepath.Ext(d.source)))))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.ActionCancel()).OnClick(func() { a.naming.Set(nil) })
				ui.PrimaryButton(locales.ActionSave()).Key("save-name").OnClick(save)
			})
		})
	})
}

// dialogs ask what to call a document, and before one goes or its
// corrections do.
func (a *App) dialogs() {
	a.nameDialog()
	title := func(ask func(string) string) func() string {
		return func() string {
			if d := a.asked.Get(); d != nil {
				return ask(d.title())
			}
			return ""
		}
	}
	ui.AlertDialog(a.askingDelete, title(locales.DocumentDeleteTitle), func() string {
		if d := a.asked.Get(); d != nil && d.source == "" {
			return locales.DocumentDeleteRecording()
		}
		return locales.DocumentDeleteMessage()
	},
		ui.AlertButton{Label: locales.ActionCancel()},
		ui.AlertButton{Label: locales.ActionDelete(), Destructive: true, OnClick: func() { a.deleteDocument(a.asked.Peek()) }})
	ui.AlertDialog(a.askingForget, locales.DictateDeleteTitle(), locales.DictateDeleteMessage(),
		ui.AlertButton{Label: locales.ActionCancel()},
		ui.AlertButton{Label: locales.ActionDelete(), Destructive: true, OnClick: func() { a.forget(a.askedSaid.Peek()) }})
	ui.AlertDialog(a.askingAgain, title(locales.DocumentAgainTitle), locales.DocumentAgainMessage(),
		ui.AlertButton{Label: locales.ActionCancel()},
		ui.AlertButton{Label: locales.DictateTranscribeAgain(), Destructive: true, OnClick: func() { a.transcribeAgain(a.asked.Peek()) }})
}
