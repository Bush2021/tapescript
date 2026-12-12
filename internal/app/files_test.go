package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
	if jobs := b2.jobs.Peek(); len(jobs) != 1 || jobs[0].path != media {
		t.Fatalf("resumed %v", jobs)
	}
	b2.cancel(b2.jobs.Peek()[0])
	if _, err := os.Stat(queue); !os.IsNotExist(err) {
		t.Errorf("queue file left with nothing waiting: %v", err)
	}
}

// Two files that differ only in their extension would write the same
// transcript: the second is refused while the first waits.
func TestSameNameRefused(t *testing.T) {
	dir := t.TempDir()
	mp4, wav := filepath.Join(dir, "lesson.mp4"), filepath.Join(dir, "lesson.wav")
	os.WriteFile(mp4, []byte("x"), 0o644)
	os.WriteFile(wav, []byte("x"), 0o644)
	a := New(Host{Post: func(fn func()) {}}, Options{Models: t.TempDir(), Settings: returning(t)})
	defer a.Close()
	a.add([]string{mp4, wav})
	jobs := a.jobs.Peek()
	if len(jobs) != 2 || jobs[0].status.Peek() != queued || jobs[1].status.Peek() != failed || jobs[1].err.Peek() != locales.ErrorSameName("lesson.mp4") {
		t.Fatalf("jobs %v %v %q", jobs[0].status.Peek(), jobs[1].status.Peek(), jobs[1].err.Peek())
	}
	a.retry(jobs[1])
	if jobs[1].status.Peek() != failed {
		t.Fatal("retried while the other waits")
	}
	a.cancel(jobs[0])
	a.retry(jobs[1])
	if jobs[1].status.Peek() != queued {
		t.Fatalf("status %v after the other was canceled", jobs[1].status.Peek())
	}
}

func TestNotifiesWhenDone(t *testing.T) {
	var title, body string
	a := New(Host{Post: func(fn func()) {}, Notify: func(_, t, b string) { title, body = t, b }},
		Options{Models: t.TempDir(), Settings: returning(t)})
	finish := func(err error) {
		j := newJob(a.nextID+1, "a.mp3")
		a.nextID++
		j.status.Set(running)
		a.jobs.Set(append(a.jobs.Peek(), j))
		a.finish(j, context.Background(), err, transcript.Options{Formats: []transcript.Format{transcript.TXT}})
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
