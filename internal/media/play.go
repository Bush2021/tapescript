package media

import (
	"fmt"
	"os"

	"github.com/egoist/mygo/audio"
)

// Player returns a paused player of the sound of the file at path. Closing
// it closes the file.
func Player(path string) (*audio.Player, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := checkMP4(f); err != nil {
		f.Close()
		return nil, err
	}
	d, _, err := audio.NewDecoder(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	return audio.NewPlayer(fileDecoder{d, f}).SetPrimary(true), nil
}

// fileDecoder decodes a file, which it closes.
type fileDecoder struct {
	audio.Decoder
	f *os.File
}

func (d fileDecoder) Close() error { return d.f.Close() }
