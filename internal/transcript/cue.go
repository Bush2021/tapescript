package transcript

import (
	"fmt"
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

// cues groups words into subtitles, ending each at a sentence's end, a
// pause, or its length.
func cues(words []engine.Word, short bool) []Cue {
	maxWidth, maxSpan := maxWidth, maxSpan
	if short {
		maxWidth, maxSpan = shortWidth, shortSpan
	}
	// A cue ends at a sentence's end once it holds a few words, and at a
	// comma once it is well filled.
	sentence, clause := min(16, maxWidth/2), maxWidth*3/5
	var out []Cue
	var c *Cue
	for _, w := range fit(words, maxWidth, maxSpan) {
		text := strings.TrimSpace(w.Text)
		if text == "" {
			continue
		}
		if c != nil && (w.Start-c.End >= breakGap || width(c.Text)+1+width(text) > maxWidth || w.End-c.Start > maxSpan) {
			c = nil
		}
		if c == nil {
			out = append(out, Cue{Start: w.Start, End: w.End, Text: text})
			c = &out[len(out)-1]
		} else {
			c.Text = join(c.Text, text)
			c.End = max(c.End, w.End)
		}
		last, _ := utf8.DecodeLastRuneInString(text)
		if strings.ContainsRune(".?!。？！", last) && width(c.Text) >= sentence ||
			strings.ContainsRune(",;，；、", last) && width(c.Text) >= clause {
			c = nil
		}
	}
	for i := range out {
		if i+1 < len(out) {
			out[i].End = min(out[i].End, out[i+1].Start)
		}
		out[i].End = max(out[i].End, out[i].Start+time.Millisecond)
	}
	return out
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

// units splits text at spaces and around each CJK character, punctuation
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
		case cjk(r) && !unicode.IsPunct(r):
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

// join puts b after a, with a space between unless either side is CJK or
// b starts with punctuation.
func join(a, b string) string {
	if a == "" {
		return b
	}
	last, _ := utf8.DecodeLastRuneInString(a)
	first, _ := utf8.DecodeRuneInString(b)
	if cjk(last) || cjk(first) || unicode.IsPunct(first) && !strings.ContainsRune("(\"'“‘[", first) {
		return a + b
	}
	return a + " " + b
}

func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}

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
		end := strings.ContainsRune("。？！", r) ||
			strings.ContainsRune(".?!", r) && (i+1 == len(rs) || unicode.IsSpace(rs[i+1]))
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
