// Package mic records from the system's microphones.
package mic

import (
	"context"
	"errors"
	"io"
	"iter"
	"log"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

// ErrNoDevice is returned when the system has no microphone.
var ErrNoDevice = audiocapture.ErrNoDevice

// errStopped is what a microphone that stops on its own, as when it is
// unplugged, ends its recording with.
var errStopped = errors.New("mic: the microphone stopped")

// Chunk is some of the sound recorded.
type Chunk struct {
	// Rate is the sample rate, in Hz.
	Rate int
	// Samples are mono, in [-1, 1].
	Samples []float32
}

// Devices names the microphones.
func Devices() ([]string, error) {
	ds, err := audiocapture.Devices()
	var names []string
	for _, d := range ds {
		if d.Kind == audiocapture.KindMicrophone {
			names = append(names, d.Name)
		}
	}
	return names, err
}

// backend stands in for the system's microphones in tests.
var backend audiocapture.Backend

// Record yields what the microphone of the name hears, or the default
// one's when name is "" or no microphone has it, a chunk at a time, from
// the call until the loop stops or ctx is canceled. A canceled ctx stops
// the microphone at once; what it heard until then is still yielded, then
// ctx's error.
func Record(ctx context.Context, name string) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		// The recorder drops what the loop has not taken once its buffer
		// is full: the longest buffer rides out a slow disk.
		r, err := audiocapture.Open(audiocapture.Options{DeviceID: deviceID(name), Format: audiocapture.PresetSpeech,
			BufferDuration: time.Minute, Backend: backend})
		if err != nil {
			yield(Chunk{}, err)
			return
		}
		defer func() {
			if n := r.DroppedFrames(); n > 0 {
				log.Printf("microphone: %d samples dropped", n)
			}
			r.Close()
		}()
		if err := r.Start(); err != nil {
			yield(Chunk{}, err)
			return
		}
		// Stopped apart from the loop, which may be held up writing what
		// came before, and then reads what is left.
		stop := context.AfterFunc(ctx, func() { r.Stop() })
		defer stop()
		rate := r.Format().SampleRate
		buf := make([]float32, rate/10)
		for {
			n, err := r.ReadFloat32(context.Background(), buf)
			if err == io.EOF {
				err = errStopped
				if ctx.Err() != nil {
					err = ctx.Err()
				}
			}
			if err != nil {
				yield(Chunk{}, err)
				return
			}
			if !yield(Chunk{Rate: rate, Samples: append([]float32(nil), buf[:n]...)}, nil) {
				return
			}
		}
	}
}

func deviceID(name string) string {
	if name == "" {
		return ""
	}
	ds, _ := audiocapture.Devices()
	for _, d := range ds {
		if d.Kind == audiocapture.KindMicrophone && d.Name == name {
			return d.ID
		}
	}
	return ""
}
