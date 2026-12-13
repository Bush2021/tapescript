package mic

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

// Stopping yields what the microphone heard while the loop was busy, and
// nothing it would have heard after.
func TestRecordStop(t *testing.T) {
	backend = audiocapture.NewToneBackend(440, 0.5, audiocapture.PresetSpeech, 0, true)
	defer func() { backend = nil }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var n int
	var end error
	for c, err := range Record(ctx, "") {
		if err != nil {
			end = err
			break
		}
		if n == 0 {
			time.Sleep(500 * time.Millisecond)
			cancel()
			time.Sleep(500 * time.Millisecond)
		}
		n += len(c.Samples)
	}
	if end != context.Canceled || n < 16000*45/100 || n > 16000*70/100 {
		t.Errorf("%d samples, ended with %v", n, end)
	}
}

// TestRecord records a second from the default microphone, when
// MIC_TEST is set.
func TestRecord(t *testing.T) {
	if os.Getenv("MIC_TEST") == "" {
		t.Skip("MIC_TEST is not set")
	}
	names, err := Devices()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("microphones %q", names)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	var first time.Duration
	var rate, n int
	for c, err := range Record(ctx, "") {
		if err != nil && ctx.Err() != nil {
			break // the stream ends with the context's error
		}
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			first = time.Since(start)
		}
		rate, n = c.Rate, n+len(c.Samples)
	}
	t.Logf("%d samples at %d Hz in %v; the first after %v", n, rate, time.Since(start).Round(time.Millisecond), first.Round(time.Millisecond))
	if rate == 0 || n < rate/2 {
		t.Errorf("%d samples at %d Hz in a second", n, rate)
	}
}
