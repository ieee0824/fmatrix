//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && compactcutprobe))

package method4

import "fmatrix/internal/indexpanel"

// The builders in each pair must produce identical programs, including
// tie breaking, admission failures and the fallback representation.
var CompactCutNames = [...]string{
	"unit-many", "unit-two", "many", "low3", "pair2", "pair3",
	"bits-unit-many", "bits-unit-two", "bits-many", "bits-low3", "bits-pair2", "bits-pair3",
}

func PrepareCompactCut(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(CompactCutNames) {
		return nil, indexpanel.ErrShape
	}
	options := [...]indexpanel.RecutMode{indexpanel.RecutUnitMany, indexpanel.RecutUnitTwo, indexpanel.RecutMany, indexpanel.RecutThreeHits, indexpanel.RecutTwo, indexpanel.RecutThree}
	if id < len(options) {
		return indexpanel.PackRecut(a, m, k, options[id])
	}
	return indexpanel.PackRecutCompact(a, m, k, options[id-len(options)])
}
