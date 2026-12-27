//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && raggedprobe))

package method4

import "fmatrix/internal/indexpanel"

var RaggedNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "axis", "axis-fast", "axis-work-fast",
	"radix", "radix-work", "ragged", "ragged-work", "ragged-go",
}

func PrepareRagged(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RaggedNames) {
		return nil, indexpanel.ErrShape
	}
	switch {
	case id < 4:
		return PrepareRadix(id, a, m, k)
	case id == 4:
		return PrepareRadix(8, a, m, k)
	case id <= 6:
		p, e := indexpanel.PackAxis(a, m, k, indexpanel.AxisMode(id-4))
		if e != nil {
			return nil, e
		}
		return (*indexpanel.FastAxisPlan)(p), nil
	case id <= 8:
		return indexpanel.PackRadix(a, m, k, indexpanel.RadixMode(id-6))
	default:
		return indexpanel.PackRagged(a, m, k, indexpanel.AxisMode(id-8))
	}
}
