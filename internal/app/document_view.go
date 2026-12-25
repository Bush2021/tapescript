package app

import (
	"log"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/media"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

var (
	pauseIcon = kit.Icon(`<rect x="14" y="4" width="4" height="16" rx="1"/><rect x="6" y="4" width="4" height="16" rx="1"/>`)
	editIcon  = kit.Icon(`<path d="M21.17 6.81a2.82 2.82 0 0 0-3.99-3.99L3.84 16.17a2 2 0 0 0-.5.83l-1.32 4.35a.5.5 0 0 0 .62.62l4.35-1.32a2 2 0 0 0 .83-.5z"/>`)
	findIcon  = kit.Icon(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
	tapeIcon  = kit.Icon(`<circle cx="6" cy="12" r="4"/><circle cx="18" cy="12" r="4"/><path d="M6 16h12"/>`)
)

const lineHeight = 1.5

var lineText = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.LineHeight(lineHeight))

// follow is how often the page looks where the player is.
const follow = 100 * time.Millisecond

// speeds are what the player offers.
var speeds = []float64{1, 1.25, 1.5, 2}

// line is a line of a document in its list.
type line struct {
	i int
	transcript.Cue
	// fixed is set while the document is transcribed, when its lines are
	// not to be corrected.
	fixed bool
}

// match is where a line has the words looked for: the line, and which of
// its matches it is.
type match struct{ line, nth int }

var noMatch = match{-1, -1}

// matches are where lines have q, whatever its case.
func matches(lines []transcript.Cue, q string) []match {
	find := finder(q)
	if find == nil {
		return nil
	}
	var out []match
	for i, l := range lines {
		for n := range find.FindAllStringIndex(l.Text, -1) {
			out = append(out, match{i, n})
		}
	}
	return out
}

// finder finds q whatever its case, nil when it is blank.
func finder(q string) *regexp.Regexp {
	if q = strings.TrimSpace(q); q == "" {
		return nil
	}
	return regexp.MustCompile("(?i)" + regexp.QuoteMeta(q))
}

var (
	mark       = s.Of(s.Background(s.Palette.Warning.Alpha(.3)), s.Radius(2))
	markChosen = s.Of(s.Background(s.Palette.Warning), s.TextColor(s.Palette.AccentText), s.Radius(2))
)

// marked is text with what find finds marked, the match chosen the most.
func marked(text string, find *regexp.Regexp, chosen int) []ui.Span {
	if find == nil {
		return []ui.Span{{Text: text}}
	}
	var out []ui.Span
	at := 0
	for n, m := range find.FindAllStringIndex(text, -1) {
		look := mark
		if n == chosen {
			look = markChosen
		}
		out = append(out, ui.Span{Text: text[at:m[0]]}, ui.Span{Text: text[m[0]:m[1]], Style: look})
		at = m[1]
	}
	return append(out, ui.Span{Text: text[at:]})
}

// documentPage shows what a document says beside its sound: a click on a
// line plays it from there, a double click corrects it.
func (a *App) documentPage(d *document) {
	c := ui.Current()
	pl := newPlayer("", d.length)
	if a.hasSound(d) {
		pl.path = a.sound(d)
	} else if a.sound(d) != "" && d.source != "" {
		pl.err = ui.NewSignal(locales.PlayMissing(filepath.Dir(d.source)))
	}
	busy := d.active
	empty := func() bool { return len(d.lines.Get()) == 0 }
	chosen := ui.NewSignal(-1)
	// editing is the line being corrected, or -1.
	editing := ui.NewSignal(-1)
	var list *ui.ListElement[line, int]
	// The page opens at the words the library was searched for.
	query := ui.NewSignal(strings.TrimSpace(a.query.Peek()))
	finding := ui.NewSignal(len(matches(d.lines.Peek(), query.Peek())) > 0)
	looked := ui.NewMemo(func() string {
		if !finding.Get() {
			return ""
		}
		return query.Get()
	})
	found := ui.NewMemoFunc(func() []match { return matches(d.lines.Get(), looked.Get()) }, slices.Equal)
	current := ui.NewSignal(0)
	hit := ui.NewMemo(func() match {
		if f, i := found.Get(), current.Get(); i < len(f) {
			return f[i]
		}
		return noMatch
	})
	// at is the match the list went to.
	at := noMatch
	// keepHit runs fn, which changes a line, and stays at the match there
	// was, or the next one where it is gone.
	keepHit := func(fn func()) {
		was := hit.Peek()
		fn()
		f := found.Peek()
		if was == noMatch || len(f) == 0 {
			return
		}
		i := slices.IndexFunc(f, func(m match) bool { return m.line > was.line || m.line == was.line && m.nth >= was.nth })
		if i < 0 {
			i = len(f) - 1
		}
		at = f[i]
		current.Set(i)
	}
	// find opens the bar, or goes back to its field.
	find := func() {
		if finding.Peek() {
			finding.Set(false)
			c.Post(func() { finding.Set(true) })
			return
		}
		finding.Set(true)
	}
	correct := func(l line) {
		if l.fixed {
			return
		}
		pl.pause()
		chosen.Set(l.i)
		editing.Set(l.i)
	}

	ui.Column().Style(s.Grow(1), s.MinHeight(0), kit.TopPadding(kit.PageSide, 0, kit.PageSide), s.Gap(12)).Children(func() {
		ui.Row().Style(titleRow).Children(func() {
			kit.PageTitle(d.title, &kit.Back{Parent: locales.PageLibrary(), Label: locales.ActionBack(), Go: a.showLibrary}).Style(s.Grow(1))
			tip := locales.ActionFind(ui.ShortcutText(ui.Cmd, ui.KeyF))
			kit.IconButton("find", findIcon, tip, tip).OnClick(find)
			ui.Button(locales.DocumentCopy()).Key("copy").Disabled(empty).OnClick(func() { a.copyDocument(d) })
			ui.PrimaryButton(locales.DocumentExport()).Key("export").Disabled(func() bool { return busy() || empty() }).
				Menu(func(m *ui.Menu) { a.exportItems(m, d) })
			kit.IconButton("more", moreIcon, locales.DictateMore(), locales.DictateMore()).Menu(func(m *ui.Menu) { a.documentMenu(m, d) })
		})
		ui.DynamicOn(d.job.Get, func(j *job) {
			if j == nil {
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return a.statusText(j) }).Style(s.FontSize(12), s.Grow(1), s.Dynamic(func() s.Attr {
					if j.status.Get() == failed {
						return danger
					}
					return s.TextColor(s.Palette.TextMuted)
				})).Selectable()
				ui.Show(j.active, func() {
					ui.Button(locales.ActionCancel()).Key("cancel").OnClick(func() { a.cancel(j) })
				}, func() {
					ui.Button(locales.ActionRetry()).Key("retry").OnClick(func() { a.retry(j) })
					kit.IconButton("dismiss", cancelIcon, locales.ActionDismiss(), "").OnClick(func() { a.askDismiss(j) })
				})
			})
		})
		pl.bar()
		ui.Show(finding, func() {
			ui.Column().Style(kit.Surface, s.Overflow(s.Clip)).Children(func() {
				ui.FindBar(finding, query, func() int { return len(found.Get()) }, current)
			})
			// Wherever the focus is, Escape closes the bar before the page.
			ui.Shortcut(0, ui.KeyEscape, func() { finding.Set(false) })
		})
		ui.Show(func() bool { return empty() && !busy() }, func() {
			kit.Empty(filesIcon, locales.DictateHeardNothing(), "", nil)
		})
		list = ui.List(func() []line {
			cs := d.lines.Get()
			fixed := busy() || !d.whole
			out := make([]line, len(cs))
			for i, l := range cs {
				out[i] = line{i, l, fixed}
			}
			return out
		}, func(l line) int { return l.i }, func(l line, _ ui.ListRow) {
			over := ui.NewSignal(false)
			ui.Row().Style(s.Gap(14), s.Padding(2, 10), s.Align(s.Start)).OnHover(over.Set).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind != ui.PointerPress || ev.Button != 0 {
					return
				}
				list.Focus()
				if ev.Clicks == 2 {
					correct(l)
					return
				}
				chosen.Set(l.i)
				pl.playFrom(l.Start)
			}).Children(func() {
				kit.Figure(kit.Muted(clock(l.Start.Truncate(time.Second)))).Style(s.Width(52), s.Shrink(0), s.LineHeight(lineHeight), s.Margin(1, 0, 0))
				ui.DynamicOn(func() bool { return editing.Get() == l.i }, func(on bool) {
					if !on {
						ui.Spans(func() []ui.Span {
							nth := -1
							if h := hit.Get(); h.line == l.i {
								nth = h.nth
							}
							return marked(l.Text, finder(looked.Get()), nth)
						}).Style(lineText)
						return
					}
					a.lineEditor(l, func(text string, keys bool) {
						editing.Set(-1)
						if keys {
							list.Focus()
						}
						keepHit(func() {
							if err := a.edit(d, l.i, text); err != nil {
								c.Toast(locales.ErrorKeep(explain(err)))
							}
						})
					})
				})
				if !l.fixed {
					kit.IconButton("edit", editIcon, locales.LineEdit(), locales.LineEdit()).OnClick(func() { correct(l) }).
						// Its height is not to spread the lines.
						Style(s.Margin(-6, 0), s.When(func() bool { return editing.Get() == l.i || chosen.Get() != l.i && !over.Get() }, s.Opacity(0)))
				}
			})
		}).Select(chosen).RowLabel(func(l line) string { return l.Text }).Label(d.title).
			OnActivate(correct).
			// The accent would hide the time, and the text being corrected.
			SelectionColor(s.Palette.Accent.Alpha(.12)).
			Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 0, kit.PageSide))
	})
	// The line chosen shows where the keys go.
	list.FocusRing(false)
	pl.moved = func(at time.Duration) {
		if i := lineAt(d.lines.Peek(), at); i >= 0 && i != chosen.Peek() {
			chosen.Set(i)
			list.ScrollTo(i, 0)
		}
	}
	ui.Watch(looked.Get, func(string, string) { current.Set(0) })
	ui.Watch(hit.Get, func(h, _ match) {
		if h == at {
			return
		}
		at = h
		// Once the list has its rows.
		c.Post(func() {
			if h == at && h != noMatch {
				chosen.Set(h.line)
				list.ScrollTo(h.line, s.Center)
			}
		})
	})
	ui.Watch(finding.Get, func(now, before bool) {
		if before && !now {
			list.Focus()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, find)
	undo := func(redo bool) {
		if editing.Peek() >= 0 || ui.Untrack(busy) {
			return
		}
		keepHit(func() {
			i, err := a.undo(d, redo)
			if err != nil {
				c.Toast(locales.ErrorKeep(explain(err)))
			}
			if i >= 0 {
				chosen.Set(i)
				list.ScrollTo(i, 0)
			}
		})
	}
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() { undo(false) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { undo(true) })
	if runtime.GOOS != "darwin" {
		ui.Shortcut(ui.Cmd, ui.KeyY, func() { undo(true) })
	}
	a.dialogs()
}

// lineEditor corrects the text of l in its place: Enter or a click
// elsewhere ends it, and Escape leaves the text as it was. keys tells done
// that a key ended it.
func (a *App) lineEditor(l line, done func(text string, keys bool)) {
	text := ui.NewSignal(l.Text)
	c := ui.Current()
	over := false
	end := func(text string, keys bool) {
		if !over {
			over = true
			done(text, keys)
		}
	}
	area := ui.TextArea(text).Lines(1, 12).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			end(text.Peek(), true)
		case ui.KeyEscape:
			end(l.Text, true)
		default:
			return false
		}
		return true
	})
	area.Label(locales.LineEdit()).Style(lineText, s.MinHeight(0), s.Padding(0, 4), s.Margin(0, -4)).AutoFocus().OnFocus(func(on bool) {
		if !on {
			end(text.Peek(), false)
		}
	})
	// The page can close around it.
	ui.OnCleanup(func() {
		if last := text.Peek(); !over {
			c.Post(func() { end(last, false) })
		}
	})
}

