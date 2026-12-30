package transcript

import (
	"context"
	"strings"
	"sync"
	"time"

	"tapescript/internal/engine"
)

// settleAfter is how much sound Live transcribes again and again before it
// settles the first part of it: a pass over more would fall behind speech
// on a slow computer.
const settleAfter = 15 * time.Second

// unsettled is how much of the newest sound never settles. A model makes
// words up for less, so what is left at the end is no shorter.
const unsettled = time.Second

// Live transcribes speech while it is being said: the newest sound again
// with each pass, as what follows can change how it reads, and older sound
// once. Its zero value has heard nothing.
type Live struct {
	mu sync.Mutex
	// buf is the sound heard after what is settled.
	buf []float32
	// settled is the text of the first n samples, which stays.
	settled string
	n       int
	// language is that of the last pass.
	language engine.Language
	stopped  bool
}

// Hear adds x to what is heard. It does not wait for a pass.
func (l *Live) Hear(x []float32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.stopped {
		l.buf = append(l.buf, x...)
	}
}

// Stop ends the passes: nothing more is kept of what Live hears. What is
// settled stays.
func (l *Live) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped, l.buf = true, nil
}

// Pass has t transcribe what is not settled, and returns the text of all
// that is heard so far. language is a code such as "en", or "" for the
// model to tell. Only one pass runs at a time.
func (l *Live) Pass(ctx context.Context, t Transcriber, language string) (string, error) {
	for {
		l.mu.Lock()
		// Hear only adds after the end of buf.
		tail, settled := l.buf, l.settled
		l.language.Tell(language)
		heard := l.language
		l.mu.Unlock()
		n := len(tail)
		settle := n > samples(settleAfter)
		if settle {
			n = cut(tail[:n-samples(unsettled)])
		}
		text := settled
		if !Silent(tail[:n]) {
			res, err := t.Transcribe(ctx, tail[:n], &heard)
			if err != nil {
				return "", err
			}
			if part := strings.TrimSpace(res.Text); part != "" {
				text = Join(settled, part)
			}
		}
		l.mu.Lock()
		l.language = heard
		if !settle {
			l.mu.Unlock()
			return text, nil
		}
		l.settled, l.n, l.buf = text, l.n+n, l.buf[n:]
		l.mu.Unlock()
	}
}

// Settled returns the text that no pass changes any more, how many samples
// from the start it covers, and the language to hear the rest in.
func (l *Live) Settled() (string, int, engine.Language) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.settled, l.n, l.language
}
