//go:build arm.6 && armprobe && tritprobe && !purego

package method4

import (
	"encoding/binary"
	"fmatrix/internal/indexpanel"
)

var TritNames = [...]string{"dense", "csr", "raw", "split", "half", "wide", "ref-zero", "prev", "ref2", "ref4", "straight", "unique", "step2", "step4", "path2", "path4"}

func PrepareTrit(id int, a []int8, m, k int, h []byte) (Plan, error) {
	if id < 0 || id >= len(TritNames) || k != 128 || m < 1 || m > 4096 || len(h) != 64+18*m {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return Prepare(TritNames[id], a, m, k)
	}
	size := int(binary.LittleEndian.Uint32(h[4*id:]))
	var plan []byte
	if id >= 7 {
		off := 64 + (id-7)*2*m
		plan = h[off : off+2*m]
	}
	return indexpanel.PackTrit(a, m, k, indexpanel.TritMode(id-2), size, plan)
}
