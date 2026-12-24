//go:build arm && armprobe && !columns

package main

import (
	"math/rand/v2"
	"unsafe"

	"fmatrix/corner"
)

// Profile all alternatives in one binary. Include the integer bounds
// for deterministic methods and the RNG for stratified estimates.
// The floating-point conversions belong to the host report.
func (j *job) inspectWindows(reverse bool) bool {
	top := allocated()
	const choices = 8
	for ix := range choices {
		i := ix
		if reverse {
			i = choices - 1 - ix
		}
		*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + top
		var (
			s      corner.Incidence
			bounds corner.RankInterval
			sample corner.RankSample
			counts [3]corner.Window
			err    error
		)
		switch i {
		case 0:
			start()
			s, err = corner.CountIncidence(j.a, j.b)
			if err == nil {
				bounds, err = s.WindowBounds(nil)
			}
			end()
		case 1:
			start()
			s, counts[0], err = corner.CountOptional(j.a, j.b)
			if err == nil {
				bounds, err = s.WindowBounds(counts[:1])
			}
			end()
		case 2, 3, 4, 5:
			var c []corner.Window
			start()
			s, c, err = corner.CountWindows(j.a, j.b, i-2)
			if err == nil {
				bounds, err = s.WindowBounds(c)
			}
			end()
			copy(counts[:], c)
		case 6, 7:
			n := 256
			if i == 7 {
				n = 4096
			}
			start()
			r := rand.New(rand.NewPCG(2847, 20261224))
			sample, err = corner.BalancedRank(j.a, j.b, n, r.Uint64N)
			end()
			s = sample.Incidence
		}
		if err != nil {
			return false
		}
		put(uint32(i + 1))
		put(allocated() - top)
		put64(s.Overlaps)
		put64(s.Left)
		put64(s.Right)
		put64(bounds.Lower)
		put64(bounds.Upper)
		for _, w := range counts {
			put64(w.Left)
			put64(w.Right)
		}
		put(uint32(sample.Draws))
		put(uint32(sample.Optional))
		put(uint32(sample.OddFollowers))
	}
	return true
}
