package transcript

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"tapescript/internal/engine"
)

// counter hears the numbers of numbered.
type counter struct {
	// longest is the longest sound it was given.
	longest int
	err     error
}

func (c *counter) Transcribe(_ context.Context, x []float32, _ *engine.Language) (engine.Result, error) {
	if c.err != nil {
		return engine.Result{}, c.err
	}
	c.longest = max(c.longest, len(x))
	var words []string
	last := float32(0)
	for _, v := range x {
		if v != 0 && v != last {
			words = append(words, fmt.Sprint(int(v)))
			last = v
		}
	}
	return engine.Result{Text: strings.Join(words, " ")}, nil
}

// numbered is n seconds of sound, each its number after a quiet start.
func numbered(from, n int) []float32 {
	x := make([]float32, n*rate)
	for i := range x {
		if i%rate >= rate/2 {
			x[i] = float32(from + i/rate + 1)
		}
	}
	return x
}

func TestLive(t *testing.T) {
	ctx := context.Background()
	c := &counter{}
	l := &Live{}
	if text, err := l.Pass(ctx, c, ""); text != "" || err != nil {
		t.Fatalf("nothing heard: %q, %v", text, err)
	}
	var want []string
	for i := range 40 {
		l.Hear(numbered(i, 1))
		want = append(want, fmt.Sprint(i+1))
		text, err := l.Pass(ctx, c, "")
		if err != nil {
			t.Fatal(err)
		}
		if text != strings.Join(want, " ") {
			t.Fatalf("after %d s: %q", i+1, text)
		}
	}
	if limit := samples(settleAfter + time.Second); c.longest > limit {
		t.Errorf("a pass over %v", at(int64(c.longest)))
	}
	// The settled text and the rest are the whole.
	settled, n, _ := l.Settled()
	if left := samples(40*time.Second) - n; n == 0 || left < samples(unsettled) {
		t.Fatalf("settled %d samples, left %d", n, left)
	}
	rest, err := Speech(ctx, c, numbered(0, 40)[n:], &engine.Language{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := Join(settled, rest); got != strings.Join(want, " ") {
		t.Errorf("%q and %q", settled, rest)
	}
}

func TestLiveKeepsWhatFailed(t *testing.T) {
	c := &counter{err: context.Canceled}
	l := &Live{}
	l.Hear(numbered(0, 20))
	if _, err := l.Pass(context.Background(), c, ""); err == nil {
		t.Fatal("no error")
	}
	if text, n, _ := l.Settled(); text != "" || n != 0 {
		t.Errorf("settled %q, %d samples", text, n)
	}
}

func TestLiveStops(t *testing.T) {
	c := &counter{}
	l := &Live{}
	l.Hear(numbered(0, 20))
	if _, err := l.Pass(context.Background(), c, ""); err != nil {
		t.Fatal(err)
	}
	settled, n, _ := l.Settled()
	l.Stop()
	l.Hear(numbered(20, 20))
	if len(l.buf) != 0 {
		t.Errorf("%d samples kept after Stop", len(l.buf))
	}
	if text, m, _ := l.Settled(); text == "" || text != settled || m != n {
		t.Errorf("settled %q, then %q", settled, text)
	}
}
