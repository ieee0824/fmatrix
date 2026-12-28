//go:build arm.6 && armprobe && pairs512probe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var Pairs512Names = [...]string{"dense", "index", "word4", "word-rot", "sized", "choose", "bridge", "four", "old3", "empty3", "oldtop", "serial", "half", "triple", "top", "join8", "save8", "batch"}

func PreparePairs512(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(Pairs512Names) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 3, 4, 5, 12}
	if id < len(controls) {
		return PrepareThread(controls[id], a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	before := int(binary.LittleEndian.Uint32(recipes))
	after := int(binary.LittleEndian.Uint32(recipes[4:]))
	n := int(binary.LittleEndian.Uint16(recipes[8:]))
	if n > 256 {
		return nil, indexpanel.ErrShape
	}
	return indexpanel.PackPairs512(a, m, k, indexpanel.Pairs512Mode(id-len(controls)), r, recipes[10:10+2*n], before, after)
}
