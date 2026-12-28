//go:build arm.6 && armprobe && emitprobe && reclaimprobe && compact512probe && positionprobe && pairs512probe && threadprobe && reedprobe && claspprobe && ribbonprobe && sproutprobe && quadsprobe && !purego

package method4

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
)

var EmitNames = [...]string{"dense", "index", "word4", "sized", "bridge", "half", "fast-half", "fast-top", "top4", "pack-reuse", "expand", "single-a", "single-c", "fixed-a", "fixed-c", "drop-a", "drop-c", "advance-a", "advance-c", "global"}

// PrepareEmit checks the outer envelope, then validates only the selected
// schedule. Rows for the fixed-size controls use the identical old header.
func PrepareEmit(id int, a []int8, m, k int, recipes []byte) (Plan, error) {
	const base = arbor.Size * arbor.Choices
	if id < 0 || id >= len(EmitNames) || k != 128 || m < 1 || m > 16384 || len(recipes) < base+16 || len(recipes) > 4<<20 {
		return nil, indexpanel.ErrShape
	}
	controls := [...]int{0, 1, 2, 3, 4, 6, 7, 8, 16, 18}
	if id < len(controls) {
		return PrepareReclaim(controls[id], a, m, k, recipes[:base])
	}
	if id == 10 {
		return PrepareRibbon(13, a, m, k, recipes[:base])
	}
	r := (*arbor.Recipe)(recipes[arbor.Center*arbor.Size:])
	if id == 19 {
		n := int(binary.LittleEndian.Uint16(recipes[8:]))
		if n > 256 {
			return nil, indexpanel.ErrShape
		}
		hint := int(binary.LittleEndian.Uint32(recipes[4:]))
		return indexpanel.PackEmitGlobal(a, m, k, r, recipes[10:10+2*n], hint)
	}
	at := base + 16
	var packet []byte
	for i := range 4 {
		n := binary.LittleEndian.Uint32(recipes[base+i*4:])
		if n < 2 || n > uint32(len(recipes)-at) {
			return nil, indexpanel.ErrShape
		}
		if i == (id-11)/2 {
			packet = recipes[at : at+int(n)]
		}
		at += int(n)
	}
	if at != len(recipes) {
		return nil, indexpanel.ErrShape
	}
	return indexpanel.PackEmit(a, m, k, r, packet, (id-11)%2 == 1)
}
