// Package media reads the sound of audio and video files as mono samples
// at the rate the engine takes.
package media

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	"github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"

	"tapescript/internal/pcm"
)

// Extensions are those of the files Open reads.
var Extensions = []string{".mp4", ".m4a", ".m4v", ".mov", ".aac", ".mp3", ".wav", ".flac", ".ogg"}

// Supported says whether path has one of Extensions.
func Supported(path string) bool {
	return slices.Contains(Extensions, strings.ToLower(filepath.Ext(path)))
}

// ErrUnsupported is returned for a file whose sound no decoder reads.
var ErrUnsupported = errors.New("unsupported format")

// A Reader reads a file's sound, mixed to mono and resampled.
type Reader struct {
	f     *os.File
	d     audio.Decoder
	rs    *pcm.Resampler
	rate  int
	buf   []float32
	total int64
	read  int64
	done  bool
}

// Open opens the file at path to read its sound at rate Hz.
func Open(path string, rate int) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := checkMP4(f); err != nil {
		f.Close()
		return nil, err
	}
	d, _, err := audio.NewDecoder(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	return &Reader{
		f:     f,
		d:     d,
		rs:    pcm.NewResampler(d.SampleRate(), rate),
		rate:  rate,
		buf:   make([]float32, 8192*d.Channels()),
		total: d.Len(),
	}, nil
}

// checkMP4 tells a video with no sound, or with sound no codec decodes,
// from a file of another format.
func checkMP4(f *os.File) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	t, err := mp4.ReadTrack(f, st.Size())
	if _, serr := f.Seek(0, io.SeekStart); serr != nil {
		return serr
	}
	if err != nil {
		return nil
	}
	if !t.Decodable() {
		return fmt.Errorf("%w: %s sound", ErrUnsupported, strings.TrimSpace(t.Codec))
	}
	return nil
}

// Duration is how long the sound lasts, or 0 when the file does not say.
func (r *Reader) Duration() time.Duration {
	if r.total <= 0 {
		return 0
	}
	return time.Duration(r.total) * time.Second / time.Duration(r.d.SampleRate())
}

// Progress is the share of the sound read so far, from 0 to 1, or -1
// when the length is unknown.
func (r *Reader) Progress() float64 {
	if r.total <= 0 {
		return -1
	}
	return min(float64(r.read)/float64(r.total), 1)
}

// Read appends the next samples to out, and returns it with io.EOF once
// the sound has ended.
func (r *Reader) Read(out []float32) ([]float32, error) {
	if r.done {
		return out, io.EOF
	}
	n, err := r.d.Read(r.buf)
	ch := r.d.Channels()
	frames := n / ch
	r.read += int64(frames)
	mono := r.buf[:frames]
	if ch > 1 {
		for i := range frames {
			var s float32
			for c := range ch {
				s += r.buf[i*ch+c]
			}
			mono[i] = s / float32(ch)
		}
	}
	out = r.rs.Write(out, mono)
	if err == io.EOF {
		r.done = true
		return r.rs.Flush(out), io.EOF
	}
	return out, err
}

// Close closes the file.
func (r *Reader) Close() error { return r.f.Close() }
