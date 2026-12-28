//go:build arm.6 && armprobe && narrowprobe && bytebookprobe && escapeprobe && fiveprobe && grayprobe && maskprobe && walkprobe && digit3probe && bookprobe && tritprobe && !purego

package method4

import (
	"encoding/binary"
	"fmatrix/internal/indexpanel"
)

var NarrowNames = [...]string{"dense", "csr", "raw", "ref2", "ref4", "mix2", "mix4", "tile2", "tile4", "skip2", "skip4", "walk2", "walk4", "delta2", "delta4", "tri2", "tri4", "tdual2", "tdual4", "byte2", "byte4", "bytedual2", "bytedual4", "escape", "escaperef", "five2", "five4"}

// Narrow consumes unchanged Book packets. Byte readers receive the same
// physical updates as the two-byte control and no prepacked row data.
func PrepareNarrow(id int, a []int8, m, k int, h []byte) (Plan, error) {
	const base = 16 * len(BookNames)
	if id < 0 || id >= len(NarrowNames) || m < 1 || m > 4096 || k != 128 || len(a) != 128*m || len(h) < base || len(h) > 1<<20 {
		return nil, indexpanel.ErrShape
	}
	switch {
	case id < 9:
		return PrepareGray(id, a, m, k, h)
	case id < 17:
		// Skip the two mask readers and the large-table walk.
		g := id + 2
		if id >= 13 {
			g++
		}
		return PrepareGray(g, a, m, k, h)
	case id < 19:
		return PrepareBook(id+1, a, m, k, h)
	case id < 23:
		p := h[16*(16+id-19):]
		size := int(binary.LittleEndian.Uint32(p))
		slots := int(binary.LittleEndian.Uint16(p[4:]))
		d := int(binary.LittleEndian.Uint16(p[6:]))
		off := int(binary.LittleEndian.Uint32(p[8:]))
		if d > 4096 || off < base || off > len(h)-4*d || binary.LittleEndian.Uint32(p[12:]) != 0 {
			return nil, indexpanel.ErrShape
		}
		return indexpanel.PackTritByteBook(a, m, k, id >= 21, slots, size, h[off:off+4*d])
	case id == 23:
		return indexpanel.PackTritEscape(a, m, k, nil)
	case id == 24:
		// ref2 supplies one proposed distance per original row.
		p := h[16*5:]
		off := int(binary.LittleEndian.Uint32(p[8:]))
		if binary.LittleEndian.Uint32(p[4:]) != 0 || off < base || off > len(h)-2*m || binary.LittleEndian.Uint32(p[12:]) != uint32(2*m) {
			return nil, indexpanel.ErrShape
		}
		return indexpanel.PackTritEscape(a, m, k, h[off:off+2*m])
	default:
		return indexpanel.PackTritFive(a, m, k, id == 25)
	}
}
