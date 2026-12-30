package engine

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Pack is a model file of TinyASR, and the languages it hears.
type Pack struct {
	File      string
	Languages []string
}

func pack(name, languages string) Pack {
	return Pack{name + ".tzf.gz", strings.Fields(languages)}
}

// Packs are TinyASR's language packs. Of two that hear a language, the
// first is the better at it.
var Packs = []Pack{
	pack("en-ru-uk", "en ru uk"),
	pack("zh", "zh"),
	pack("en-es-it-pt", "es pt it en"),
	pack("fr-de", "fr de"),
	pack("ja", "ja"),
	pack("ko", "ko"),
	pack("yue", "yue"),
	pack("ar", "ar"),
	pack("hi-mr-ur", "hi mr ur"),
	pack("bn", "bn"),
	pack("id-ms", "id ms"),
	pack("vi", "vi"),
	pack("th-lo", "th lo"),
	pack("tr-az", "tr az"),
	pack("fa", "fa"),
	pack("pl-cs-sk", "pl cs sk"),
	pack("nl-sv-no-da-is-af", "nl sv no nn da is af"),
	pack("hu-fi-et", "hu fi et"),
	pack("el", "el"),
	pack("he", "he"),
	pack("ro-sq", "ro sq"),
	pack("bg-sr-hr-bs-sl-mk", "bg sr hr bs sl mk"),
	pack("be", "be"),
	pack("lt-lv", "lt lv"),
	pack("ka-hy", "ka hy"),
	pack("kk-ky", "kk ky"),
	pack("uz", "uz"),
	pack("tt-ba", "tt ba"),
	pack("tk", "tk"),
	pack("tg", "tg"),
	pack("mn", "mn"),
	pack("ta-te-kn-ml", "ta te kn ml"),
	pack("gu-bn-pa-si-or-as", "gu pa or as si"),
	pack("my", "my"),
	pack("en-km", "km en"),
	pack("ku", "ku ckb"),
	pack("am", "am"),
}

// What every pack needs beside it: Silero VAD, which finds the speech, and
// TinyLID, which tells its language.
const (
	TinyVAD = "silero_vad.onnx.gz"
	TinyLID = "tinylid.bin.gz"
)

// tinyCodes are TinyASR's codes of the languages it calls otherwise.
var tinyCodes = map[string]string{
	"zh": "zh-Hans", "uz": "uz-Latn", "no": "no-Bokmål", "nn": "no-Nynorsk", "ku": "ku-Kurmanji", "ckb": "ku-Sorani",
}

func tinyCode(language string) string {
	if c := tinyCodes[language]; c != "" {
		return c
	}
	return language
}

