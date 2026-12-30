// Package engine transcribes speech with transcribe.cpp and TinyASR, which
// it loads as shared libraries through purego.
package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// SampleRate is the rate of the samples Transcribe takes.
const SampleRate = 16000

const (
	statusBackend = 8
	statusAborted = 13

	backendAuto = 0
	backendCPU  = 1
)

// The C API's structs, as transcribe.h lays them out. load checks their
// sizes against the library's.
type loadParams struct {
	structSize   uint64
	backend      int32
	_            int32
	device       uintptr
	noMmap       bool
	metadataOnly bool
	_            [6]byte
}

type sessionParams struct {
	structSize uint64
	nThreads   int32
	kvType     int32
	nCtx       int32
	_          int32
}

type runParams struct {
	structSize      uint64
	task            int32
	timestamps      int32
	pnc             int32
	itn             int32
	diarize         int32
	_               int32
	language        *byte
	targetLanguage  *byte
	keepSpecialTags bool
	_               [7]byte
	family          uintptr
	specKDrafts     int32
	_               int32
	vocabulary      **byte
	nVocabulary     int32
	_               int32
	prompt          *byte
	prefix          *byte
	transcriptStyle int32
	_               int32
}

type capabilities struct {
	structSize        uint64
	nativeSampleRate  int32
	nLanguages        int32
	languages         **byte
	maxTimestampKind  int32
	languageDetect    bool
	translate         bool
	streaming         bool
	specDecode        bool
	maxAudioMS        int64
	nTranslateTargets int32
	_                 int32
	translateTargets  **byte
}

type deviceInfo struct {
	structSize  uint64
	name        *byte
	description *byte
	kind        *byte
	deviceID    *byte
	memoryTotal uint64
	memoryFree  uint64
	deviceType  int32
	_           int32
	deviceUUID  *byte
}

type wordRow struct {
	structSize uint64
	t0, t1     int64
	segIndex   int32
	firstToken int32
	nTokens    int32
	_          int32
	text       *byte
}

var fns struct {
	statusString     func(int32) string
	initBackends     func() int32
	abiStructSize    func(int32) uint64
	loadInit         func(*loadParams)
	sessionInit      func(*sessionParams)
	runInit          func(*runParams)
	capabilitiesInit func(*capabilities)
	wordInit         func(*wordRow)
	loadFile         func(string, *loadParams, *uintptr) int32
	getCapabilities  func(uintptr, *capabilities) int32
	newSession       func(uintptr, *sessionParams, *uintptr) int32
	setAbortCallback func(uintptr, uintptr, uintptr)
	run              func(uintptr, *float32, int32, *runParams) int32
	fullText         func(uintptr) string
	nWords           func(uintptr) int32
	getWord          func(uintptr, int32, *wordRow) int32
	modelBackend     func(uintptr) string
	deviceCount      func() int32
	deviceGet        func(int32) uintptr
	deviceInfoInit   func(*deviceInfo)
	deviceGetInfo    func(uintptr, *deviceInfo) int32
	sessionFree      func(uintptr)
	modelFree        func(uintptr)
}

var (
	loadOnce sync.Once
	loadErr  error

	// abortCallback is the one C callback every session polls: purego
	// cannot free callbacks, so there is one for the process, and the
	// user data says whose flag it reads.
	abortCallback uintptr
	abortFlags    sync.Map // uintptr -> *atomic.Bool
	nextAbortID   atomic.Uintptr
)

// ErrRuntime is a library missing or unusable. macos.yml looks for its
// text in the log.
var ErrRuntime = errors.New("engine: a speech library is unusable")

// ErrModel is a model file that cannot be loaded.
var ErrModel = errors.New("engine: the model cannot be loaded")

// load loads transcribe.cpp from dir, once for the process: it registers
// its backends once, and its library stays loaded.
func load(dir string) error {
	loadOnce.Do(func() { loadErr = loadLibrary(dir) })
	if loadErr != nil {
		return fmt.Errorf("%w: %w", ErrRuntime, loadErr)
	}
	return nil
}

