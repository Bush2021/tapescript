package engine

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTranscribe runs a model on a WAV file: TRANSCRIBE_LIB names the
// directory of the library, TRANSCRIBE_MODEL the model, and TRANSCRIBE_WAV
// a 16 kHz mono 16-bit WAV, whose text TRANSCRIBE_WANT holds a word of.
func TestTranscribe(t *testing.T) {
	dir, model, wav := os.Getenv("TRANSCRIBE_LIB"), os.Getenv("TRANSCRIBE_MODEL"), os.Getenv("TRANSCRIBE_WAV")
	if dir == "" || model == "" || wav == "" {
		t.Skip("TRANSCRIBE_LIB, TRANSCRIBE_MODEL and TRANSCRIBE_WAV are not set")
	}
	pcm := readWAV(t, wav)
	info, err := ReadInfo(dir, model)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("languages %v, detects %v", info.Languages, info.Detects)
	m, err := Open(dir, model, "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	r, err := m.Transcribe(context.Background(), pcm, &Language{Code: os.Getenv("TRANSCRIBE_LANGUAGE")})
	if err != nil {
		t.Fatal(err)
	}
	text := r.Text
	t.Logf("%s on %s: %q", filepath.Base(model), m.Backend(), text)
	for _, w := range r.Words {
		t.Logf("%v-%v %q", w.Start, w.End, w.Text)
	}
	if want := os.Getenv("TRANSCRIBE_WANT"); !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
		t.Errorf("the text has no %q", want)
	}
}

// TestDevices lists the devices of the library in TRANSCRIBE_LIB, and
// loads TRANSCRIBE_MODEL on each.
func TestDevices(t *testing.T) {
	dir, model := os.Getenv("TRANSCRIBE_LIB"), os.Getenv("TRANSCRIBE_MODEL")
	if dir == "" || model == "" {
		t.Skip("TRANSCRIBE_LIB and TRANSCRIBE_MODEL are not set")
	}
	devices, err := Devices(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(devices, func(d Device) bool { return d.CPU }) {
		t.Errorf("no CPU among %+v", devices)
	}
	for _, d := range devices {
		m, err := Open(dir, model, d.Key)
		if err != nil {
			t.Fatalf("%+v: %v", d, err)
		}
		t.Logf("%+v: %s", d, m.Backend())
		if d.CPU != (m.Backend() == "CPU") {
			t.Errorf("%s runs on %s", d.Name, m.Backend())
		}
		m.Close()
	}
}

func readWAV(t *testing.T, path string) []float32 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 12; i+8 <= len(b); {
		n := int(binary.LittleEndian.Uint32(b[i+4:]))
		if string(b[i:i+4]) == "data" {
			body := b[i+8 : min(i+8+n, len(b))]
			pcm := make([]float32, len(body)/2)
			for j := range pcm {
				pcm[j] = float32(int16(binary.LittleEndian.Uint16(body[2*j:]))) / 32768
			}
			return pcm
		}
		i += 8 + n + n%2
	}
	t.Fatalf("%s has no data", path)
	return nil
}
