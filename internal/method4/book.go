//go:build arm.6 && armprobe && tritprobe && bookprobe && !purego

package method4

import (
	"encoding/binary"
	"fmatrix/internal/indexpanel"
)

var BookNames = [...]string{"dense", "csr", "raw", "split", "half", "ref2", "ref4", "mix2", "mix4", "plain2", "plain4", "pdual2", "pdual4", "lut2", "lut4", "lut4dual", "tile2", "tile4", "tdual2", "tdual4"}

func PrepareBook(id int, a []int8, m, k int, h []byte) (Plan, error) {
	const base = 16 * len(BookNames)
	if id < 0 || id >= len(BookNames) || k != 128 || m < 1 || m > 4096 || len(h) < base || len(h) > 1<<20 {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return Prepare(BookNames[id], a, m, k)
	}
	p := h[16*id:]
	size := int(binary.LittleEndian.Uint32(p))
	slots := int(binary.LittleEndian.Uint16(p[4:]))
	d := int(binary.LittleEndian.Uint16(p[6:]))
	off := int(binary.LittleEndian.Uint32(p[8:]))
	n := int(binary.LittleEndian.Uint32(p[12:]))
	if d > 4096 || off < base || off > len(h)-4*d || n < 0 || n > len(h)-off-4*d {
		return nil, indexpanel.ErrShape
	}
	program, hints := h[off:off+4*d], h[off+4*d:off+4*d+n]
	if id < 9 {
		kinds := [...]indexpanel.TritMode{indexpanel.TritRaw, indexpanel.TritSplit, indexpanel.TritHalf, indexpanel.TritRef2, indexpanel.TritRef4, indexpanel.TritPath2, indexpanel.TritPath4}
		if d != 0 || slots != 0 {
			return nil, indexpanel.ErrShape
		}
		return indexpanel.PackTrit(a, m, k, kinds[id-2], size, hints)
	}
	kind := indexpanel.BookBasis
	if id >= 16 {
		kind = indexpanel.BookTile
	} else if id >= 13 {
		kind = indexpanel.BookLUT
	}
	dual := id == 11 || id == 12 || id == 15 || id >= 18
	return indexpanel.PackTritBook(a, m, k, kind, dual, slots, size, program, hints)
}