func loadLibrary(dir string) error {
	lib, err := openLibrary(dir, "transcribe")
	if err != nil {
		return fmt.Errorf("transcribe.cpp cannot be loaded from %s: %w", dir, err)
	}
	if err := bind(lib, map[string]any{
		"transcribe_status_string":          &fns.statusString,
		"transcribe_init_backends_default":  &fns.initBackends,
		"transcribe_abi_struct_size":        &fns.abiStructSize,
		"transcribe_model_load_params_init": &fns.loadInit,
		"transcribe_session_params_init":    &fns.sessionInit,
		"transcribe_run_params_init":        &fns.runInit,
		"transcribe_capabilities_init":      &fns.capabilitiesInit,
		"transcribe_word_init":              &fns.wordInit,
		"transcribe_model_load_file":        &fns.loadFile,
		"transcribe_model_get_capabilities": &fns.getCapabilities,
		"transcribe_session_init":           &fns.newSession,
		"transcribe_set_abort_callback":     &fns.setAbortCallback,
		"transcribe_run":                    &fns.run,
		"transcribe_full_text":              &fns.fullText,
		"transcribe_n_words":                &fns.nWords,
		"transcribe_get_word":               &fns.getWord,
		"transcribe_model_backend":          &fns.modelBackend,
		"transcribe_device_count":           &fns.deviceCount,
		"transcribe_device_get":             &fns.deviceGet,
		"transcribe_device_info_init":       &fns.deviceInfoInit,
		"transcribe_device_get_info":        &fns.deviceGetInfo,
		"transcribe_session_free":           &fns.sessionFree,
		"transcribe_model_free":             &fns.modelFree,
	}); err != nil {
		return err
	}
	// transcribe_abi_struct: 0 load params, 1 session params, 2 run
	// params, 4 capabilities, 7 word, 13 device info.
	for id, size := range map[int32]uintptr{
		0:  unsafe.Sizeof(loadParams{}),
		1:  unsafe.Sizeof(sessionParams{}),
		2:  unsafe.Sizeof(runParams{}),
		4:  unsafe.Sizeof(capabilities{}),
		7:  unsafe.Sizeof(wordRow{}),
		13: unsafe.Sizeof(deviceInfo{}),
	} {
		if got := fns.abiStructSize(id); got != uint64(size) {
			return fmt.Errorf("transcribe.cpp lays out struct %d in %d bytes, not %d: the library is of another version", id, got, size)
		}
	}
	abortCallback = purego.NewCallback(func(id uintptr) uintptr {
		if f, ok := abortFlags.Load(id); ok && f.(*atomic.Bool).Load() {
			return 1
		}
		return 0
	})
	return check(fns.initBackends(), "registering backends")
}

// bind points each function at the library's symbol of its name.
func bind(lib uintptr, fns map[string]any) error {
	for name, fn := range fns {
		addr, err := symbol(lib, name)
		if err != nil {
			return fmt.Errorf("the library has no %s: %w", name, err)
		}
		purego.RegisterFunc(fn, addr)
	}
	return nil
}

func check(status int32, what string) error {
	if status == 0 {
		return nil
	}
	return &Error{Status: status, What: what, Message: fns.statusString(status)}
}

// Error is a failure the library reported.
type Error struct {
	Status  int32
	What    string
	Message string
}

func (e *Error) Error() string { return "transcribe.cpp: " + e.What + ": " + e.Message }

// Device is a processor a model can run on.
type Device struct {
	// Key finds the device again in another run: its UUID, else its
	// hardware id, else its name.
	Key string
	// Name is what the system calls it, such as "AMD Radeon 780M
	// Graphics".
	Name string
	CPU  bool
}

// Devices loads the library from dir and returns the devices it can run
// models on.
func Devices(dir string) ([]Device, error) {
	if err := load(dir); err != nil {
		return nil, err
	}
	var out []Device
	for i := range fns.deviceCount() {
		d, ok := device(i)
		if ok {
			out = append(out, d)
		}
	}
	return out, nil
}

