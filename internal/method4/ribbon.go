//go:build arm.6 && armprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var RibbonNames = [...]string{"dense", "index", "word4", "word-rot", "early", "sized", "choose", "plain", "single", "lines", "repeat", "together", "cross", "expand", "greedy"}

func PrepareRibbon(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(RibbonNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 3, 4, 13, 6}
	if id < len(controls) {
		return PrepareSprout(controls[id], a, m, k, recipes)
	}
	return indexpanel.PackRibbon(a, m, k, indexpanel.RibbonMode(id-len(controls)), (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:]), int(binary.LittleEndian.Uint32(recipes)))
}
