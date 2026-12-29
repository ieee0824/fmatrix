//go:build arm.6 && armprobe && shift48probe && trifoldprobe && signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Shift48Names = [...]string{"lane1", "lane2", "lane4", "tri21", "shift48", "chain48", "copychain", "go48"}

func PrepareShift48(id int, a []int8, m, k int) (Plan, error) {
	switch id {
	case 0, 1:
		return PrepareTrifold(7+id, a, m, k)
	case 2:
		return PrepareTrifold(2, a, m, k)
	case 3:
		return PrepareTrifold(5, a, m, k)
	case 4:
		return indexpanel.PackSignShift48(a, m, k)
	case 5, 6:
		return indexpanel.PackSignChain48(a, m, k)
	case 7:
		return indexpanel.PackSignShift48Go(a, m, k)
	}
	return nil, indexpanel.ErrShape
}