func device(i int32) (Device, bool) {
	h := fns.deviceGet(i)
	if h == 0 {
		return Device{}, false
	}
	var info deviceInfo
	fns.deviceInfoInit(&info)
	if fns.deviceGetInfo(h, &info) != 0 {
		return Device{}, false
	}
	const typeCPU, typeAccel = 0, 3
	if info.deviceType == typeAccel {
		return Device{}, false // it helps the CPU, and runs no model itself
	}
	d := Device{Name: strings.TrimSpace(goString(info.description)), CPU: info.deviceType == typeCPU}
	if d.Name == "" {
		d.Name = goString(info.name)
	}
	for _, k := range []*byte{info.deviceUUID, info.deviceID, info.name} {
		if d.Key = goString(k); d.Key != "" {
			break
		}
	}
	return d, true
}

// findDevice returns the handle of the device of key, 0 if there is none.
func findDevice(key string) uintptr {
	for i := range fns.deviceCount() {
		if d, ok := device(i); ok && d.Key == key {
			return fns.deviceGet(i)
		}
	}
	return 0
}

// Model is a loaded model. Its methods may be called from any goroutine,
// one run at a time.
type Model interface {
	// Transcribe returns what is spoken in pcm, mono samples at
	// SampleRate. language is a code such as "en", or "" for the model to
	// tell. A ctx done stops the run soon, with ctx's error.
	Transcribe(ctx context.Context, pcm []float32, l *Language) (Result, error)
	// Backend names the device the model runs on, such as "Vulkan0" or
	// "CPU".
	Backend() string
	// Close frees the model.
	Close()
}

// Open loads the model at path with the library in dir that runs it: a
// file with transcribe.cpp, a folder of language packs with TinyASR. It
// runs on the device of key (see Device), or "" for the best there is: a
// GPU, else the CPU. A device no longer there counts as "". TinyASR runs on
// the CPU alone.
func Open(dir, path, key string) (Model, error) {
	if isDir(path) {
		m, err := openTiny(dir, path)
		if err != nil {
			return nil, err
		}
		return m, nil
	}
	m, err := openCpp(dir, path, key)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// cppModel is a model of transcribe.cpp with a session to run it.
type cppModel struct {
	mu      sync.Mutex
	path    string
	device  uintptr
	model   uintptr
	session uintptr
	abortID uintptr
	abort   atomic.Bool
}

func openCpp(dir, path, key string) (*cppModel, error) {
	if err := load(dir); err != nil {
		return nil, err
	}
	m := &cppModel{path: path, abortID: nextAbortID.Add(1)}
	if key != "" {
		m.device = findDevice(key)
	}
	abortFlags.Store(m.abortID, &m.abort)
	if err := m.open(backendAuto); err != nil {
		abortFlags.Delete(m.abortID)
		return nil, fmt.Errorf("%w: %w", ErrModel, err)
	}
	return m, nil
}

func (m *cppModel) open(backend int32) error {
	var lp loadParams
	fns.loadInit(&lp)
	lp.backend = backend
	if backend == backendAuto {
		lp.device = m.device
	}
	if err := check(fns.loadFile(m.path, &lp, &m.model), "loading "+m.path); err != nil {
		return err
	}
	var sp sessionParams
	fns.sessionInit(&sp)
	if err := check(fns.newSession(m.model, &sp, &m.session), "starting a session"); err != nil {
		m.close()
		return err
	}
	fns.setAbortCallback(m.session, abortCallback, m.abortID)
	return nil
}

func (m *cppModel) close() {
	if m.session != 0 {
		fns.sessionFree(m.session)
	}
	if m.model != 0 {
		fns.modelFree(m.model)
	}
	m.session, m.model = 0, 0
}

func (m *cppModel) Backend() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.model == 0 {
		return ""
	}
	return fns.modelBackend(m.model)
}

