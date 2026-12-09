package main

import (
	_ "embed"
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed icon.svg
var iconSVG []byte

// trayGlyph is the icon's sound bars and stroke alone, black, for the
// system to tint as its own tray icons.
const trayGlyph = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="190 330 660 360"><g fill="none" stroke="#000" stroke-linecap="round" stroke-linejoin="round" stroke-width="64"><path d="M250 450v124"/><path d="M340 380v264"/><path d="M430 430v164"/><path d="M520 512c40 0 70-150 140-150s60 120 0 170-60 110 20 110 110-60 120-130"/></g></svg>`

// TestIcon draws icon.svg into resources/icon.png, which the build makes
// the app's icon, and the tray's into resources/tray.png, when
// TAPESCRIPT_ICON is set.
func TestIcon(t *testing.T) {
	if os.Getenv("TAPESCRIPT_ICON") == "" {
		t.Skip("TAPESCRIPT_ICON is not set")
	}
	draw(t, ui.MustParseSVG(iconSVG), 1024, 1024, "resources/icon.png")
	draw(t, ui.MustParseSVG([]byte(trayGlyph)), 32, 32*360/660, "resources/tray.png")
}

// draw draws svg w by h in the middle of a square w wide into path.
func draw(t *testing.T, svg *ui.SVG, w, h float32, path string) {
	img, err := render.Still(render.Composition{
		Width: int(w), Height: int(w), Scale: 1, Frames: 1, Background: s.Transparent,
		View: func(render.Frame) {
			ui.Current().Root().Style(s.Justify(s.Center), s.Align(s.Center))
			ui.Image(svg).Style(s.Width(w), s.Height(h))
		},
	}, 0, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
