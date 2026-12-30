package transcript

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"tapescript/internal/engine"
)

// Cue is a subtitle: text shown from Start to End.
type Cue struct {
	Start, End time.Duration
	Text       string
}

// A cue holds at most maxWidth columns, a CJK character taking two, and
// lasts at most maxSpan; a short one, at most shortWidth and shortSpan. A
// pause of breakGap between words ends one.
const (
	maxWidth   = 84
	maxSpan    = 7 * time.Second
	shortWidth = 32
	shortSpan  = 3 * time.Second
	breakGap   = time.Second
)

// The marks that end a sentence, and those that end a part of one. spaced
// are the enders that do so only before a space: 3.5 is one word.
const (
	spaced = ".?!"
	enders = spaced + "。？！।॥۔؟።፧။។։"
	pauses = ",;，；、:：،؛၊፣፤՝"
)

// What breaking a sentence costs, beside how unevenly it fills the cues:
// each cue 1, and each break that no comma marks midClause more.
const midClause = 0.6

// cues groups words into subtitles. One ends at a sentence's end or a
// pause, and a sentence too long for one is broken where a clause ends,
// into parts of about the same length.
func cues(words []engine.Word, short bool) []Cue {
	maxWidth, maxSpan := maxWidth, maxSpan
	if short {
		maxWidth, maxSpan = shortWidth, shortSpan
	}
	// A sentence of a word or two stays with the one after it.
	sentence := min(16, maxWidth/2)
	var out []Cue
	var run []engine.Word
	wide := 0
	flush := func() {
		out = append(out, split(run, maxWidth, maxSpan)...)
		run, wide = nil, 0
	}
	for _, w := range fit(words, maxWidth, maxSpan) {
		w.Text = strings.TrimSpace(w.Text)
		if w.Text == "" {
			continue
		}
		if len(run) > 0 && w.Start-run[len(run)-1].End >= breakGap {
			flush()
		}
		run = append(run, w)
		wide += width(w.Text)
		if endsWith(w.Text, enders) && wide >= sentence {
			flush()
		}
	}
	flush()
	for i := range out {
		if i+1 < len(out) {
			out[i].End = min(out[i].End, out[i+1].Start)
		}
		out[i].End = max(out[i].End, out[i].Start+time.Millisecond)
	}
	return out
}

// split breaks words into the cues that cost least.
func split(words []engine.Word, maxWidth int, maxSpan time.Duration) []Cue {
	n := len(words)
	// best[i] is the least that words[:i] cost, whose last cue starts at
	// word from[i].
	best, from := make([]float64, n+1), make([]int, n+1)
	for i := 1; i <= n; i++ {
		best[i] = math.Inf(1)
	}
	for i := range n {
		var text string
		for j := i; j < n; j++ {
			text = Join(text, words[j].Text)
			w := width(text)
			if j > i && (w > maxWidth || words[j].End-words[i].Start > maxSpan) {
				break
			}
			slack := float64(max(maxWidth-w, 0)) / float64(maxWidth)
			cost := best[i] + 1 + slack*slack
			if j+1 < n && !endsWith(words[j].Text, enders+pauses) {
				cost += midClause
			}
			if cost < best[j+1] {
				best[j+1], from[j+1] = cost, i
			}
		}
	}
	var out []Cue
	for end := n; end > 0; end = from[end] {
		c := Cue{Start: words[from[end]].Start}
		for _, w := range words[from[end]:end] {
			c.Text = Join(c.Text, w.Text)
			c.End = max(c.End, w.End)
		}
		out = append(out, c)
	}
	slices.Reverse(out)
	return out
}

func endsWith(text, marks string) bool {
	last, _ := utf8.DecodeLastRuneInString(text)
	return strings.ContainsRune(marks, last)
}

// Shorten breaks subtitles into short ones, of one line, as vertical
// videos take. The words of a subtitle have no times of their own: each
// part gets a share of its time as long as its text.
func Shorten(cs []Cue) []Cue {
	words := make([]engine.Word, len(cs))
	for i, c := range cs {
		words[i] = engine.Word{Text: c.Text, Start: c.Start, End: c.End}
	}
	return cues(words, true)
}

// fit breaks each word too long or too slow for a cue, as a whole
// sentence from a model without word times, into its words and CJK
// characters, each over a share of its time as long as its text.
func fit(words []engine.Word, maxWidth int, maxSpan time.Duration) []engine.Word {
	var out []engine.Word
	for _, w := range words {
		if width(strings.TrimSpace(w.Text)) <= maxWidth && w.End-w.Start <= maxSpan {
			out = append(out, w)
			continue
		}
		parts := units(w.Text)
		total := 0
		for _, p := range parts {
			total += width(p)
		}
		span, done := w.End-w.Start, 0
		for _, p := range parts {
			start := w.Start + span*time.Duration(done)/time.Duration(total)
			done += width(p)
			out = append(out, engine.Word{Text: p, Start: start, End: w.Start + span*time.Duration(done)/time.Duration(total)})
		}
	}
	return out
}

// opening are the marks that belong to the text after them.
const opening = "(\"'“‘[「『《（【"

// units splits text at spaces and around each character of a script
// written without them, punctuation
// staying with the text it follows.
func units(text string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			flush()
		case unicode.IsPunct(r) && b.Len() == 0 && len(out) > 0 && !strings.ContainsRune(opening, r):
			out[len(out)-1] += string(r)
		case unspaced(r) && !unicode.IsPunct(r):
			if strings.Trim(b.String(), opening) != "" {
				flush()
			}
			b.WriteRune(r)
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

// Join puts b after a, with a space between unless either side is
// Chinese or Japanese or b starts with punctuation.
func Join(a, b string) string {
	if a == "" {
		return b
	}
	last, _ := utf8.DecodeLastRuneInString(a)
	first, _ := utf8.DecodeRuneInString(b)
	if unspaced(last) || unspaced(first) || unicode.IsPunct(first) && !strings.ContainsRune("(\"'“‘[", first) {
		return a + b
	}
	return a + " " + b
}

// unspaced says r is of Chinese or Japanese, written without spaces.
func unspaced(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}

// cjk says r takes two columns.
func cjk(r rune) bool { return unspaced(r) || unicode.Is(unicode.Hangul, r) }

func width(s string) int {
	n := 0
	for _, r := range s {
		if cjk(r) {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// sentences splits text after each mark that ends a sentence.
func sentences(text string) []string {
	var out []string
	var b strings.Builder
	rs := []rune(text)
	for i, r := range rs {
		b.WriteRune(r)
		end := strings.ContainsRune(enders, r) && (!strings.ContainsRune(spaced, r) ||
			i+1 == len(rs) || unicode.IsSpace(rs[i+1]))
		if end || i+1 == len(rs) {
			if s := strings.TrimSpace(b.String()); s != "" {
				out = append(out, s)
			}
			b.Reset()
		}
	}
	return out
}

func srt(cs []Cue) string {
	var b strings.Builder
	for i, c := range cs {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(c.Start, ','), stamp(c.End, ','), c.Text)
	}
	return b.String()
}

func vtt(cs []Cue) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, c := range cs {
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", stamp(c.Start, '.'), stamp(c.End, '.'), c.Text)
	}
	return b.String()
}

func txt(cs []Cue) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteString(c.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// stamp writes d as 01:02:03,456, with sep before the milliseconds.
func stamp(d time.Duration, sep rune) string {
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d%c%03d", ms/3600000, ms/60000%60, ms/1000%60, sep, ms%1000)
}
