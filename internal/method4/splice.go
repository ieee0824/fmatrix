//go:build arm.6 && armprobe && spliceprobe && tritprobe && !purego

package method4

import (
	"encoding/binary"
	"fmatrix/internal/indexpanel"
)

var SpliceNames = [...]string{"dense", "csr", "straight", "unique", "step2", "step4", "path2", "path4", "join2", "join4", "fold2", "fold4", "fwd2", "fwd4", "turn2", "turn4", "flat2", "flat4", "mix2", "mix4"}

func PrepareSplice(id int, a []int8, m, k int, h []byte) (Plan, error) {
	if id < 0 || id >= len(SpliceNames) || k != 128 || m < 1 || m > 4096 || len(h) != 80+36*m {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return Prepare(SpliceNames[id], a, m, k)
	}
	size := int(binary.LittleEndian.Uint32(h[4*id:]))
	off := 80 + (id-2)*2*m
	// All 2 KiB plans issue the same route instructions. All 4 KiB
	// plans likewise, including alternate orders and reversed blocks.
	mode := indexpanel.TritPath2
	if id >= 4 && id%2 == 1 {
		mode = indexpanel.TritPath4
	}
	return indexpanel.PackTrit(a, m, k, mode, size, h[off:off+2*m])
}
