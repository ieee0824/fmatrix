//go:build arm.6 && armprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && !purego

package method4

import (
	"encoding/binary"
	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var SproutNames = [...]string{"dense", "index", "word4", "word-rot", "early", "jump", "choose", "tile-jump", "scalar", "stripe", "block", "sweep", "twice", "sized"}

func PrepareSprout(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(SproutNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 3, 5, 9, 11, 12}
	if id < len(controls) {
		return PrepareQuads(controls[id], a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	mode := indexpanel.SproutMode(id - len(controls))
	hint := 0
	if mode == indexpanel.SproutSized {
		hint = int(binary.LittleEndian.Uint32(recipes))
	}
	return indexpanel.PackSprout(a, m, k, mode, r, hint)
}
