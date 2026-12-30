//go:build arm.6 && armprobe && trifoldprobe && signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var TrifoldNames = [...]string{"signs44", "rawpass", "lane4", "full16", "mirror16", "tri21", "copy21", "lane1", "lane2"}

func PrepareTrifold(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(TrifoldNames) {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3:
		return PrepareReflected(id, a, m, k)
	case 4:
		return PrepareReflected(6, a, m, k)
	case 5, 6:
		return indexpanel.PackSignTrifold(a, m, k)
	default:
		return PrepareLanes(id+3, a, m, k)
	}
}
