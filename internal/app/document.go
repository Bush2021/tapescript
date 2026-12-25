package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/internal/media"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

// document is a transcript in the library, or a file on its way there. Its
// signals change on the main thread.
type document struct {
	// id names its file in the library folder, and for a recording its
	// sound too.
	id string
	// source is the file transcribed, "" for a recording made here, whose
	// sound is in the library folder.
	source string
	at     time.Time
	// name is what the user calls it, "" for its file's name or when it
	// was recorded.
	name   *ui.Signal[string]
	length *ui.Signal[time.Duration]
	lines  *ui.Signal[[]transcript.Cue]
	// job is the file's place in the queue, nil once it is transcribed.
	job *ui.Signal[*job]
	// kept is set once the transcript is in the library folder.
	kept bool
	// whole is set once lines are all that was heard, not only what a
	// transcription has heard so far.
	whole bool
	// edited is set once the user changed a line.
	edited bool
	// past are the corrections to undo, the last one last, and next those
	// undone.
	past, next []correction
	// problem is why the files beside the source were not written.
	problem *ui.Signal[string]
}

// correction is the text a line had before it was changed.
type correction struct {
	line int
	text string
}

func newDocument(id, source string, at time.Time) *document {
	return &document{
		id:      id,
		source:  source,
		at:      at,
		name:    ui.NewSignal(""),
		length:  ui.NewSignal(time.Duration(0)),
		lines:   ui.NewSignalFunc[[]transcript.Cue](nil, slices.Equal),
		job:     ui.NewSignal[*job](nil),
		problem: ui.NewSignal(""),
	}
}

// title is what the library calls d.
func (d *document) title() string {
	if n := d.name.Get(); n != "" {
		return n
	}
	return d.ownTitle()
}

// ownTitle is the title of d until the user names it: its file's name, or
// when it was recorded.
func (d *document) ownTitle() string {
	if d.source == "" {
		return locales.RecordingTitle(d.at.Local().Format("2006-01-02 15:04"))
	}
	return filepath.Base(d.source)
}

// fileName is the name to offer for a file made of d, without extension.
func (d *document) fileName() string {
	if n := cleanName(d.name.Peek(), filepath.Ext(d.source)); n != "" {
		return n
	}
	if d.source == "" {
		return "Tapescript " + d.at.Local().Format("2006-01-02 15-04")
	}
	return strings.TrimSuffix(filepath.Base(d.source), filepath.Ext(d.source))
}

// heading is the title inside a file made of d.
func (d *document) heading() string {
	if n := strings.TrimSuffix(d.name.Peek(), filepath.Ext(d.source)); n != "" {
		return n
	}
	return d.fileName()
}

// cleanName is name as a file can be called on every system, without the
// extension ext.
func cleanName(name, ext string) string {
	name = strings.TrimSuffix(name, ext)
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, name)
	return strings.Trim(name, " .")
}

// saved is a document as its file in the library folder keeps it. Times
// are in milliseconds.
type saved struct {
	Source string      `json:"source,omitempty"`
	Name   string      `json:"name,omitempty"`
	At     time.Time   `json:"at"`
	Length int64       `json:"length,omitempty"`
	Edited bool        `json:"edited,omitempty"`
	Lines  []savedLine `json:"lines"`
}

type savedLine struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Text  string `json:"text"`
}

func (a *App) documentPath(d *document) string { return filepath.Join(a.o.Library, d.id+".json") }

// sound is the file that holds what d says, "" for subtitles, which have
// none.
func (a *App) sound(d *document) string {
	switch {
	case d.source == "":
		return filepath.Join(a.o.Library, d.id+".wav")
	case transcript.IsSubtitles(d.source):
		return ""
	}
	return d.source
}

