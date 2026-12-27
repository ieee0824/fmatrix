//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && cartesianprobe))

package method4

import "fmatrix/internal/indexpanel"

var CartesianNames = [...]string{
	"dense", "ones-or-csr", "direct", "panel-byte", "lut4", "lut8",
	"live-unit-two", "live-pair2", "expand", "expand-go", "split", "split-go",
}

func PrepareCartesian(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(CartesianNames) {
		return nil, indexpanel.ErrShape
	}
	switch {
	case id < 6:
		return PrepareRecut(id, a, m, k)
	case id == 6:
		return indexpanel.PackLiveCut(a, m, k, indexpanel.RecutUnitTwo, true)
	case id == 7:
		return indexpanel.PackLiveCut(a, m, k, indexpanel.RecutTwo, true)
	default:
		return indexpanel.PackCartesian(a, m, k, indexpanel.CartesianMode(id-7))
	}
}
