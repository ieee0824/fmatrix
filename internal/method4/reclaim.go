//go:build arm.6 && armprobe && reclaimprobe && compact512probe && positionprobe && pairs512probe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var ReclaimNames = [...]string{"dense", "index", "word4", "sized", "bridge", "triple", "half", "fast-half", "fast-top", "four", "old3", "oldtop", "old4top", "reuse4", "reuse3", "top3", "top4", "pack-old", "pack-reuse"}

// Prefix metadata occupies spare bytes in the 1088-byte recipe frame.
// The full extra list and center stay at the old offsets, so large-table
// controls consume exactly the same pairs as in the earlier trials.
func PrepareReclaim(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	if id < 0 || id >= len(ReclaimNames) || k != 128 || len(recipes) != arbor.Size*arbor.Choices {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 4, 6, 13, 12}
	if id < len(controls) {
		return PreparePairs512(controls[id], a, m, k, recipes)
	}
	if id == 7 || id == 8 {
		return PrepareCompact512(id+6, a, m, k, recipes)
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	modes := [...]indexpanel.ReclaimMode{
		indexpanel.ReclaimFour, indexpanel.ReclaimThree, indexpanel.ReclaimTop3, indexpanel.ReclaimTop4,
		indexpanel.ReclaimFour, indexpanel.ReclaimThree, indexpanel.ReclaimTop3, indexpanel.ReclaimTop4,
		indexpanel.ReclaimPack, indexpanel.ReclaimPack,
	}
	mode := modes[id-9]
	if id < 13 || id == 17 {
		return indexpanel.PackReclaim(a, m, k, mode, r, nil, int(binary.LittleEndian.Uint32(recipes)))
	}
	n := int(binary.LittleEndian.Uint16(recipes[522:]))
	all := int(binary.LittleEndian.Uint16(recipes[8:]))
	if n > 254 || n > all || all > 256 {
		return nil, indexpanel.ErrShape
	}
	hint := int(binary.LittleEndian.Uint32(recipes[524:]))
	var xyz [254 * 3]byte
	for j := range n {
		xyz[3*j] = recipes[10+2*j] + 1
		xyz[3*j+1] = recipes[11+2*j] + 1
		xyz[3*j+2] = recipes[3*arbor.Size+j]
	}
	return indexpanel.PackReclaim(a, m, k, mode, r, xyz[:3*n], hint)
}