// Info is what a model file says of the languages its model hears.
type Info struct {
	// Languages are codes such as "en" and "zh".
	Languages []string
	// Detects says the model tells the language itself.
	Detects bool
}

// ReadInfo returns what the model at path hears, reading a model file
// without its weights. It loads the library from dir; what a folder of
// packs hears is known without.
func ReadInfo(dir, path string) (Info, error) {
	if isDir(path) {
		return tinyInfo(path), loadTinyLibrary(dir)
	}
	if err := load(dir); err != nil {
		return Info{}, err
	}
	var lp loadParams
	fns.loadInit(&lp)
	lp.metadataOnly = true
	var model uintptr
	if err := check(fns.loadFile(path, &lp, &model), "reading "+path); err != nil {
		return Info{}, err
	}
	defer fns.modelFree(model)
	var caps capabilities
	fns.capabilitiesInit(&caps)
	if err := check(fns.getCapabilities(model, &caps), "reading the capabilities"); err != nil {
		return Info{}, err
	}
	info := Info{Detects: caps.languageDetect}
	if caps.nLanguages > 0 {
		for _, p := range unsafe.Slice(caps.languages, caps.nLanguages) {
			info.Languages = append(info.Languages, goString(p))
		}
	}
	return info, nil
}

// Word is a word of a result, and when it was said, from the start of
// the samples transcribed.
type Word struct {
	Start, End time.Duration
	Text       string
}

// Language is the language of one recording, which its parts share.
type Language struct {
	// Code is the one to hear, such as "en", or "" for the model to tell.
	Code string
	// heard is what TinyASR told, and sure how likely it was.
	heard string
	sure  float32
}

// Tell sets the code. Another one forgets what was heard.
func (l *Language) Tell(code string) {
	if l.Code != code {
		*l = Language{Code: code}
	}
}

// Result is what a run heard. Words is empty when the model gives no
// times for them.
type Result struct {
	Text  string
	Words []Word
}

func (m *cppModel) Transcribe(ctx context.Context, pcm []float32, l *Language) (Result, error) {
	if len(pcm) == 0 {
		return Result{}, errors.New("engine: no audio")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session == 0 {
		return Result{}, errors.New("engine: the model is closed")
	}
	m.abort.Store(false)
	stop := context.AfterFunc(ctx, func() { m.abort.Store(true) })
	defer stop()
	r, err := m.run(pcm, l.Code)
	var e *Error
	if errors.As(err, &e) && e.Status == statusBackend {
		// The library's advice: a GPU that failed is done with, and the
		// CPU runs the model instead.
		m.close()
		if err := m.open(backendCPU); err != nil {
			return Result{}, err
		}
		r, err = m.run(pcm, l.Code)
	}
	if errors.As(err, &e) && e.Status == statusAborted && ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	return r, err
}

func (m *cppModel) run(pcm []float32, language string) (Result, error) {
	var rp runParams
	fns.runInit(&rp)
	var lang []byte
	if language != "" {
		lang = append([]byte(language), 0)
		rp.language = &lang[0]
	}
	status := fns.run(m.session, &pcm[0], int32(len(pcm)), &rp)
	runtime.KeepAlive(lang)
	runtime.KeepAlive(pcm)
	if err := check(status, "transcribing"); err != nil {
		return Result{}, err
	}
	r := Result{Text: strings.TrimSpace(fns.fullText(m.session))}
	n := fns.nWords(m.session)
	r.Words = make([]Word, 0, n)
	for i := range n {
		var w wordRow
		fns.wordInit(&w)
		if err := check(fns.getWord(m.session, i, &w), "reading a word"); err != nil {
			return Result{}, err
		}
		if w.text == nil {
			continue
		}
		r.Words = append(r.Words, Word{
			Start: time.Duration(w.t0) * time.Millisecond,
			End:   time.Duration(w.t1) * time.Millisecond,
			Text:  goString(w.text),
		})
	}
	return r, nil
}

func (m *cppModel) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.close()
	abortFlags.Delete(m.abortID)
}

func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
