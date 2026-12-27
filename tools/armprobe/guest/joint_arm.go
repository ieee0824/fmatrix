//go:build arm.6 && armprobe && indexprobe && !purego && jointprobe

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 65539

// The input is the ordinary dense fixture. The guest recovers the
// sorted positions, infers the partition and builds its own tables.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	id := h[7]
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || id > 8 {
		return plans, false
	}
	cols := make([]byte, 0, m*16)
	for i := range m {
		for j, x := range a[i*k : (i+1)*k] {
			if x == 1 {
				cols = append(cols, byte(j))
			} else if x != 0 {
				return plans, false
			}
		}
		if len(cols) != 16*(i+1) {
			return plans, false
		}
	}
	before := allocated()
	var err error
	patches := 0
	start()
	switch id {
	case 0:
		plans[0], err = indexpanel.DirectPositions16(cols, m, k, 16)
	case 1:
		plans[0], err = indexpanel.PackQuota(cols, m, k, 16, 5)
	default:
		opt := indexpanel.JointOptions{
			Natural: id == 2, Separate: id == 3 || id == 5,
			Missing: id >= 5, Scalar: id == 7, Ring: id == 8, MaxPatches: m / 4,
		}
		p, ok := indexpanel.TryJoint(cols, m, k, 16, opt)
		if ok {
			plans[0], patches = p, p.Patches()
		} else {
			plans[0], err = indexpanel.DirectPositions16(cols, m, k, 16)
		}
	}
	end()
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	put(uint32(patches))
	put(0)
	put(0)
	clear(cols)
	return plans, true
}
