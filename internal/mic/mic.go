// Package mic records from the system's input devices. It is a native
// module, implemented in Rust with cpal.
package mic

import (
	"context"
	"iter"

	"github.com/egoist/mygo/native"
)

// ErrNoDevice is returned when the system has no input device.
var ErrNoDevice = native.NewError("no_device")

// Microphone records from an input device.
//
//mygo:native
type Microphone interface {
	// Devices names the input devices.
	Devices() ([]string, error)
	// Record yields what the input device of the name hears, or the
	// default one's when name is "" or no device has it, a chunk at a
	// time, from the call until the loop stops or ctx is canceled.
	Record(ctx context.Context, name string) iter.Seq2[Chunk, error]
}

// Chunk is some of the sound recorded.
type Chunk struct {
	// Rate is the device's sample rate, in Hz.
	Rate int
	// Samples are mono, in [-1, 1].
	Samples []float32
}
