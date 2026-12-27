//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && axisprobe))

package method4

import "fmatrix/internal/indexpanel"

var AxisNames = [...]string{
	"dense", "ones-or-csr", "direct-or-csr", "panel-byte", "lut4", "lut8",
	"expand", "split", "mix", "work", "axis", "axis-work", "axis-go",
}

func PrepareAxis(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(AxisNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 8 {
		return PrepareDigit(id, a, m, k)
	}
	if id < 10 {
		return PrepareDigit(id+2, a, m, k)
	}
	return indexpanel.PackAxis(a, m, k, indexpanel.AxisMode(id-9))
}
