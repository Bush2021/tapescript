package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tapescript/internal/download"
	"tapescript/locales"
)

// Model is a model in the models folder.
type Model struct {
	File  string // its name in the folder
	Label string // what the app calls it
	// Packs are the files of TinyASR's language packs, between spaces.
	Packs string
}

// names are what the app calls the models it knows, by their files'
// names without the quantization.
var names = map[string]string{
	"cohere-transcribe-2.0-nano": "Cohere Transcribe 2 Nano",
	"cohere-transcribe-2.0":      "Cohere Transcribe 2",
	"Qwen3-ASR-0.6B":             "Qwen3-ASR 0.6B",
	"Qwen3-ASR-1.7B":             "Qwen3-ASR 1.7B",
	"Fun-ASR-Nano-2512":          "Fun-ASR-Nano",
}

// defaultModel is chosen until the user chooses another.
const defaultModel = "cohere-transcribe-2.0-nano"

var quant = regexp.MustCompile(`(?i)-(q\d\w*|f16|f32|bf16)$`)

// listModels returns the models in dir, by name. Two files of one model
// are told apart by their quantization.
func listModels(dir string) []Model {
	entries, _ := os.ReadDir(dir)
	var out []Model
	count := map[string]int{}
	for _, e := range entries {
		if e.Name() == tinyDir && e.IsDir() {
			if packs := listPacks(filepath.Join(dir, tinyDir)); packs != "" {
				out = append(out, Model{File: tinyDir, Label: tinyLabel, Packs: packs})
			}
			continue
		}
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".gguf") {
			continue
		}
		stem := quant.ReplaceAllString(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), "")
		label := names[stem]
		if label == "" {
			label = stem
		}
		count[label]++
		out = append(out, Model{File: e.Name(), Label: label})
	}
	for i, m := range out {
		if count[m.Label] > 1 {
			stem := strings.TrimSuffix(m.File, filepath.Ext(m.File))
			out[i].Label += " (" + strings.TrimPrefix(quant.FindString(stem), "-") + ")"
		}
	}
	slices.SortFunc(out, func(a, b Model) int { return strings.Compare(a.Label, b.Label) })
	return out
}

// pickModel returns the file of the model to use: the one chosen, else
// the default, else the first.
func pickModel(models []Model, chosen string) string {
	for _, m := range models {
		if m.File == chosen {
			return chosen
		}
	}
	for _, m := range models {
		if strings.HasPrefix(m.File, defaultModel+"-") {
			return m.File
		}
	}
	if len(models) > 0 {
		return models[0].File
	}
	return ""
}

// part is a file of an offer, and its name in the models folder.
type part struct {
	Name string
	download.File
}

// offer is a model the app downloads.
type offer struct {
	Name  string // the model's File
	Label string
	// Note says what the model is good at, in the language shown.
	Note  func() string
	Files []part
	// Shared are files it needs that other offers need too.
	Shared []part
	// Languages are those the model hears.
	Languages []string
}

// size is how much the offer's own files take.
func (o offer) size() int64 {
	var n int64
	for _, f := range o.Files {
		n += f.Size
	}
	return n
}

// in says whether models has all of the offer.
func (o offer) in(models []Model) bool {
	return !slices.ContainsFunc(o.Files, func(f part) bool {
		file, pack := strings.CutPrefix(f.Name, tinyDir+"/")
		return !slices.ContainsFunc(models, func(m Model) bool {
			if pack {
				return m.File == tinyDir && (packsShare(f) || slices.Contains(strings.Fields(m.Packs), file))
			}
			return m.File == f.Name
		})
	})
}

// The languages the models hear, as their files list them.
var (
	cohereLanguages = strings.Fields("en fr de it es pt el nl pl zh ja ko vi ar")
	qwenLanguages   = strings.Fields("zh en yue ar de fr es pt id it ko ru th vi ja tr hi ms nl sv da fi pl cs fil fa el ro hu mk")
)

// allLanguages are those that a model the app offers hears.
var allLanguages = with(qwenLanguages, tinyLanguages)

func hf(repo, revision, file string, size int64, sha256 string) download.File {
	return download.File{URL: "https://huggingface.co/" + repo + "/resolve/" + revision + "/" + file, Size: size, SHA256: sha256}
}

// offers are the models the app downloads, the default first. Their
// sizes and digests are those of the files at the revisions named.
var offers = []offer{
	{Name: "cohere-transcribe-2.0-nano-Q8_0.gguf", Label: "Cohere Transcribe 2 Nano", Note: locales.ModelNoteNano, Languages: cohereLanguages, Files: []part{{"cohere-transcribe-2.0-nano-Q8_0.gguf",
		hf("handy-computer/cohere-transcribe-2.0-nano-gguf", "e964315c3683c5c767418452ccce0819f455ac11", "cohere-transcribe-2.0-nano-Q8_0.gguf", 527797280, "2afb16bce03e75f2c25aefc3dbc0eaba8734a98a6ddb3bba50147d6b6fcbcd89")}}},
	{Name: "cohere-transcribe-2.0-Q8_0.gguf", Label: "Cohere Transcribe 2", Note: locales.ModelNoteCohere, Languages: cohereLanguages, Files: []part{{"cohere-transcribe-2.0-Q8_0.gguf",
		hf("handy-computer/cohere-transcribe-2.0-gguf", "c5ee570b152bafdede71a08da15a10526d889209", "cohere-transcribe-2.0-Q8_0.gguf", 2352361856, "5541edf296d1c2eac72aa299d653ad750dc1161c8986e1a3df560c3f1507d9ca")}}},
	{Name: "Qwen3-ASR-0.6B-Q8_0.gguf", Label: "Qwen3-ASR 0.6B", Note: locales.ModelNoteQwenSmall, Languages: qwenLanguages, Files: []part{{"Qwen3-ASR-0.6B-Q8_0.gguf",
		hf("handy-computer/Qwen3-ASR-0.6B-gguf", "7e7c69a577fa2725dfedbe34b5e999336e30a19b", "Qwen3-ASR-0.6B-Q8_0.gguf", 850423456, "f081b2d5e23bd669d92cc331d722a8a0681943b8e6f34b48996fd5c319b5acd8")}}},
	{Name: "Qwen3-ASR-1.7B-Q8_0.gguf", Label: "Qwen3-ASR 1.7B", Note: locales.ModelNoteQwenLarge, Languages: qwenLanguages, Files: []part{{"Qwen3-ASR-1.7B-Q8_0.gguf",
		hf("handy-computer/Qwen3-ASR-1.7B-gguf", "0e0a596e3959c3f3f2ab7d443a5b6f0f4a4bba6f", "Qwen3-ASR-1.7B-Q8_0.gguf", 2185030624, "9a0d81792dfea2d5f278b8a63deb3ea6e02139ce42c2301f32ea19c4f77526b7")}}},
}

// suggest returns the models to choose from for someone who speaks
// languages, two when there are, the one the app suggests first. The
// smaller Qwen is the best at Chinese, and hears languages Cohere's models
// don't; TinyASR hears some that neither does.
func suggest(languages []string) []offer {
	nano, cohere, small, large := offers[0], offers[1], offers[2], offers[3]
	lacks := func(o offer) bool {
		return slices.ContainsFunc(languages, func(l string) bool { return !slices.Contains(o.Languages, l) })
	}
	switch {
	case lacks(small):
		return []offer{tinyOffer(languages)}
	case lacks(nano):
		return []offer{small, large}
	case slices.Contains(languages, "zh"):
		return []offer{small, nano}
	}
	return []offer{nano, cohere}
}