// packsIn returns the packs in the folder dir.
func packsIn(dir string) []Pack {
	var out []Pack
	for _, p := range Packs {
		if _, err := os.Stat(filepath.Join(dir, p.File)); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func tinyInfo(dir string) Info {
	var info Info
	for _, p := range packsIn(dir) {
		for _, l := range p.Languages {
			if !slices.Contains(info.Languages, l) {
				info.Languages = append(info.Languages, l)
			}
		}
	}
	info.Detects = len(info.Languages) > 1
	return info
}

// tinyVersion is the version of the library's API and model files.
const tinyVersion = 10

var tiny struct {
	version    func() uint32
	load       func(asr *byte, asrLen uintptr, vad *byte, vadLen uintptr, err *byte, errLen uintptr) uintptr
	free       func(uintptr)
	setThreads func(uintptr, uint32)
	fileNew    func(m uintptr, lang string, beam uint32, err *byte, errLen uintptr) uintptr
	filePush   func(uintptr, *float32, uintptr)
	fileFinish func(uintptr)
	fileNext   func(uintptr) string
	fileFree   func(uintptr)
	lidLoad    func(*byte, uintptr) uintptr
	lidFree    func(uintptr)
	lidSetVAD  func(uintptr, *byte, uintptr) int32
	lidThreads func(uintptr, uint32)
	lidDetect  func(m uintptr, pcm *float32, n uintptr, candidates string, lang *byte, langLen uintptr, p *float32) int32
}

var loadTiny = struct {
	once sync.Once
	err  error
}{}

func loadTinyLibrary(dir string) error {
	loadTiny.once.Do(func() {
		lib, err := openLibrary(dir, "tinyasr")
		if err != nil {
			loadTiny.err = fmt.Errorf("TinyASR cannot be loaded from %s: %w", dir, err)
			return
		}
		if loadTiny.err = bind(lib, map[string]any{
			"tinyasr_version":     &tiny.version,
			"tinyasr_load":        &tiny.load,
			"tinyasr_free":        &tiny.free,
			"tinyasr_set_threads": &tiny.setThreads,
			"tinyasr_file_new":    &tiny.fileNew,
			"tinyasr_file_push":   &tiny.filePush,
			"tinyasr_file_finish": &tiny.fileFinish,
			"tinyasr_file_next":   &tiny.fileNext,
			"tinyasr_file_free":   &tiny.fileFree,
			"tinylid_load":        &tiny.lidLoad,
			"tinylid_free":        &tiny.lidFree,
			"tinylid_set_vad":     &tiny.lidSetVAD,
			"tinylid_set_threads": &tiny.lidThreads,
			"tinylid_detect":      &tiny.lidDetect,
		}); loadTiny.err != nil {
			return
		}
		if v := tiny.version(); v != tinyVersion {
			loadTiny.err = fmt.Errorf("TinyASR is version %d, not %d", v, tinyVersion)
		}
	})
	if loadTiny.err != nil {
		return fmt.Errorf("%w: %w", ErrRuntime, loadTiny.err)
	}
	return nil
}

// tinyModel is the packs in a folder. Each is loaded when its language is
// first heard, so packs may come and go meanwhile.
type tinyModel struct {
	mu     sync.Mutex
	dir    string
	vad    []byte
	lid    uintptr
	packs  map[string]uintptr // by file
	last   string             // the language heard last
	closed bool
}

func openTiny(dir, path string) (*tinyModel, error) {
	if err := loadTinyLibrary(dir); err != nil {
		return nil, err
	}
	vad, err := unzip(filepath.Join(path, TinyVAD))
	if err != nil {
		return nil, err
	}
	lid, err := unzip(filepath.Join(path, TinyLID))
	if err != nil {
		return nil, err
	}
	m := &tinyModel{dir: path, vad: vad, packs: map[string]uintptr{}}
	if m.lid = tiny.lidLoad(&lid[0], uintptr(len(lid))); m.lid == 0 {
		return nil, fmt.Errorf("%w: TinyASR cannot read %s", ErrModel, TinyLID)
	}
	if tiny.lidSetVAD(m.lid, &vad[0], uintptr(len(vad))) != 0 {
		m.Close()
		return nil, fmt.Errorf("%w: TinyASR cannot read %s", ErrModel, TinyVAD)
	}
	tiny.lidThreads(m.lid, tinyThreads())
	return m, nil
}

// tinyThreads leaves half of the processor to others: it has two threads a
// core as a rule, and TinyASR gains little beyond four.
func tinyThreads() uint32 { return uint32(min(max(runtime.NumCPU()/2, 1), 4)) }

// unzip reads the gzipped file at path, which holds something.
func unzip(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrModel, err)
	}
	var out bytes.Buffer
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err == nil {
		out.Grow(len(b) * 4 / 3)
		_, err = out.ReadFrom(z)
	}
	if err == nil && out.Len() == 0 {
		err = errors.New("empty")
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrModel, filepath.Base(path), err)
	}
	return out.Bytes(), nil
}

func (m *tinyModel) Backend() string { return "CPU" }

func (m *tinyModel) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.packs {
		tiny.free(p)
	}
	clear(m.packs)
	if m.lid != 0 {
		tiny.lidFree(m.lid)
	}
	m.lid, m.closed = 0, true
}

func (m *tinyModel) Transcribe(ctx context.Context, pcm []float32, l *Language) (Result, error) {
	if len(pcm) == 0 {
		return Result{}, errors.New("engine: no audio")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Result{}, errors.New("engine: the model is closed")
	}
	if l.Code != "" {
		return m.hear(ctx, pcm, l.Code)
	}
	return l.try(func(l *Language, not []string) (string, bool) { return m.detect(pcm, l, not) },
		func(language string) (Result, error) {
			r, err := m.hear(ctx, pcm, language)
			if r.Text != "" {
				m.last = language
			}
			return r, err
		})
}

// tries is how many languages a part of a recording is heard as at most.
const tries = 3

// try hears a part of the recording in the language that detect tells. A
// pack returns no text for most other languages, so when speech gives none
// it is heard in the next likeliest, detect being told which it is not. Only
// a language that gave text is remembered.
func (l *Language) try(detect func(l *Language, not []string) (language string, speech bool), hear func(language string) (Result, error)) (Result, error) {
	var not []string
	for {
		guess := *l
		language, speech := detect(&guess, not)
		if language == "" && len(not) > 0 {
			return Result{}, nil
		}
		r, err := hear(language)
		if err != nil {
			return Result{}, err
		}
		if r.Text != "" {
			*l = guess
			return r, nil
		}
		if not = append(not, language); !speech || len(not) == tries {
			return r, nil
		}
	}
}

