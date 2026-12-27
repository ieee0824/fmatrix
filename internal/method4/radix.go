//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && radixprobe))

package method4

import "fmatrix/internal/indexpanel"

var RadixNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "expand", "split", "mix", "work",
	"axis", "axis-work", "axis-fast", "radix", "radix-work", "radix-plain", "radix-go",
}

func PrepareRadix(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RadixNames) {
		return nil, indexpanel.ErrShape
	}
	switch {
	case id == 0:
		return PrepareAxis(0, a, m, k)
	case id == 1:
		return PrepareAxis(2, a, m, k)
	case id <= 9:
		return PrepareAxis(id+2, a, m, k)
	case id == 10:
		p, e := indexpanel.PackAxis(a, m, k, indexpanel.AxisMin)
		if e != nil {
			return nil, e
		}
		return (*indexpanel.FastAxisPlan)(p), nil
	default:
		return indexpanel.PackRadix(a, m, k, indexpanel.RadixMode(id-10))
	}
}
