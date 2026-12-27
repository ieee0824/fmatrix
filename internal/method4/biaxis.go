//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && dualprobe))

package method4

import "fmatrix/internal/indexpanel"

var BiaxisNames = [...]string{
	"dense", "direct-or-csr", "lut8", "ragged", "ragged-work",
	"quick-r", "left-r", "left-work", "left-any",
	"dual", "dual-work", "dual-i", "dual-i-work", "dual-go",
}

func PrepareBiaxis(id int, a []int8, m, k int) (Plan, error) {
	mode := indexpanel.AxisMin
	switch id {
	case 4, 7, 10, 12:
		mode = indexpanel.AxisWork
	case 13:
		mode = indexpanel.AxisMinGo
	}
	switch id {
	case 0, 1, 2:
		return PrepareInside(id, a, m, k)
	case 3, 4:
		return indexpanel.PackRaggedGuarded(a, m, k, mode)
	case 5:
		z, e := indexpanel.PackRaggedGuarded(a, m, k, mode)
		if e != nil {
			return nil, e
		}
		return z.Inside(true), nil
	case 6, 7:
		return indexpanel.PackLeftGuarded(a, m, k, mode)
	case 8:
		return PrepareInside(13, a, m, k)
	case 9, 10, 13:
		return indexpanel.PackDual(a, m, k, mode)
	case 11, 12:
		return indexpanel.PackDualInside(a, m, k, mode)
	}
	return nil, indexpanel.ErrShape
}
