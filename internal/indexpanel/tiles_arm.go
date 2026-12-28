//go:build arm.6 && armprobe && tilesprobe && biasprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func tilesCountARM(rows *byte, desc, codes *uint32, m int) int

//go:noescape
func tilesEncodeARM(dst, rows *byte, desc, codes *uint32, m int) int

//go:noescape
func tilesTableARM(w *uint32, b *int8, flip *byte, shapes uint32)

//go:noescape
func tilesPairedARM(dst *int32, head *byte, w *uint32, size int)

//go:noescape
func tilesAheadARM(dst *int32, head *byte, w *uint32, size int)

//go:noescape
func tilesOffsetsARM(dst *int32, head *byte, w *uint32, size int)

func tileEncode(rows []byte, d *[32]uint32, out []byte, scalar bool) int {
	if scalar {
		return tileEncodeGo(rows, d, out, true)
	}
	if out == nil {
		return tilesCountARM(&rows[0], &d[0], &tileCodes[0], len(rows)/16)
	}
	return tilesEncodeARM(&out[0], &rows[0], &d[0], &tileCodes[0], len(rows)/16)
}

func (p *Tiles) tilesNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&1 != 0 {
		return false
	}
	table := &w[0]
	rows := p.data[tileHeader+p.pad:]
	tilesTableARM(table, &b[0], &p.data[0], binary.LittleEndian.Uint32(p.data[16:]))
	switch p.mode {
	case TilePaired:
		tilesPairedARM(&dst[0], &rows[0], table, len(rows))
	case TileAhead:
		tilesAheadARM(&dst[0], &rows[0], table, len(rows))
	case TileOffsets:
		tilesOffsetsARM(&dst[0], &rows[0], table, len(rows))
	default:
		biasEarlyARM(&dst[0], &rows[0], table, table, p.m)
	}
	return true
}
