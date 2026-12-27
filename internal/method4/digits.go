//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && digitprobe))

package method4

import "fmatrix/internal/indexpanel"

var DigitNames = [...]string{
	"dense", "ones-or-csr", "direct-or-csr", "panel-byte", "lut4", "lut8",
	"expand", "split", "reset", "step", "mix", "work", "work-go",
}

func PrepareDigit(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(DigitNames) || m < 1 || k < 1 || k > 128 || len(a)%k != 0 || len(a)/k != m {
		return nil, indexpanel.ErrShape
	}
	switch {
	case id == 2:
		if direct, err := indexpanel.PackDirect(a, m, k); err == nil {
			return direct, nil
		}
		return Prepare("ones-or-csr", a, m, k)
	case id < 6:
		return PrepareRecut(id, a, m, k)
	case id == 6:
		return indexpanel.PackCartesian(a, m, k, indexpanel.CartesianExpand)
	case id == 7:
		return indexpanel.PackCartesian(a, m, k, indexpanel.CartesianSplit)
	default:
		return indexpanel.PackDigits(a, m, k, indexpanel.DigitMode(id-7))
	}
}