// lineAt is the last line that starts by at, or -1.
func lineAt(cs []transcript.Cue, at time.Duration) int {
	return sort.Search(len(cs), func(i int) bool { return cs[i].Start > at }) - 1
}

// player plays the sound of a document or a dictation while its view
// shows.
type player struct {
	c *ui.Context
	// path is the sound, "" when there is none; p plays it once the user
	// asks.
	path string
	p    *audio.Player
	// length is how long the sound is, 0 until it is known.
	length  *ui.Signal[time.Duration]
	playing *ui.Signal[bool]
	// at is where it is, in seconds.
	at    *ui.Signal[float64]
	speed *ui.Signal[int]
	// ended is set once it has played to its end.
	ended bool
	err   *ui.Signal[string]
	// moved is told where it is as it plays.
	moved func(at time.Duration)
	stop  func()
}

func newPlayer(path string, length *ui.Signal[time.Duration]) *player {
	pl := &player{c: ui.Current(), path: path, length: length, playing: ui.NewSignal(false), at: ui.NewSignal(0.0), speed: ui.NewSignal(0), err: ui.NewSignal("")}
	ui.OnCleanup(pl.close)
	return pl
}

// button plays and pauses.
func (pl *player) button() {
	ui.DynamicOn(pl.playing.Get, func(on bool) {
		icon, label := playIcon, locales.PlayStart()
		if on {
			icon, label = pauseIcon, locales.PlayPause()
		}
		kit.IconButton("play", icon, label, label).OnClick(pl.toggle)
	})
}

