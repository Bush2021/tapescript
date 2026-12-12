// Package transcript transcribes a file into subtitles and text written
// beside it.
package transcript

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tapescript/internal/engine"
	"tapescript/internal/media"
)

// ErrWrite wraps a failure to save the transcript beside the file.
var ErrWrite = errors.New("saving the transcript")

// Transcriber is what turns samples into words: an *engine.Model.
type Transcriber interface {
	Transcribe(ctx context.Context, pcm []float32, language string) (engine.Result, error)
}

// Format is a kind of file written beside the transcribed one, named by
// its extension.
type Format string

const (
	SRT  Format = "srt"
	VTT  Format = "vtt"
	TXT  Format = "txt"
	DOCX Format = "docx"
	HTML Format = "html"
	JSON Format = "json"
	CSV  Format = "csv"
)

// Formats are all the formats, in the order to offer them.
var Formats = []Format{SRT, VTT, TXT, DOCX, HTML, JSON, CSV}

// Options says what to transcribe and what to write.
type Options struct {
	// Language is a code such as "en", or "" for the model to tell.
	Language string
	Formats  []Format
	// Short makes subtitles of one short line, as vertical videos take.
	Short bool
	// Text, when there is one, changes the text of each subtitle, as
	// writing Chinese in other characters.
	Text func(string) string
	// Discard, when there is one, is given each file an output is about
	// to replace, to move it to the trash. An output replaces a file
	// Discard leaves in place.
	Discard func(path string)
}

const rate = engine.SampleRate

// The model hears the sound in chunks of at most maxChunk, cut where it
// is quietest after minChunk: Cohere's models cut at 35 s themselves, and
// a chunk at a time lets a run report progress and stop.
const (
	minChunk = 10 * time.Second
	maxChunk = 30 * time.Second
)

