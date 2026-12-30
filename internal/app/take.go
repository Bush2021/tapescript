package app

import (
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tapescript/internal/engine"
	"tapescript/internal/media"
	"tapescript/locales"
)

// take is a dictation's sound, written to disk as it is heard, so that
// quitting or a crash loses none of it: the next start transcribes what
// no dictation in the history has (recoverTakes). The history keeps it
// for keepAudio.
type take struct {
	f    *os.File
	path string
	n    int64
	err  error
}

// takeLayout names a recording for when it started.
const takeLayout = "2006-01-02 15.04.05.000"

// wavHeaderSize is the size of the header wavHeader writes.
const wavHeaderSize = 44

// newTake starts a recording in dir, named for when it starts.
func newTake(dir string, start time.Time) (*take, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, start.Format(takeLayout)+".wav")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(wavHeader(0)); err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}
	return &take{f: f, path: path}, nil
}

// write adds samples at engine.SampleRate. The first failure is logged
// and ends the writing; the sound in memory still gets transcribed.
func (t *take) write(x []float32) {
	if t == nil || t.err != nil || len(x) == 0 {
		return
	}
	b := make([]byte, 2*len(x))
	for i, v := range x {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(int16(math.Round(float64(max(-1, min(1, v)))*32767))))
	}
	if _, err := t.f.Write(b); err != nil {
		t.err = err
		log.Printf("recording: %v", err)
		return
	}
	t.n += int64(len(x))
}

// close writes the sizes into the header and closes the file.
func (t *take) close() {
	if t == nil {
		return
	}
	if _, err := t.f.WriteAt(wavHeader(2*t.n), 0); err != nil {
		log.Printf("recording: %v", err)
	}
	if err := t.f.Close(); err != nil {
		log.Printf("recording: %v", err)
	}
}

// wavHeader is the header of 16-bit mono PCM at engine.SampleRate with
// size bytes of samples.
func wavHeader(size int64) []byte {
	b := make([]byte, wavHeaderSize)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+size))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], engine.SampleRate)
	binary.LittleEndian.PutUint32(b[28:], engine.SampleRate*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(size))
	return b
}

// dropTake removes a recording that was discarded, had no speech or
// has expired. One that another program holds open, as a player, is
// marked instead, for the next start to remove rather than recover.
func dropTake(path string) {
	if path == "" {
		return
	}
	err := os.Remove(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return
	}
	log.Printf("recording: %v", err)
	if err := os.WriteFile(dropMark(path), nil, 0o644); err != nil {
		log.Printf("recording: %v", err)
	}
}

// dropMark is the file that marks the recording at path as removed.
func dropMark(path string) string { return strings.TrimSuffix(path, ".wav") + ".removed" }

// filesIn are the paths of the files in dir with the extension ext.
func filesIn(dir, ext string) []string {
	// Not filepath.Glob, which takes a [ in dir for a pattern.
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("listing recordings: %v", err)
	}
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ext {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths
}

// sweepTakes removes the recordings marked as removed that no program
// holds open any more.
func (a *App) sweepTakes() {
	for _, dir := range []string{a.o.Recordings, a.o.Library} {
		if dir == "" {
			continue
		}
		for _, m := range filesIn(dir, ".removed") {
			err := os.Remove(strings.TrimSuffix(m, ".removed") + ".wav")
			if err == nil || errors.Is(err, fs.ErrNotExist) {
				os.Remove(m)
			}
		}
	}
}

// leftTakes are the recordings in dir that no dictation in the history
// has and that were not removed.
func (a *App) leftTakes() []string {
	if a.o.Recordings == "" {
		return nil
	}
	return slices.DeleteFunc(filesIn(a.o.Recordings, ".wav"), func(p string) bool {
		if _, err := os.Stat(dropMark(p)); err == nil {
			return true
		}
		return slices.ContainsFunc(a.dict.results.Peek(), func(s spoken) bool { return s.Audio == filepath.Base(p) })
	})
}

// mendTake writes the sizes into the header of a recording that its run
// may have left without, and returns how long it is and when it ended.
func mendTake(path string) (time.Duration, time.Time, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return 0, time.Time{}, err
	}
	var size int64
	fi, err := f.Stat()
	if err == nil {
		size = max(fi.Size()-wavHeaderSize, 0) &^ 1
		_, err = f.WriteAt(wavHeader(size), 0)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, time.Time{}, err
	}
	return time.Duration(size/2) * time.Second / engine.SampleRate, fi.ModTime(), nil
}

// readTake reads a recording, and when it ended.
func readTake(path string) ([]float32, time.Time, error) {
	_, ended, err := mendTake(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	r, err := media.Open(path, engine.SampleRate)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer r.Close()
	var x []float32
	for {
		x, err = r.Read(x)
		if err == io.EOF {
			return x, ended, nil
		}
		if err != nil {
			return nil, time.Time{}, err
		}
	}
}

// takeTime is when the recording at path started, as its name says.
func takeTime(path string, ended time.Time) time.Time {
	t, err := time.ParseInLocation(takeLayout, strings.TrimSuffix(filepath.Base(path), ".wav"), time.Local)
	if err != nil {
		return ended
	}
	return t
}

// recoverTakes transcribes into the history the recordings that a quit
// or a crash left, and tells the user.
func (a *App) recoverTakes() {
	a.sweepTakes()
	paths := a.leftTakes()
	if len(paths) == 0 {
		return
	}
	if a.dictationModel() == "" {
		log.Printf("%d recordings wait for a model", len(paths))
		return
	}
	sp := a.speaker(a.dictationModel())
	go func() {
		for _, path := range paths {
			x, ended, err := readTake(path)
			if err != nil {
				log.Printf("recording %s: %v", path, err)
				continue
			}
			if heardFor(x) < minSpeech {
				dropTake(path)
				continue
			}
			log.Printf("recovering %s", filepath.Base(path))
			text, language, err := sp.transcribe(x, engine.Language{}, nil)
			a.h.Post(func() {
				s := spoken{At: takeTime(path, ended), Audio: filepath.Base(path)}
				if err != nil {
					log.Printf("recording %s: %v", path, err)
					s.Failed = true
					a.remember(s)
					a.problem(locales.DictateFailed(errorText(err)))
					if a.h.Notify != nil {
						a.h.Notify(NoticeDictation, locales.DictateFailedTitle(), locales.DictateFailedBody())
					}
					return
				}
				if s.Text = a.polish(text, language); s.Text == "" {
					a.heardNothing(recording{pcm: x, heard: heardFor(x), path: path, at: s.At})
					return
				}
				a.remember(s)
				if a.h.Notify != nil {
					a.h.Notify(NoticeDictation, locales.DictateRecovered(), excerpt(s.Text, 120))
				}
			})
		}
	}()
}

// excerpt is the start of text, at most n characters.
func excerpt(text string, n int) string {
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	return string(r[:n-1]) + "…"
}
