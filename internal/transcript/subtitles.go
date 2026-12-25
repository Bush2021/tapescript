package transcript

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tapescript/internal/media"
)

// IsSubtitles says whether path is an SRT or VTT file, which
// ReadSubtitles reads.
func IsSubtitles(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".srt", ".vtt":
		return true
	}
	return false
}

// ReadSubtitles reads the SRT or VTT file at path.
func ReadSubtitles(path string) ([]Cue, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cs := parseSubtitles(string(b))
	if len(cs) == 0 {
		return nil, fmt.Errorf("%w: no subtitles in %s", media.ErrUnsupported, filepath.Base(path))
	}
	return cs, nil
}

var (
	cueTime = regexp.MustCompile(`^((?:\d+:)?\d{1,2}:\d{2}[,.]\d{1,3})\s*-->\s*((?:\d+:)?\d{1,2}:\d{2}[,.]\d{1,3})`)
	tag     = regexp.MustCompile(`<[^>]*>|\{\\[^}]*\}`)
)

// parseSubtitles reads the cues of SRT or VTT text. Blocks without a time
// line, as VTT's header, notes and styles, are skipped; tags go.
func parseSubtitles(text string) []Cue {
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var cs []Cue
	for block := range strings.SplitSeq(text, "\n\n") {
		lines := strings.Split(strings.Trim(block, "\n"), "\n")
		i := slices.IndexFunc(lines, func(l string) bool { return cueTime.MatchString(strings.TrimSpace(l)) })
		if i < 0 {
			continue
		}
		m := cueTime.FindStringSubmatch(strings.TrimSpace(lines[i]))
		start, ok1 := parseStamp(m[1])
		end, ok2 := parseStamp(m[2])
		if !ok1 || !ok2 {
			continue
		}
		var t string
		for _, l := range lines[i+1:] {
			t = Join(t, strings.TrimSpace(html.UnescapeString(tag.ReplaceAllString(l, ""))))
		}
		if t = strings.TrimSpace(t); t != "" {
			cs = append(cs, Cue{Start: start, End: end, Text: t})
		}
	}
	return cs
}

// parseStamp reads 01:02:03,456 or 02:03.456, with a comma or a point.
func parseStamp(s string) (time.Duration, bool) {
	parts := strings.Split(strings.ReplaceAll(s, ",", "."), ":")
	sec, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil {
		return 0, false
	}
	d := time.Duration(sec*1000+0.5) * time.Millisecond
	for i, unit := range []time.Duration{time.Minute, time.Hour} {
		if j := len(parts) - 2 - i; j >= 0 {
			n, err := strconv.Atoi(parts[j])
			if err != nil {
				return 0, false
			}
			d += time.Duration(n) * unit
		}
	}
	return d, true
}
