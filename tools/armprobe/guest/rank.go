//go:build arm && armprobe && !columns

package main

import (
	"math/rand/v2"
	"unsafe"

	"fmatrix/corner"
)

// The second sample extends the first RNG stream. Sorting ticket
// indices in the plan changes neither their values nor their scores.
func (j *job) inspectRank(reverse bool) bool {
	top := allocated()
	for i := range 7 {
		index := i
		if reverse {
			index = 6 - i
		}
		*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + top
		draws := [7]int{0, 256, 4096, 256, 4096, 256, 4096}[index]
		var s corner.RankSample
		var err error
		if draws == 0 {
			start()
			s.Incidence, err = corner.CountIncidence(j.a, j.b)
			end()
		} else {
			start()
			random := rand.New(rand.NewPCG(2847, 20261224))
			if index >= 5 {
				s, err = corner.BalancedRank(j.a, j.b, draws, random.Uint64N)
			} else if index >= 3 {
				s, err = corner.StratifiedRank(j.a, j.b, draws, random.Uint64N)
			} else {
				s, err = corner.SampleRank(j.a, j.b, draws, random.Uint64N)
			}
			end()
		}
		if err != nil {
			return false
		}
		put(uint32(index + 1))
		put(allocated() - top)
		put(uint32(s.Draws))
		put(uint32(s.Optional))
		put(uint32(s.OddHeads + s.OddFollowers))
		for _, v := range [...]uint64{s.Overlaps, s.Left, s.Right, s.Steps} {
			put(uint32(v))
			put(uint32(v >> 32))
		}
	}
	return true
}
