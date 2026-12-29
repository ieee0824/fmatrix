//go:build arm.6 && armprobe && signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var ReflectedNames = [...]string{"signs44", "rawpass", "lane4", "full16", "pair16", "fit16", "mirror16", "copy16"}

func PrepareReflected(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ReflectedNames) {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1:
		return PrepareBytePasses(id, a, m, k)
	case 2, 3:
		return PrepareBytePasses(id+2, a, m, k)
	case 4, 5:
		if id == 5 && m >= 512 {
			return PrepareBytePasses(6, a, m, k)
		}
		return PrepareBytePasses(9, a, m, k)
	default:
		return indexpanel.PackSignMirror(a, m, k)
	}
}
