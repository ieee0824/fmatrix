//go:build arm.6 && armprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var BytePassesNames = [...]string{"signs44", "rawpass", "join4", "go4", "lane4", "full16", "tail16", "split16", "front17", "pair16"}

func PrepareBytePasses(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(BytePassesNames) {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 3, 9, 13}
	if id < len(controls) {
		return PrepareLanes(controls[id], a, m, k)
	}
	return indexpanel.PackSignOctets(a, m, k, id-len(controls))
}