// bar is the player's row: play and pause, where it is, and its speed.
func (pl *player) bar() {
	ui.Show(func() bool { return pl.err.Get() != "" }, func() {
		kit.Muted(pl.err).Selectable()
	})
	if pl.path == "" {
		return
	}
	ui.Shortcut(0, ui.KeySpace, pl.toggle)
	ui.Row().Style(kit.Surface, s.Padding(8, 16, 8, 10), s.Gap(12), s.Align(s.Center)).Children(func() {
		pl.button()
		kit.Figure(kit.Muted(func() string { return clock(seconds(pl.at.Get())) }))
		ui.DynamicOn(pl.length.Get, func(length time.Duration) {
			ui.Slider(pl.at, 0, max(length.Seconds(), 1)).Label(locales.PlayPosition()).Style(s.Grow(1)).OnChange(func() {
				if pl.open() {
					pl.ended = false
					pl.p.Seek(seconds(pl.at.Peek()))
				}
			})
			kit.Figure(kit.Muted(clock(length)))
		})
		ui.Button(func() string { return speedLabel(speeds[pl.speed.Get()]) }).Key("speed").Label(locales.PlaySpeed()).
			OnClick(func() {
				pl.speed.Set((pl.speed.Peek() + 1) % len(speeds))
				if pl.p != nil {
					pl.p.SetSpeed(speeds[pl.speed.Peek()])
				}
			}).Style(s.MinWidth(56))
	})
}

