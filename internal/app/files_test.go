package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"tapescript/internal/transcript"
	"tapescript/locales"
)

func TestQueueKeptAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	queue := filepath.Join(dir, "queue.json")
	media := filepath.Join(dir, "a.mp3")
	os.WriteFile(media, []byte("x"), 0o644)
	a := New(Host{Post: func(fn func()) {}}, Options{Models: t.TempDir(), Settings: returning(t), Queue: queue})
	a.add([]string{media})
	// With no model the file waits.
	if got := a.jobs.Peek()[0].status.Peek(); got != queued {
		t.Fatalf("status %d", got)
	}
	var paths []string
	b, _ := os.ReadFile(queue)
	if json.Unmarshal(b, &paths); len(paths) != 1 || paths[0] != media {
		t.Fatalf("queue file %s", b)
	}
	a.Close()

	b2 := New(Host{Post: func(fn func()) {}}, Options{Models: t.TempDir(), Settings: returning(t), Queue: queue})
	b2.Resume()
	if jobs := b2.jobs.Peek(); len(jobs) != 1 || jobs[0].doc.source != media {
		t.Fatalf("resumed %v", jobs)
	}
	b2.cancel(b2.jobs.Peek()[0])
	if _, err := os.Stat(queue); !os.IsNotExist(err) {
		t.Errorf("queue file left with nothing waiting: %v", err)
	}
}

// With AutoSave, subtitles are written in the other formats chosen with no
// model, and a file of the same name goes to the trash.
func TestAutoSave(t *testing.T) {
	dir := t.TempDir()
	srt := filepath.Join(dir, "talk.srt")
	const body = "1\n00:00:00,000 --> 00:00:02,000\nOne.\n\n"
	os.WriteFile(srt, []byte(body), 0o644)
	txt := filepath.Join(dir, "talk.txt")
	os.WriteFile(txt, []byte("old"), 0o644)
	posted := make(chan func(), 16)
	var trashed []string
	a := New(Host{Post: func(fn func()) { posted <- fn }, Trash: func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}}, Options{Models: t.TempDir(), Settings: returning(t), Library: t.TempDir()})
	defer a.Close()
	run := func(what string, ok func() bool) {
		t.Helper()
		late := time.After(5 * time.Second)
		for !ok() {
			select {
			case fn := <-posted:
				fn()
			case <-time.After(10 * time.Millisecond):
			case <-late:
				t.Fatalf("no %s", what)
			}
		}
	}
	a.add([]string{srt})
	d := a.docs.Peek()[0]
	run("transcript", func() bool { return d.job.Peek() == nil })
	time.Sleep(50 * time.Millisecond)
	if b, _ := os.ReadFile(txt); string(b) != "old" {
		t.Fatalf("wrote %q unasked", b)
	}

	a.setSettings(func(set *Settings) { set.AutoSave = true })
	a.transcribeAgain(d)
	run("files", func() bool { b, _ := os.ReadFile(txt); return string(b) == "One.\n" })
	if b, _ := os.ReadFile(srt); string(b) != body {
		t.Errorf("the source changed: %q", b)
	}
	if !slices.Equal(trashed, []string{txt}) {
		t.Errorf("trashed %v", trashed)
	}
}

// Two files that differ only in their extension each keep their
// transcript, and closing waits until it is written.
func TestAutoSaveSameName(t *testing.T) {
	dir := t.TempDir()
	a := New(Host{Post: func(func()) {}}, Options{Models: t.TempDir(), Settings: returning(t)})
	a.setSettings(func(set *Settings) { set.AutoSave, set.Formats = true, []transcript.Format{transcript.TXT} })
	for _, name := range []string{"lesson.mp4", "lesson.wav", "lesson.mp4"} {
		d := newDocument(name, filepath.Join(dir, name), time.Now())
		d.lines.Set([]transcript.Cue{{End: time.Second, Text: name}})
		a.autoSave(d)
	}
	a.Close()
	for file, want := range map[string]string{"lesson.txt": "lesson.mp4\n", "lesson.wav.txt": "lesson.wav\n"} {
		if b, err := os.ReadFile(filepath.Join(dir, file)); string(b) != want {
			t.Errorf("%s: %q, %v", file, b, err)
		}
	}
}

func TestNotifiesWhenDone(t *testing.T) {
	var title, body string
	a := New(Host{Post: func(fn func()) {}, Notify: func(_, t, b string) { title, body = t, b }},
		Options{Models: t.TempDir(), Settings: returning(t)})
	finish := func(err error) {
		j := a.queue(newDocument(a.newID(time.Now()), "a.mp3", time.Now()))
		j.status.Set(running)
		a.finish(j, context.Background(), []transcript.Cue{{End: time.Second, Text: "Hi."}}, err)
	}
	a.front = true
	finish(nil)
	if title != "" {
		t.Fatal("notified with the window in front")
	}
	a.front = false
	finish(nil)
	if title != locales.NotifyTitle() || body != locales.NotifyDone(1) {
		t.Fatalf("%q: %q", title, body)
	}
	finish(os.ErrNotExist)
	if body != locales.NotifyFailed(0, 1) {
		t.Fatalf("%q", body)
	}
}
