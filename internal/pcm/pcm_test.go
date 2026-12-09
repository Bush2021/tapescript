package pcm

import (
	"math"
	"testing"
)

func tone(hz float64, rate, n int) []float32 {
	x := make([]float32, n)
	for i := range x {
		x[i] = float32(0.5 * math.Sin(2*math.Pi*hz*float64(i)/float64(rate)))
	}
	return x
}

func rms(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}

// resample feeds x to a Resampler in blocks of n.
func resample(x []float32, from, to, n int) []float32 {
	r := NewResampler(from, to)
	var out []float32
	for len(x) > 0 {
		k := min(n, len(x))
		out = r.Write(out, x[:k])
		x = x[k:]
	}
	return r.Flush(out)
}

func TestResampleKeepsWhatFits(t *testing.T) {
	for _, from := range []int{48000, 44100, 8000} {
		for _, block := range []int{1, 777, from} {
			y := resample(tone(440, from, from), from, 16000, block)
			if len(y) != 16000 {
				t.Fatalf("%d Hz in blocks of %d: %d samples, want 16000", from, block, len(y))
			}
			want := tone(440, 16000, 16000)
			var worst float64
			for i := 200; i < len(y)-200; i++ {
				worst = max(worst, math.Abs(float64(y[i]-want[i])))
			}
			if worst > 0.01 {
				t.Errorf("%d Hz in blocks of %d: off by %.4f from the tone at 16 kHz", from, block, worst)
			}
		}
	}
}

func TestResampleDropsWhatDoesNotFit(t *testing.T) {
	// 12 kHz is above 16 kHz's Nyquist frequency: kept, it would alias to
	// 4 kHz.
	y := resample(tone(12000, 48000, 48000), 48000, 16000, 4096)
	if r := rms(y[200 : len(y)-200]); r > 0.01 {
		t.Errorf("12 kHz left an RMS of %.4f", r)
	}
}
