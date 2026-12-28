//go:build arm.6 && armprobe && transferprobe && unfoldprobe && emitprobe && reclaimprobe && compact512probe && positionprobe && pairs512probe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var TransferNames = [...]string{"dense", "index", "word4", "sized", "bridge", "expand", "bank", "round8", "round", "pad7", "pad", "fast-half", "fast-top", "global", "single-a", "fixed-a", "drop-a", "drop-c", "advance-a", "advance-c"}

// Keep the previous packing algorithms and scanners fixed. The same frame
// serves all controls. Only staged readers consume the appended programs.
func PrepareTransfer(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	const size = arbor.Size * arbor.Choices
	if id < 0 || id >= len(TransferNames) || len(recipes) < size+16 || len(recipes) > 4<<20 {
		return nil, indexpanel.ErrShape
	}
	first := [...]int{0, 1, 2, 4, 10, 8, 13, 15, 16, 18, 19}
	if id < len(first) {
		return PrepareUnfold(first[id], a, m, k, recipes[:size])
	}
	rest := [...]int{6, 7, 19, 11, 13, 15, 16, 17, 18}
	return PrepareEmit(rest[id-len(first)], a, m, k, recipes)
}
