//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && recutprobe))

package method4

import "fmatrix/internal/indexpanel"

var RecutNames = [...]string{
	"dense", "ones-or-csr", "direct", "panel-byte", "lut4", "lut8",
	"unit-many", "unit-two", "raw", "once", "many", "low3", "page", "go2", "pair2", "pair3",
}

func PrepareRecut(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RecutNames) || m <= 0 || k < 1 || k > 128 || len(a)%k != 0 || len(a)/k != m {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		if k == 128 {
			return PrepareCut(id, a, m, k)
		}
		switch id {
		case 0, 1:
			return Prepare(RecutNames[id], a, m, k)
		case 2:
			return indexpanel.PackDirect(a, m, k)
		case 3:
			return indexpanel.Pack(a, m, k, indexpanel.Bytes)
		case 4, 5:
			return indexpanel.PackBinaryLUT(a, m, k, 4*(id-3))
		}
	}
	options := [...]indexpanel.RecutMode{
		indexpanel.RecutUnitMany, indexpanel.RecutUnitTwo, indexpanel.RecutRaw, indexpanel.RecutOnce,
		indexpanel.RecutMany, indexpanel.RecutThreeHits, indexpanel.RecutPage, indexpanel.RecutTwoGo,
		indexpanel.RecutTwo, indexpanel.RecutThree,
	}
	return indexpanel.PackRecut(a, m, k, options[id-6])
}
