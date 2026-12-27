//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && listcutprobe))

package method4

import "fmatrix/internal/indexpanel"

var ListCutNames = [...]string{
	"unit-many", "unit-two", "many", "low3", "pair2", "pair3",
	"bits-unit-many", "bits-unit-two", "bits-many", "bits-low3", "bits-pair2", "bits-pair3",
	"list-unit-many", "list-unit-two", "list-many", "list-low3", "list-pair2", "list-pair3",
}

func PrepareListCut(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ListCutNames) {
		return nil, indexpanel.ErrShape
	}
	if id < len(CompactCutNames) {
		return PrepareCompactCut(id, a, m, k)
	}
	options := [...]indexpanel.RecutMode{indexpanel.RecutUnitMany, indexpanel.RecutUnitTwo, indexpanel.RecutMany, indexpanel.RecutThreeHits, indexpanel.RecutTwo, indexpanel.RecutThree}
	return indexpanel.PackRecutLists(a, m, k, options[id-len(CompactCutNames)])
}
