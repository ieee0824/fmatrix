//go:build arm.6 && armprobe && tilesprobe && biasprobe && !zeroprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

var checkedTiles bool

// Check the actual assembly on data not restricted to the timed corpus.
// This runs in the QEMU counting guest only, before either timer starts.
func CheckTilesARM() bool {
	if checkedTiles {
		return true
	}
	const shapes = 0xe4e4e4e4 // all four shapes in each successive four bytes
	var base [16]byte
	var sample [16 * 256]byte
	for j := range base {
		base[j] = byte(37 * j)
		for i := range 256 {
			sample[16*i+j] = byte(i) ^ base[j]
		}
	}
	desc := tileDesc(base, shapes)
	n := tileEncodeGo(sample[:], &desc, nil, true)
	if n != tileEncode(sample[:], &desc, nil, false) {
		return false
	}
	x := make([]byte, n+2)
	y := make([]byte, n)
	x[0], x[n+1] = 11, 73
	if tileEncodeGo(sample[:], &desc, y, true) != n || tileEncode(sample[:], &desc, x[1:n+1], false) != n ||
		x[0] != 11 || x[n+1] != 73 {
		return false
	}
	for i, v := range y {
		if x[i+1] != v {
			return false
		}
	}

	var raw [128]uint32
	b := unsafe.Slice((*int8)(unsafe.Pointer(&raw[0])), 512)
	for j := range raw {
		raw[j] = 0x00007f80 | uint32(j)<<16 | uint32(255-j)<<24
	}
	var a [tileWords + 4]uint32
	start := 2
	if uintptr(unsafe.Pointer(&a[0]))&7 != 0 {
		start = 1
	}
	w := a[start : start+tileWords]
	var table [tileWords]uint32
	const m = 53
	var want [4 * m]int32
	var out [4*m + 2]int32
	for _, height := range []int{m - 1, m} {
		size := tileHeader + height + height*(height-1)/2
		original := make([]byte, size)
		copy(original, base[:])
		binary.LittleEndian.PutUint32(original[16:], shapes)
		at := tileHeader
		for i := range height {
			original[at] = byte(i)
			at++
			for j := range i {
				original[at] = byte(1 + ((37*i + 11*j) % 252))
				at++
			}
		}
		original[at-1] = 252
		for _, mode := range [...]TileMode{TileChoose, TilePaired, TileAhead, TileOffsets} {
			p := Tiles{data: original, m: height, mode: TileChoose}
			p.tilesGo(want[:4*height], b, table[:])
			p.mode = mode
			if mode >= TilePaired {
				tileReorder(&p)
			}
			for j := range a {
				a[j] = 0xbaddad00
			}
			for j := range out {
				out[j] = -123456
			}
			if !p.tilesNative(out[1:4*height+1], b, w) ||
				a[start-1] != 0xbaddad00 || a[start+tileWords] != 0xbaddad00 ||
				out[0] != -123456 || out[4*height+1] != -123456 {
				return false
			}
			for j, v := range table {
				if w[j] != v {
					return false
				}
			}
			for j, v := range want[:4*height] {
				if out[j+1] != v {
					return false
				}
			}
		}
	}
	checkedTiles = true
	return true
}
