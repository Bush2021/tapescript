package transcript

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseSubtitles(t *testing.T) {
	cs := []Cue{
		{Start: 1500 * time.Millisecond, End: 4 * time.Second, Text: "Hello there."},
		{Start: time.Hour + 2*time.Minute + 3456*time.Millisecond, End: time.Hour + 2*time.Minute + 5*time.Second, Text: "你好，世界。"},
	}
	for name, text := range map[string]string{"srt": srt(cs), "vtt": vtt(cs)} {
		if got := parseSubtitles(text); !slices.Equal(got, cs) {
			t.Errorf("%s round trip: %+v", name, got)
		}
	}
	// What other programs write: a BOM, CRLF, notes, cue IDs and
	// settings, short times, tags, lines to join.
	other := "\xef\xbb\xbfWEBVTT\r\n\r\nNOTE made by hand\r\n\r\nintro\r\n00:01.000 --> 00:02.500 align:start\r\n<v Ann><i>Hello</i> &amp;\r\nwelcome</v>\r\n\r\n00:03.000 --> 00:04.000\r\n你好\r\n世界\r\n"
	want := []Cue{
		{Start: time.Second, End: 2500 * time.Millisecond, Text: "Hello & welcome"},
		{Start: 3 * time.Second, End: 4 * time.Second, Text: "你好世界"},
	}
	if got := parseSubtitles(other); !slices.Equal(got, want) {
		t.Errorf("other: %+v", got)
	}
}

func TestConvert(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "talk.srt")
	cs := []Cue{{Start: 0, End: 2 * time.Second, Text: "One."}, {Start: 2 * time.Second, End: 4 * time.Second, Text: "Two."}}
	os.WriteFile(path, []byte(srt(cs)), 0o644)
	if err := Convert(path, Options{Formats: []Format{SRT, TXT, VTT}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "talk.txt")); string(b) != "One.\nTwo.\n" {
		t.Errorf("txt %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "talk.vtt")); !strings.HasPrefix(string(b), "WEBVTT") {
		t.Errorf("vtt %q", b)
	}
	if b, _ := os.ReadFile(path); string(b) != srt(cs) {
		t.Errorf("the SRT itself changed: %q", b)
	}
	if err := Convert(path, Options{Formats: []Format{SRT}}); !errors.Is(err, ErrOwnFormat) {
		t.Errorf("own format only: %v", err)
	}
	empty := filepath.Join(dir, "empty.vtt")
	os.WriteFile(empty, []byte("WEBVTT\n\n"), 0o644)
	if err := Convert(empty, Options{Formats: []Format{TXT}}); !Unsupported(err) {
		t.Errorf("empty: %v", err)
	}
}