// keep writes d into the library folder.
func (a *App) keep(d *document) error {
	if a.o.Library == "" {
		d.kept = true
		return nil
	}
	k := saved{Source: d.source, Name: d.name.Peek(), At: d.at, Length: d.length.Peek().Milliseconds(), Edited: d.edited, Lines: []savedLine{}}
	for _, l := range d.lines.Peek() {
		k.Lines = append(k.Lines, savedLine{l.Start.Milliseconds(), l.End.Milliseconds(), l.Text})
	}
	b, err := json.Marshal(k)
	if err == nil {
		err = writeFile(a.documentPath(d), b)
	}
	if err != nil {
		log.Printf("library: %v", err)
		return err
	}
	d.kept = true
	return nil
}

// readLibrary reads the documents in dir, from any goroutine. One that
// does not read is left as it is, its id in unread.
func readLibrary(dir string) (out []*document, unread []string) {
	for _, p := range filesIn(dir, ".json") {
		b, err := os.ReadFile(p)
		var k saved
		if err == nil {
			err = json.Unmarshal(b, &k)
		}
		if err != nil {
			log.Printf("library: %s: %v", filepath.Base(p), err)
			unread = append(unread, strings.TrimSuffix(filepath.Base(p), ".json"))
			continue
		}
		d := newDocument(strings.TrimSuffix(filepath.Base(p), ".json"), k.Source, k.At)
		d.kept, d.whole, d.edited = true, true, k.Edited
		d.name = ui.NewSignal(k.Name)
		d.length = ui.NewSignal(time.Duration(k.Length) * time.Millisecond)
		lines := make([]transcript.Cue, len(k.Lines))
		for i, l := range k.Lines {
			lines[i] = transcript.Cue{Start: time.Duration(l.Start) * time.Millisecond, End: time.Duration(l.End) * time.Millisecond, Text: l.Text}
		}
		d.lines = ui.NewSignalFunc(lines, slices.Equal)
		out = append(out, d)
	}
	return out, unread
}

// loadLibrary lists the documents of the runs before, and queues those of
// recordings, the ones there were at the start, that have none, as a run
// that ended early leaves them. The recording of a document in unread is
// left alone: transcribing it would replace the document.
func (a *App) loadLibrary(found []*document, unread, recordings []string) {
	a.unread.Set(len(unread))
	docs := slices.Clone(a.docs.Peek())
	for _, d := range found {
		if !slices.ContainsFunc(docs, func(x *document) bool { return x.id == d.id }) {
			docs = append(docs, d)
		}
	}
	slices.SortStableFunc(docs, func(x, y *document) int { return y.at.Compare(x.at) })
	a.docs.Set(docs)
	for _, p := range recordings {
		if _, err := os.Stat(dropMark(p)); err == nil {
			continue
		}
		id := strings.TrimSuffix(filepath.Base(p), ".wav")
		if slices.Contains(unread, id) || slices.ContainsFunc(a.docs.Peek(), func(d *document) bool { return d.id == id }) {
			continue
		}
		n, ended, err := mendTake(p)
		if err != nil {
			log.Printf("recording %s: %v", p, err)
			continue
		}
		if n < minSpeech {
			dropTake(p)
			continue
		}
		a.queue(newDocument(id, "", takeTime(p, ended)))
	}
	a.pump()
}

// newID names a document made at t, unlike those there are.
func (a *App) newID(t time.Time) string {
	for ; ; t = t.Add(time.Millisecond) {
		id := t.Format(takeLayout)
		if !slices.ContainsFunc(a.docs.Peek(), func(d *document) bool { return d.id == id }) {
			return id
		}
	}
}

// queue puts d at the end of the queue, and in the library's list if it is
// not there yet. The caller pumps.
func (a *App) queue(d *document) *job {
	a.nextID++
	j := newJob(a.nextID, d)
	d.job.Set(j)
	if !slices.Contains(a.docs.Peek(), d) {
		docs := slices.Clone(a.docs.Peek())
		i := slices.IndexFunc(docs, func(x *document) bool { return x.at.Before(d.at) })
		if i < 0 {
			i = len(docs)
		}
		a.docs.Set(slices.Insert(docs, i, d))
	}
	a.jobs.Set(append(slices.Clone(a.jobs.Peek()), j))
	if d.length.Peek() == 0 {
		go a.probe(d, a.sound(d))
	}
	return j
}

