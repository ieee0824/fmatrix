//go:build arm.6 && armprobe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var ThreadNames = [...]string{"dense", "index", "word4", "word-rot", "sized", "choose", "cross", "greedy", "clasp", "reed-go", "reed", "thread", "bridge", "gap", "protect", "pair"}

func PrepareThread(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(ThreadNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 3, 5, 6, 12, 14}
	if id < len(controls) {
		return PrepareRibbon(controls[id], a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	hint := int(binary.LittleEndian.Uint32(recipes))
	switch id {
	case 8:
		return indexpanel.PackClasp(a, m, k, r, hint)
	case 9:
		return indexpanel.PackReedGo(a, m, k, r, hint)
	case 10:
		return indexpanel.PackReed(a, m, k, r, hint)
	case 11:
		return indexpanel.PackThread(a, m, k, r, hint)
	case 12:
		return indexpanel.PackThreadFast(a, m, k, r, hint)
	case 13:
		return indexpanel.PackThreadGap(a, m, k, r, hint)
	case 14:
		return indexpanel.PackThreadProtect(a, m, k, r, hint)
	default:
		return indexpanel.PackThreadPair(a, m, k, r, hint)
	}
}
