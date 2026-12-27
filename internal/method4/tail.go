//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && tailprobe))

package method4

import "fmatrix/internal/indexpanel"

var TailNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "axis-fast", "radix", "radix-work",
	"ragged", "ragged-work", "tail", "tail-work", "tail-go",
}

func PrepareTail(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TailNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 9 {
		from := [...]int{0, 1, 2, 3, 5, 7, 8, 9, 10}
		return PrepareRagged(from[id], a, m, k)
	}
	mode := [...]indexpanel.RadixMode{indexpanel.RadixMin, indexpanel.RadixWork, indexpanel.RadixGo}
	return indexpanel.PackTail(a, m, k, mode[id-9])
}