func speedLabel(x float64) string {
	return strconv.FormatFloat(x, 'f', -1, 64) + "×"
}

func seconds(x float64) time.Duration { return time.Duration(x * float64(time.Second)) }

// open opens the sound, and says whether it can play.
func (pl *player) open() bool {
	if pl.p != nil {
		return true
	}
	p, err := media.Player(pl.path)
	if err != nil {
		log.Printf("playing: %v", err)
		pl.err.Set(errorText(err))
		return false
	}
	pl.p = p.SetPreservesPitch(true).SetSpeed(speeds[pl.speed.Peek()])
	// Where the file did not tell, the length was where the last line ends.
	if n := p.Duration(); n > pl.length.Peek()+time.Second {
		pl.length.Set(n)
	}
	return true
}

func (pl *player) toggle() {
	if pl.playing.Peek() {
		pl.pause()
		return
	}
	at := seconds(pl.at.Peek())
	if pl.ended {
		at = 0
	}
	pl.playFrom(at)
}

func (pl *player) playFrom(at time.Duration) {
	if pl.path == "" || !pl.open() {
		return
	}
	pl.ended = false
	pl.p.Seek(at)
	pl.at.Set(at.Seconds())
	pl.p.Play()
	pl.playing.Set(true)
	if pl.stop == nil {
		pl.tick()
	}
}

