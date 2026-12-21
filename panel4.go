package fmatrix

import (
	"encoding/binary"
	"math"
	"slices"
)

// AppendPiPanel4 appends the two operands in the consumption order of
// the Pi v26 VFP kernel. With compact=true each depth slab is encoded in
// independent, lossless records. One total A-byte count precedes the
// entire product. Otherwise both operands are raw little-endian
// floats. The second return value excludes the optional length word.
// On failure dst is unchanged.
func AppendPiPanel4(dst []byte, a, b []float32, m, k, n int, compact bool) ([]byte, int, bool) {
	if min(m, k, n) <= 0 || max(m, k, n) > 8192 || !shape(a, m, k) || !shape(b, k, n) {
		return dst, 0, false
	}
	left := panel4Side{a, m, k, k, 1}
	right := panel4Side{b, n, k, 1, n}
	start := len(dst)
	if compact {
		start += 4
	}
	sizeA, sizeB := left.bytes(compact), right.bytes(compact)
	end := start + sizeA + sizeB
	dst = slices.Grow(dst, end-len(dst))[:end]
	if compact {
		binary.LittleEndian.PutUint32(dst[start-4:], uint32(sizeA))
	}
	left.write(dst[start:start+sizeA], compact)
	right.write(dst[start+sizeA:], compact)
	return dst, sizeA, true
}

type panel4Side struct {
	x                           []float32
	outer, depth, lane, advance int
}

func (s panel4Side) bytes(compact bool) int {
	if !compact {
		return 4 * ((s.outer + 3) &^ 3) * ((s.depth + 1) &^ 1)
	}
	return s.write(nil, true)
}

// Keep at most one 64-value record. A 128-row block of A
// and a 256-column block of B always end at a record boundary.
// A partial last block is flushed before changing the depth slab.
func (s panel4Side) write(out []byte, compact bool) int {
	var buf [64]float32
	pos := 0
	for p := 0; p < s.depth; p += kr {
		d := min(kr, s.depth-p)
		even := (d + 1) &^ 1
		used := 0
		for i := 0; i < s.outer; i += 4 {
			width := min(4, s.outer-i)
			for l := 0; l < even; l++ {
				base := i*s.lane + (p+l)*s.advance
				if l == d {
					clear(buf[used : used+4])
				} else if width == 4 {
					buf[used] = s.x[base]
					buf[used+1] = s.x[base+s.lane]
					buf[used+2] = s.x[base+2*s.lane]
					buf[used+3] = s.x[base+3*s.lane]
				} else {
					clear(buf[used : used+4])
					for q := 0; q < width; q++ {
						buf[used+q] = s.x[base+q*s.lane]
					}
				}
				used += 4
				if used == 64 {
					pos = panel4Record(out, pos, buf[:64], compact)
					used = 0
				}
			}
		}
		if used > 0 {
			pos = panel4Record(out, pos, buf[:used], compact)
		}
	}
	return pos
}

func panel4Record(out []byte, pos int, values []float32, compact bool) int {
	if compact {
		return adaptiveRecord(out, pos, values)
	}
	for _, v := range values {
		binary.LittleEndian.PutUint32(out[pos:], math.Float32bits(v))
		pos += 4
	}
	return pos
}
