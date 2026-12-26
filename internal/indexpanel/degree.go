//go:build !armprobe || holesprobe || quickprobe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// PackActiveDense keeps the same dense kernel as PackUnionDense without
// the live-column limit needed to fit one mask in 32 bits.
func PackActiveDense(cols []byte, m, k, d int) (*UnionDense, error) {
	active, index, err := activeMap(cols, m, k, d, 256)
	if err != nil || m > math.MaxInt/len(active) {
		return nil, ErrShape
	}
	return activeDense(cols, m, k, d, active, &index)
}

// Degree5 keeps five bytes per row for 33 to 41 live columns. Unlike
// Projection it uses only the already known constant row degree.
type Degree5 struct {
	m, k, g       int
	active, masks []byte
}

// PackDegree16 uses the original four-byte Pivot for <=32 live columns,
// and a five-byte scan up to 41. In both cases the last live bit drops.
func PackDegree16(cols []byte, m, k, g int) (Product, error) {
	if g < 3 || g > 5 {
		return nil, ErrShape
	}
	active, index, err := activeMap(cols, m, k, 16, 41)
	if err != nil {
		return nil, err
	}
	n := len(active)
	if n <= 32 {
		return pivotFromMask(mappedUnion(cols, m, k, 16, g, active, &index), 16, Pivot8), nil
	}
	p := &Degree5{m: m, k: k, g: g, active: active, masks: make([]byte, 5*m)}
	var bit [256]uint64
	for i, j := range active[:n-1] {
		bit[j] = 1 << i
	}
	for i := range m {
		var x uint64
		for _, j := range cols[16*i : 16*(i+1)] {
			x |= bit[j]
		}
		binary.LittleEndian.PutUint32(p.masks[5*i:], uint32(x))
		p.masks[5*i+4] = byte(x >> 32)
	}
	return p, nil
}

func (p *Degree5) Bytes() int { return len(p.masks) + len(p.active) }
func (p *Degree5) WorkLen4() int {
	q, g := len(p.active)-1, p.g
	return 2 * ((g + q%g) << (q / g))
}
func (p *Degree5) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	return degreeScan(dst, b, w, p.active, p.masks, p.m, p.g, 5)
}

// The 24-bit and 40-bit controls differ only in left record width.
func degreeScan(dst []int32, b []int8, w []uint32, active, masks []byte, m, g, stride int) error {
	q := len(active) - 1
	var starts, widths [5]int
	a := 4 * int(active[q])
	at, base := 0, 0
	native := degreeBlocks(b, w, q, g, stride)
	for j := range g {
		width, bias := (q+j)/g, 0
		if j == g-1 {
			bias = 16
		}
		if native {
			pivotBlock(&w[2*base], &b[0], &active[at], width, &b[a], bias)
		} else {
			pivotBlockGo(w, b, active[at:at+width], base, a, bias)
		}
		starts[j], widths[j] = base, width
		at += width
		base += 1 << width
	}
	done := 0
	if native {
		done = pairedNative(dst, masks, w, m, q, g, 8*stride)
	}
	for i := done; i < m; i++ {
		mask := masks[stride*i : stride*(i+1)]
		x := uint64(mask[0]) | uint64(mask[1])<<8 | uint64(mask[2])<<16
		if stride == 5 {
			x |= uint64(binary.LittleEndian.Uint16(mask[3:])) << 24
		}
		var sum uint64
		for j := range g {
			idx := starts[j] + int(x&(1<<widths[j]-1))
			sum = roundAdd(sum, roundEntry(w, idx), false)
			x >>= widths[j]
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