// tick follows the player until it pauses or ends.
func (pl *player) tick() {
	pl.stop = pl.c.After(follow, func() {
		pl.stop = nil
		if !pl.playing.Peek() {
			return
		}
		at := pl.p.Position()
		pl.at.Set(at.Seconds())
		if pl.moved != nil {
			pl.moved(at)
		}
		if !pl.p.Playing() {
			pl.playing.Set(false)
			pl.ended = true
			if err := pl.p.Err(); err != nil {
				log.Printf("playing: %v", err)
				pl.err.Set(errorText(err))
			}
			return
		}
		pl.tick()
	})
}

func (pl *player) pause() {
	if pl.p != nil {
		pl.p.Pause()
	}
	pl.playing.Set(false)
}

func (pl *player) close() {
	if pl.stop != nil {
		pl.stop()
	}
	if pl.p != nil {
		pl.p.Close()
	}
}

func (a *App) copyDocument(d *document) {
	c := ui.Current()
	c.WriteClipboard(transcript.Text(d.lines.Peek()))
	c.Toast(locales.DictateCopied())
}

// exportItems offer the formats of a document.
func (a *App) exportItems(m *ui.Menu, d *document) {
	for _, f := range transcript.Formats {
		if f == transcript.TXT || f == transcript.JSON {
			m.Separator()
		}
		m.Item(formatLabel(f)).OnClick(func() { a.export(d, f, false) })
		if f == transcript.VTT {
			m.Item(locales.ExportShort()).OnClick(func() { a.export(d, transcript.SRT, true) })
		}
	}
}

func formatLabel(f transcript.Format) string {
	switch f {
	case transcript.SRT:
		return locales.FormatSRT()
	case transcript.VTT:
		return locales.FormatVTT()
	case transcript.TXT:
		return locales.FormatTXT()
	case transcript.DOCX:
		return locales.FormatDOCX()
	case transcript.HTML:
		return locales.FormatHTML()
	}
	return strings.ToUpper(string(f))
}

// export writes d as a file of format f where the user chooses, its
// subtitles in short lines if short.
func (a *App) export(d *document, f transcript.Format, short bool) {
	name := d.fileName() + "." + string(f)
	if d.source != "" {
		name = filepath.Join(filepath.Dir(d.source), name)
	}
	to := a.h.SaveFile(locales.ExportTitle(), name, formatLabel(f), []string{string(f)})
	if to == "" {
		return
	}
	c := ui.Current()
	cs, title := d.lines.Peek(), d.heading()
	go func() {
		if short {
			cs = transcript.Shorten(cs)
		}
		err := transcript.Save(to, title, cs, f)
		c.Post(func() {
			if err != nil {
				log.Printf("export: %v", err)
				c.Toast(locales.ExportFailed(explain(err)))
				return
			}
			c.ToastAction(locales.ExportDone(filepath.Base(to)), locales.ActionShow(), func() { a.h.ShowItem(to) })
		})
	}()
}
