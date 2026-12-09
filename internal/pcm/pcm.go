// Package pcm works on mono samples in [-1, 1].
package pcm

import "math"

// halfTaps is how many input samples on each side of an output sample's
// place the filter weighs, at the input's rate.
const halfTaps = 16

// A Resampler turns samples at one rate into samples at another as they
// come. A windowed sinc filter low-passes them at the lower rate's
// Nyquist frequency, so downsampling does not alias.
type Resampler struct {
	ratio, cutoff float64
	reach         int
	buf           []float32
	// first is the index of buf[0] in the whole input; next is the index
	// of the next output sample in the whole output.
	first, next int64
}

// NewResampler returns a Resampler from from Hz to to Hz.
func NewResampler(from, to int) *Resampler {
	ratio := float64(to) / float64(from)
	// The filter's cutoff, as a fraction of the input's Nyquist frequency.
	cutoff := min(1, ratio) * 0.97
	return &Resampler{ratio: ratio, cutoff: cutoff, reach: int(math.Ceil(halfTaps / cutoff))}
}

// Write appends the output that x makes ready to out and returns it. The
// last reach input samples wait for what follows them, until Flush.
func (r *Resampler) Write(out, x []float32) []float32 {
	r.buf = append(r.buf, x...)
	out = r.emit(out, r.first+int64(len(r.buf))-int64(r.reach))
	// Keep what the next output samples still weigh.
	if drop := int(int64(float64(r.next)/r.ratio) - int64(r.reach) + 1 - r.first); drop > 0 {
		drop = min(drop, len(r.buf))
		r.buf = append(r.buf[:0], r.buf[drop:]...)
		r.first += int64(drop)
	}
	return out
}

// Flush appends the rest of the output, as if the input ended here.
func (r *Resampler) Flush(out []float32) []float32 {
	end := r.first + int64(len(r.buf))
	out = r.emit(out, end)
	r.buf, r.first, r.next = r.buf[:0], 0, 0
	return out
}

// emit appends output samples whose places are before the input index
// limit.
func (r *Resampler) emit(out []float32, limit int64) []float32 {
	end := r.first + int64(len(r.buf))
	for {
		t := float64(r.next) / r.ratio
		center := int64(t)
		if center >= limit || center >= end {
			return out
		}
		var sum, weights float64
		for j := max(center-int64(r.reach)+1, r.first); j <= min(center+int64(r.reach), end-1); j++ {
			d := t - float64(j)
			w := r.cutoff * sinc(r.cutoff*d) * hann(d/float64(r.reach))
			sum += w * float64(r.buf[j-r.first])
			weights += w
		}
		var v float32
		if weights != 0 {
			v = float32(sum / weights)
		}
		out = append(out, v)
		r.next++
	}
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// hann is the Hann window over [-1, 1].
func hann(x float64) float64 {
	if x <= -1 || x >= 1 {
		return 0
	}
	return 0.5 + 0.5*math.Cos(math.Pi*x)
}
