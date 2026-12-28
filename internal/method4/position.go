//go:build arm.6 && armprobe && positionprobe && pairs512probe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var PositionNames = [...]string{"dense", "word4", "sized", "bridge", "four", "oldtop", "serial", "half", "top", "join8", "rotate4", "rotate-old3", "rotate3", "ahead"}

func PreparePosition(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(PositionNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 2, 4, 6}
	if id < len(controls) {
		return PreparePairs512(controls[id], a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	before := int(binary.LittleEndian.Uint32(recipes))
	after := int(binary.LittleEndian.Uint32(recipes[4:]))
	n := int(binary.LittleEndian.Uint16(recipes[8:]))
	if n > 256 {
		return nil, indexpanel.ErrShape
	}
	modes := [...]indexpanel.Pairs512Mode{
		indexpanel.PairsFour, indexpanel.PairsOldTop, indexpanel.PairsSerial, indexpanel.PairsHalf, indexpanel.PairsTop, indexpanel.PairsJoin,
		indexpanel.PairsFour, indexpanel.PairsOldTop, indexpanel.PairsTop, indexpanel.PairsSerial,
	}
	return indexpanel.PackPosition512(a, m, k, r, recipes[10:10+2*n], before, after, modes[id-len(controls)], id >= 10)
}