// File transcribes the file at path, calling progress with the share
// done, from 0 to 1, or -1 when the length is unknown. It writes the
// outputs only once all is heard: stopped or failed before, it leaves
// none.
func File(ctx context.Context, t Transcriber, path string, o Options, progress func(float64)) error {
	r, err := media.Open(path, rate)
	if err != nil {
		return err
	}
	defer r.Close()
	var (
		buf   []float32
		start int64 // the index of buf[0] in the whole sound
		words []engine.Word
		eof   bool
	)
	for !eof {
		buf, err = r.Read(buf)
		if err == io.EOF {
			eof = true
		} else if err != nil {
			return err
		}
		for len(buf) >= samples(maxChunk) || eof && len(buf) > 0 {
			n := len(buf)
			if !eof || n > samples(maxChunk) {
				n = cut(buf)
			}
			got, err := chunk(ctx, t, buf[:n], start, o.Language)
			if err != nil {
				return err
			}
			words = append(words, got...)
			start += int64(n)
			buf = append(buf[:0], buf[n:]...)
			progress(r.Progress())
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	cs := cues(words, o.Short)
	if o.Text != nil {
		for i := range cs {
			cs[i].Text = o.Text(cs[i].Text)
		}
	}
	if err := write(path, o, cs); err != nil {
		return fmt.Errorf("%w: %w", ErrWrite, err)
	}
	return nil
}

// Speech returns what is said in x, mono samples at engine.SampleRate,
// as dictation types it: one text, without times. progress, if not nil,
// hears the share of x done after each chunk.
func Speech(ctx context.Context, t Transcriber, x []float32, language string, progress func(float64)) (string, error) {
	var text string
	total := len(x)
	for len(x) > 0 {
		n := len(x)
		if n > samples(maxChunk) {
			n = cut(x)
		}
		if !silent(x[:n]) {
			res, err := t.Transcribe(ctx, x[:n], language)
			if err != nil {
				return "", err
			}
			if part := strings.TrimSpace(res.Text); part != "" {
				text = join(text, part)
			}
		}
		x = x[n:]
		if progress != nil {
			progress(float64(total-len(x)) / float64(total))
		}
	}
	return text, nil
}

func samples(d time.Duration) int { return int(d * rate / time.Second) }

func at(i int64) time.Duration { return time.Duration(i) * time.Second / rate }

// chunk transcribes x, which starts at sample start of the sound, and
// returns its words timed from the start of the sound. When the model
// gives no times for words, each sentence is a word over a share of the
// chunk as long as its text.
func chunk(ctx context.Context, t Transcriber, x []float32, start int64, language string) ([]engine.Word, error) {
	if silent(x) {
		return nil, nil
	}
	res, err := t.Transcribe(ctx, x, language)
	if err != nil {
		return nil, err
	}
	offset := at(start)
	if len(res.Words) > 0 {
		for i := range res.Words {
			res.Words[i].Start += offset
			res.Words[i].End += offset
		}
		return res.Words, nil
	}
	parts := sentences(res.Text)
	total := 0
	for _, p := range parts {
		total += width(p)
	}
	var words []engine.Word
	span := at(int64(len(x)))
	done := 0
	for _, p := range parts {
		w := engine.Word{Text: p, Start: offset + span*time.Duration(done)/time.Duration(total)}
		done += width(p)
		w.End = offset + span*time.Duration(done)/time.Duration(total)
		words = append(words, w)
	}
	return words, nil
}

// silent says x has nothing louder than -60 dBFS RMS in it.
func silent(x []float32) bool {
	var sum float64
	for _, v := range x {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum/float64(len(x))) < 1e-3
}

// cut returns where to end the chunk that starts buf: the middle of the
// quietest 300 ms between minChunk and maxChunk, a pause between words
// when there is one.
func cut(buf []float32) int {
	const frame = rate / 50 // 20 ms
	const window = 15       // frames: 300 ms
	lo, hi := samples(minChunk)/frame, min(samples(maxChunk), len(buf))/frame
	energy := make([]float64, hi)
	for i := range energy {
		for _, v := range buf[i*frame : (i+1)*frame] {
			energy[i] += float64(v) * float64(v)
		}
	}
	best, bestSum := hi, math.Inf(1)
	for i := lo; i+window <= hi; i++ {
		var sum float64
		for _, e := range energy[i : i+window] {
			sum += e
		}
		if sum <= bestSum {
			best, bestSum = i+window/2, sum
		}
	}
	return best * frame
}

// write writes the outputs beside path, each to a temporary file first,
// and renames them into place only when all are written. A file another
// program keeps from being replaced, as Word does an open document,
// stops the renaming there: the outputs renamed before it stay.
func write(path string, o Options, cs []Cue) error {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	title := filepath.Base(base)
	type output struct{ name, body string }
	var outs []output
	for _, f := range o.Formats {
		var body string
		switch f {
		case SRT:
			body = srt(cs)
		case VTT:
			body = vtt(cs)
		case TXT:
			body = txt(cs)
		case DOCX:
			body = docx(title, paragraphs(cs))
		case HTML:
			body = page(title, paragraphs(cs))
		case JSON:
			body = segments(cs)
		case CSV:
			body = table(cs)
		default:
			return fmt.Errorf("no format %q", f)
		}
		outs = append(outs, output{base + "." + string(f), body})
	}
	var temps []string
	defer func() {
		for _, t := range temps {
			os.Remove(t)
		}
	}()
	for _, out := range outs {
		f, err := os.CreateTemp(filepath.Dir(out.name), "."+filepath.Base(out.name)+".*")
		if err != nil {
			return err
		}
		temps = append(temps, f.Name())
		_, err = f.WriteString(out.body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	for i, out := range outs {
		if _, err := os.Lstat(out.name); err == nil && o.Discard != nil {
			o.Discard(out.name)
		}
		if err := os.Rename(temps[i], out.name); err != nil {
			return fmt.Errorf("writing %s: %w", filepath.Base(out.name), err)
		}
		temps[i] = ""
	}
	return nil
}

// Unsupported says err is about the file's format.
func Unsupported(err error) bool { return errors.Is(err, media.ErrUnsupported) }