// hear transcribes pcm, which is in language.
func (m *tinyModel) hear(ctx context.Context, pcm []float32, language string) (Result, error) {
	p, err := m.pack(language)
	if err != nil {
		return Result{}, err
	}
	var reason [512]byte
	f := tiny.fileNew(p, tinyCode(language), 0, &reason[0], uintptr(len(reason)))
	if f == 0 {
		return Result{}, fmt.Errorf("TinyASR: %s", goString(&reason[0]))
	}
	defer tiny.fileFree(f)
	tiny.filePush(f, &pcm[0], uintptr(len(pcm)))
	tiny.fileFinish(f)
	var r Result
	for {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		piece := tiny.fileNext(f)
		if piece == "" {
			break
		}
		if err := r.add(piece); err != nil {
			return Result{}, err
		}
	}
	return r, nil
}

// add adds the words of a piece TinyASR returned, as JSON. A word it
// writes with no space before belongs to the one before, unless both are
// CJK characters, which need none.
func (r *Result) add(piece string) error {
	var words []struct {
		Text       string
		Start, End float64
		Join       bool
	}
	if err := json.Unmarshal([]byte(piece), &words); err != nil {
		return fmt.Errorf("TinyASR: %w", err)
	}
	seconds := func(s float64) time.Duration { return time.Duration(s*1000) * time.Millisecond }
	for _, w := range words {
		if w.Text == "" {
			continue
		}
		if w.Join || r.Text == "" {
			r.Text += w.Text
		} else {
			r.Text += " " + w.Text
		}
		if n := len(r.Words); w.Join && n > 0 {
			before := &r.Words[n-1]
			last, _ := utf8.DecodeLastRuneInString(before.Text)
			first, _ := utf8.DecodeRuneInString(w.Text)
			if !cjk(last) && !cjk(first) {
				before.Text += w.Text
				before.End = seconds(w.End)
				continue
			}
		}
		r.Words = append(r.Words, Word{Start: seconds(w.Start), End: seconds(w.End), Text: w.Text})
	}
	return nil
}

// cjk says r is of the scripts written without spaces that TinyASR returns
// character by character. Korean has spaces.
func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}

// A recording changes to another language that is surely spoken, or clearer
// by a margin than the one heard so far. TinyLID gives a speaker's own
// language more than surely, and less when it takes one for a close relative,
// as Serbian for Bosnian.
const (
	surely = 0.9
	margin = 0.2
)

// hear takes in that a part of the recording is in code, with probability p,
// and returns the language to hear the part as.
func (l *Language) hear(code string, p float32) string {
	if l.heard == "" || p >= surely || p > l.sure+margin {
		l.heard, l.sure = code, p
	} else if l.heard == code {
		l.sure = max(l.sure, p)
	}
	return l.heard
}

// detect tells which language of the packs, but for those in not, is spoken
// in pcm, a part of the recording in l, and whether TinyLID hears speech.
// Where it hears none the language is the one heard last.
func (m *tinyModel) detect(pcm []float32, l *Language, not []string) (language string, speech bool) {
	languages := slices.DeleteFunc(tinyInfo(m.dir).Languages, func(code string) bool { return slices.Contains(not, code) })
	if !slices.Contains(languages, l.heard) { // it is not, or its pack was deleted
		l.heard, l.sure = "", 0
	}
	if len(languages) == 0 {
		return "", false
	}
	codes := make([]string, len(languages))
	for i, code := range languages {
		codes[i] = tinyCode(code)
	}
	var code [64]byte
	var p float32
	if tiny.lidDetect(m.lid, &pcm[0], uintptr(len(pcm)), strings.Join(codes, ","), &code[0], uintptr(len(code)), &p) == 1 {
		if i := slices.Index(codes, goString(&code[0])); i >= 0 {
			return l.hear(languages[i], p), true
		}
	}
	if l.heard != "" {
		return l.heard, false
	}
	if slices.Contains(languages, m.last) {
		return m.last, false
	}
	return languages[0], false
}

// pack returns the first pack in the folder that hears language, loaded,
// and frees those no longer there.
func (m *tinyModel) pack(language string) (uintptr, error) {
	there := packsIn(m.dir)
	for file, p := range m.packs {
		if !slices.ContainsFunc(there, func(p Pack) bool { return p.File == file }) {
			tiny.free(p)
			delete(m.packs, file)
		}
	}
	i := slices.IndexFunc(there, func(p Pack) bool { return slices.Contains(p.Languages, language) })
	if i < 0 {
		return 0, fmt.Errorf("%w: no TinyASR pack hears %q", ErrModel, language)
	}
	file := there[i].File
	if p := m.packs[file]; p != 0 {
		return p, nil
	}
	asr, err := unzip(filepath.Join(m.dir, file))
	if err != nil {
		return 0, err
	}
	var reason [512]byte
	p := tiny.load(&asr[0], uintptr(len(asr)), &m.vad[0], uintptr(len(m.vad)), &reason[0], uintptr(len(reason)))
	if p == 0 {
		return 0, fmt.Errorf("%w: %s: %s", ErrModel, file, goString(&reason[0]))
	}
	tiny.setThreads(p, tinyThreads())
	m.packs[file] = p
	return p, nil
}
