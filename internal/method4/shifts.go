//go:build arm.6 && armprobe && turnsprobe && overlapprobe && shiftsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var ShiftsNames = [...]string{"dense", "index", "signed", "aligned", "tuned", "book", "stagger", "single", "batch", "local", "cached", "bypass", "path"}

func PrepareShifts(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ShiftsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 7 {
		return PrepareOverlap([...]int{0, 4, 6, 9, 10, 11, 13}[id], a, m, k)
	}
	p, e := indexpanel.PackShifts(a, m, k, indexpanel.ShiftMode(id-7))
	if e != nil {
		return nil, e
	}
	return p, nil
}
