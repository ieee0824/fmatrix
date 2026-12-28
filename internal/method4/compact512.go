//go:build arm.6 && armprobe && compact512probe && positionprobe && pairs512probe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var Compact512Names = [...]string{"dense", "index", "word4", "word-rot", "sized", "choose", "bridge", "serial", "half", "top", "batch", "ahead", "fast-serial", "fast-half", "fast-top", "fast-ahead"}

func PrepareCompact512(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(Compact512Names) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	prior := [...]int{0, 1, 2, 3, 4, 5, 6, 11, 12, 14, 17}
	if id < len(prior) {
		return PreparePairs512(prior[id], a, m, k, recipes)
	}
	if id == 11 {
		return PreparePosition(13, a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	hint := int(binary.LittleEndian.Uint32(recipes[4:]))
	n := int(binary.LittleEndian.Uint16(recipes[8:]))
	if n > 256 {
		return nil, indexpanel.ErrShape
	}
	extra := recipes[10 : 10+2*n]
	if id == 15 {
		return indexpanel.PackCompactAhead512(a, m, k, r, extra, hint)
	}
	modes := [...]indexpanel.Pairs512Mode{indexpanel.PairsSerial, indexpanel.PairsHalf, indexpanel.PairsBatch}
	return indexpanel.PackCompact512(a, m, k, modes[id-12], r, extra, hint)
}
