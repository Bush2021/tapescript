package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tapescript/internal/download"
	"tapescript/locales"
)

// Model is a model file in the models folder.
type Model struct {
	File  string // its name in the folder
	Label string // what the app calls it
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

// offer is a model the app downloads.
type offer struct {
	Name  string // the file's name
	Label string
	// Note says what the model is good at, in the language shown.
	Note     func() string
	Download download.File
}

func hf(repo, revision, file string) string {
	return "https://huggingface.co/" + repo + "/resolve/" + revision + "/" + file
}

// offers are the models the app downloads, the default first. Their
// sizes and digests are those of the files at the revisions named.
var offers = []offer{
	{"cohere-transcribe-2.0-nano-Q8_0.gguf", "Cohere Transcribe 2 Nano", locales.ModelNoteNano, download.File{
		URL:    hf("handy-computer/cohere-transcribe-2.0-nano-gguf", "e964315c3683c5c767418452ccce0819f455ac11", "cohere-transcribe-2.0-nano-Q8_0.gguf"),
		Size:   527797280,
		SHA256: "2afb16bce03e75f2c25aefc3dbc0eaba8734a98a6ddb3bba50147d6b6fcbcd89",
	}},
	{"cohere-transcribe-2.0-Q8_0.gguf", "Cohere Transcribe 2", locales.ModelNoteCohere, download.File{
		URL:    hf("handy-computer/cohere-transcribe-2.0-gguf", "c5ee570b152bafdede71a08da15a10526d889209", "cohere-transcribe-2.0-Q8_0.gguf"),
		Size:   2352361856,
		SHA256: "5541edf296d1c2eac72aa299d653ad750dc1161c8986e1a3df560c3f1507d9ca",
	}},
	{"Qwen3-ASR-0.6B-Q8_0.gguf", "Qwen3-ASR 0.6B", locales.ModelNoteQwenSmall, download.File{
		URL:    hf("handy-computer/Qwen3-ASR-0.6B-gguf", "7e7c69a577fa2725dfedbe34b5e999336e30a19b", "Qwen3-ASR-0.6B-Q8_0.gguf"),
		Size:   850423456,
		SHA256: "f081b2d5e23bd669d92cc331d722a8a0681943b8e6f34b48996fd5c319b5acd8",
	}},
	{"Qwen3-ASR-1.7B-Q8_0.gguf", "Qwen3-ASR 1.7B", locales.ModelNoteQwenLarge, download.File{
		URL:    hf("handy-computer/Qwen3-ASR-1.7B-gguf", "0e0a596e3959c3f3f2ab7d443a5b6f0f4a4bba6f", "Qwen3-ASR-1.7B-Q8_0.gguf"),
		Size:   2185030624,
		SHA256: "9a0d81792dfea2d5f278b8a63deb3ea6e02139ce42c2301f32ea19c4f77526b7",
	}},
}

// size writes n bytes as MB, or GB from 1 GB.
func size(n int64) string {
	if n >= 1e9 {
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	}
	return fmt.Sprintf("%d MB", (n+5e5)/1e6)
}
