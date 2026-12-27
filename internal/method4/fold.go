//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && foldprobe))

package method4

import "fmatrix/internal/indexpanel"

var FoldNames = [...]string{
	"radix", "fold", "screen", "radix-work", "fold-work", "screen-work",
}

func PrepareFold(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(FoldNames) {
		return nil, indexpanel.ErrShape
	}
	mode := indexpanel.RadixMin
	if id >= 3 {
		mode = indexpanel.RadixWork
	}
	switch id % 3 {
	case 0:
		return indexpanel.PackRadix(a, m, k, mode)
	case 1:
		return indexpanel.PackRadixFold(a, m, k, mode)
	default:
		return indexpanel.PackRadixScreen(a, m, k, mode)
	}
}
