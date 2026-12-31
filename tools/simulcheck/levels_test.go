package main

import (
	"math"
	"math/bits"
	"testing"
)

// Specialize the rational criterion in TestWideCertificate to the
// integer domain searched below. Write u=f/2^s for the binary32
// reciprocal and multiply the strict inequality by 2^(s+1).
func levelCertified(d digitLimits) bool {
	z := int64(d.maximum(3))
	if z > 1<<24 || d.low > d.high {
		return false
	}
	div, rest := 1, 0
	for range 2 {
		rest += d.low * div
		div *= d.base
		if 2*rest >= div {
			return false
		}
		raw := math.Float32bits(float32(1) / float32(div))
		f := int64(raw&((1<<23)-1)) + (1 << 23)
		s := 150 - int(raw>>23)
		exp := bits.Len64(uint64(z*f)) - s
		if s < 31 || s > 40 || exp < 1 || exp > 21 || div > 322*322 {
			panic("outside exact integer comparison")
		}
		diff := int64(div)*f - (int64(1) << s)
		if diff < 0 {
			diff = -diff
		}
		if diff > 1<<18 {
			panic("reciprocal error")
		}
		// Both sides fit in int64. In particular the right side is
		// bounded by 322^2 * 2^40, and 2*z*diff <= 2^43.
		if 2*z*diff+(int64(div)<<(s+exp-24)) >= int64(div-2*rest)<<s {
			return false
		}
	}
	return true
}

func TestReconstructLevels(t *testing.T) {
	for i, d := range tripleLevels {
		low := 160 - i
		var best digitLimits
		for b := 2*low + 1; b <= 322; b++ {
			for h := 255; h >= low; h-- {
				if h <= best.high {
					break
				}
				q := digitLimits{b, low, h}
				if levelCertified(q) {
					best = q
					break
				}
			}
		}
		if d != best || d.low != low || i > 0 && d.high <= tripleLevels[i-1].high {
			t.Fatal(i, d, best)
		}
	}
	if len(tripleLevels) != 34 {
		t.Fatal("levels")
	}
}

// The first feasible level maximizes both the common lower threshold
// and the number of already usable lower positions.
func TestSelectLevel(t *testing.T) {
	for peak := 0; peak <= 256; peak++ {
		for other := 0; other <= peak; other++ {
			w := []int{0, peak, other, 0, other, 0}
			got, _ := selectLevel(w, tripleLevels[:])
			var want digitLimits
			for _, d := range tripleLevels {
				if peak <= d.high && other <= d.low {
					want = d
					break
				}
			}
			if got != want {
				t.Fatal(w, got, want)
			}
		}
	}
}
