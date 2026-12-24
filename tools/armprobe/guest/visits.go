//go:build arm && armprobe && !columns

package main

import (
	"unsafe"

	"fmatrix/corner"
	"fmatrix/tools/armprobe/wire"
)

// Measure diagnostic passes without executing a product. The input
// format and the matrices are identical to the ordinary product run.
// Each method gets the same initial arena, including in reverse order.
func (j *job) inspect(mask uint32, reverse bool) bool {
	top := allocated()
	for i := range 4 {
		id := i
		if reverse {
			id = 3 - i
		}
		if id == 3 && mask&(1<<wire.Word) == 0 {
			continue
		}
		*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + top
		var result [3]uint64
		var err error
		var plan *corner.SwitchPlan
		var word *corner.WordSwitchPlan
		switch id {
		case 1, 2:
			start()
			plan, err = corner.PrepareSwitches(j.a, j.b)
			end()
		case 3:
			start()
			word, err = corner.PrepareWordSwitches(j.a, j.b)
			end()
		}
		if err != nil {
			return false
		}
		before := allocated()
		switch id {
		case 0:
			start()
			s, e := corner.CountIncidence(j.a, j.b)
			end()
			if e != nil {
				return false
			}
			result = [3]uint64{s.Overlaps, s.Left, s.Right}
		case 1:
			start()
			result[0] = plan.Visits()
			end()
		case 2:
			start()
			t := plan.Traffic()
			end()
			result = [3]uint64{t.Visits, t.Switches, 0}
		case 3:
			start()
			result[0] = word.Visits()
			end()
		}
		put(uint32(id + 1))
		put(before - top)
		put(allocated() - before)
		for _, v := range result {
			put(uint32(v))
			put(uint32(v >> 32))
		}
	}
	return true
}
