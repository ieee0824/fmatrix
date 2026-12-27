//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && livecutprobe))

package method4

import "fmatrix/internal/indexpanel"

var LiveCutNames = [...]string{
	"dense", "ones-or-csr", "direct", "panel-byte", "lut4", "lut8",
	"unit-many", "unit-two", "many", "low3", "pair2", "pair3",
	"stage-unit-many", "stage-unit-two", "stage-many", "stage-low3", "stage-pair2", "stage-pair3",
	"live-unit-many", "live-unit-two", "live-many", "live-low3", "live-pair2", "live-pair3",
}

func PrepareLiveCut(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(LiveCutNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareRecut(id, a, m, k)
	}
	options := [...]indexpanel.RecutMode{indexpanel.RecutUnitMany, indexpanel.RecutUnitTwo, indexpanel.RecutMany, indexpanel.RecutThreeHits, indexpanel.RecutTwo, indexpanel.RecutThree}
	opt := options[(id-6)%len(options)]
	if id < 12 {
		return indexpanel.PackRecutLists(a, m, k, opt)
	}
	return indexpanel.PackLiveCut(a, m, k, opt, id >= 18)
}
