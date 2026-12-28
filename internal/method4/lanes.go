//go:build arm.6 && armprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var LanesNames = [...]string{"signs44", "rawpass", "turn2", "join4", "planes4", "steppass", "go1", "go2", "goturn", "go4", "lane1", "lane2", "laneturn", "lane4"}

func PrepareLanes(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(LanesNames) {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 3, 7, 10, 1, 4}
	if id < len(controls) {
		return PrepareSeams(controls[id], a, m, k)
	}
	id -= len(controls)
	native := id >= 4
	switch id % 4 {
	case 0:
		return indexpanel.PackTritSignsLanes(a, m, k, native)
	case 1:
		return indexpanel.PackSignPassesLanes(a, m, k, native)
	case 2:
		return indexpanel.PackSignSeamsLanes(a, m, k, 2, native)
	default:
		return indexpanel.PackSignSeamsLanes(a, m, k, 5, native)
	}
}
