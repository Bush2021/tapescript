package app

import (
	"path/filepath"
	"strconv"

	"github.com/Bush2021/mygo-kit/diag"
)

// diagnostics is what Copy diagnostic information puts on the clipboard
// for a bug report: the version and system, and the choices that change
// how transcription runs. File names of models only: paths would name the
// user.
func (a *App) diagnostics() string {
	set := a.settings.Peek()
	device := set.Device
	if device == "" {
		device = "auto"
	}
	model := filepath.Base(a.chosenModel())
	dictModel := set.DictateModel
	if dictModel == "" {
		dictModel = "same"
	}
	return diag.Report("Tapescript", a.o.Version, a.o.Portable,
		diag.Field{Name: "Model", Value: model},
		diag.Field{Name: "Dictation model", Value: filepath.Base(dictModel)},
		diag.Field{Name: "Device", Value: device},
		diag.Field{Name: "Models", Value: strconv.Itoa(len(a.models.Peek()))},
		diag.Field{Name: "Hold to talk", Value: strconv.FormatBool(set.Hold)},
		diag.Field{Name: "Typing", Value: orDefault(set.Typing, "paste")},
	)
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
