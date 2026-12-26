//go:build !armprobe && !purego

package indexpanel

import (
	"math"
	"math/bits"
)

//go:noescape
func bandSelect(phase *uint32, cols *byte, seen *uint16, rows int) (ok bool)

//go:noescape
func bandEncode(dst *uint32, cols *byte, control *adjacentConstants, rows int, slots *byte)

//go:noescape
func bandFillWide(out *uint32, ext *int8, distances *byte, count int)

// PackRadiusVector stores each temporary orientation in its final
// 12-byte row. Its two passes do not allocate a separate row stream.
func PackRadiusVector(cols []byte, m, k, d int) (*Bands, error) {
	if m < 1 || m > math.MaxInt/32 || k != 128 || d != 16 || len(cols) != m*16 {
		return nil, ErrShape
	}
	p := &Bands{words: make([]uint32, 3*m)}
	var seen [32]uint16
	if !bandSelect(&p.words[0], &cols[0], &seen[0], m) {
		return nil, ErrShape
	}
	var used uint64
	for i := range 4 {
		var word uint16
		for _, v := range seen[8*i : 8*i+8] {
			word |= v
		}
		used |= uint64(word) << (16 * i)
	}
	var slots [64]byte
	p.ds = make([]byte, 0, bits.OnesCount64(used))
	for s := used; s != 0; s &= s - 1 {
		v := bits.TrailingZeros64(s) + 1
		slots[v] = byte(len(p.ds))
		p.ds = append(p.ds, byte(v))
	}
	bandEncode(&p.words[0], &cols[0], &adjacentControl, m, &slots[0])
	return p, nil
}