// hear replaces the lines of d with those a transcription heard, which
// leaves no correction to undo.
func (d *document) hear(cs []transcript.Cue) {
	d.lines.Set(cs)
	d.past, d.next = nil, nil
}

// active says d is being transcribed, or waits for it.
func (d *document) active() bool {
	j := d.job.Get()
	return j != nil && j.active()
}

// transcribeAgain queues a document of the library, whose lines stay until
// the new ones are there.
func (a *App) transcribeAgain(d *document) {
	if j := d.job.Peek(); j != nil {
		if ui.Untrack(j.active) {
			return
		}
		a.unqueue(j)
	}
	a.queue(d)
	a.pump()
}

// edit changes the text of line i of d, in one line: a subtitle ends at a
// blank one.
func (a *App) edit(d *document, i int, text string) error {
	lines := d.lines.Peek()
	text = strings.TrimSpace(strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }), " "))
	if i >= len(lines) || text == "" || text == lines[i].Text {
		return nil
	}
	d.past = append(d.past, correction{i, lines[i].Text})
	d.next = nil
	return a.setLine(d, i, text)
}

// undo takes back the last correction of d, or with redo makes the last
// one taken back again. It returns the line changed, -1 for none.
func (a *App) undo(d *document, redo bool) (int, error) {
	from, to := &d.past, &d.next
	if redo {
		from, to = to, from
	}
	n := len(*from) - 1
	if n < 0 || (*from)[n].line >= len(d.lines.Peek()) {
		return -1, nil
	}
	c := (*from)[n]
	*from = (*from)[:n]
	*to = append(*to, correction{c.line, d.lines.Peek()[c.line].Text})
	return c.line, a.setLine(d, c.line, c.text)
}

// rename calls d by name, or by its own title again for "".
func (a *App) rename(d *document, name string) error {
	name = strings.TrimSpace(name)
	if name == d.ownTitle() {
		name = ""
	}
	was := d.name.Peek()
	if name == was {
		return nil
	}
	d.name.Set(name)
	err := a.keep(d)
	if err != nil {
		d.name.Set(was)
	}
	return err
}

// setLine replaces the text of line i of d and saves it.
func (a *App) setLine(d *document, i int, text string) error {
	lines := slices.Clone(d.lines.Peek())
	lines[i].Text = text
	d.lines.Set(lines)
	d.edited = true
	if err := a.keep(d); err != nil {
		return err
	}
	// What a job that could not save it left is saved now.
	if j := d.job.Peek(); j != nil && !ui.Untrack(j.active) {
		a.unqueue(j)
	}
	return nil
}

// deleteDocument takes d out of the library, with its recording if it was
// made here. The file it was made from stays.
func (a *App) deleteDocument(d *document) {
	if j := d.job.Peek(); j != nil {
		a.cancel(j)
		a.unqueue(j)
	}
	if a.opened.Peek() == d {
		a.opened.Set(nil)
	}
	a.docs.Set(slices.DeleteFunc(slices.Clone(a.docs.Peek()), func(x *document) bool { return x == d }))
	if a.o.Library != "" {
		if err := os.Remove(a.documentPath(d)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("library: %v", err)
		}
		if d.source == "" {
			dropTake(a.sound(d))
		}
	}
	a.saveQueue()
}

// hasSound says whether what d says can be played.
func (a *App) hasSound(d *document) bool {
	p := a.sound(d)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// probe reads how long the sound at path is.
func (a *App) probe(d *document, path string) {
	if path == "" {
		return
	}
	r, err := media.Open(path, engine.SampleRate)
	if err != nil {
		return
	}
	n := r.Duration()
	r.Close()
	a.h.Post(func() { d.length.Set(n) })
}
