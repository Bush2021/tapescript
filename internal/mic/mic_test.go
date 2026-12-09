package mic

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestRecord records a second from the default input device, when
// MIC_TEST is set.
func TestRecord(t *testing.T) {
	if os.Getenv("MIC_TEST") == "" {
		t.Skip("MIC_TEST is not set")
	}
	m, err := NewMicrophone()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	var first time.Duration
	var rate, n int
	for c, err := range m.Record(ctx, "") {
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
		if ctx.Err() != nil {
			break
		}
	}
	t.Logf("%d samples at %d Hz in %v; the first after %v", n, rate, time.Since(start).Round(time.Millisecond), first.Round(time.Millisecond))
	if rate == 0 || n < rate/2 {
		t.Errorf("%d samples at %d Hz in a second", n, rate)
	}
}
