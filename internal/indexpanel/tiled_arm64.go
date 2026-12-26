//go:build !purego

package indexpanel

import "unsafe"

//go:noescape
func columnRows(dst *int32, table *int8, codes *byte, desc *panel, blocks, count, wide int)

//go:noescape
func narrowRows(dst *int32, table *int8, codes *byte, desc *panel, blocks, count, wide int)

type Layout uint8

const (
	Overlap    Layout = iota // ordinary interleaved RHS, last 32 rows may overlap
	Transposed               // four consecutive 16-byte vectors per panel
	Narrow                   // omit the per-slot wide load path
)

type tiled struct {
	p      *Plan
	order  []byte
	layout Layout
}

// shiftTail reuses the last padded tile for the last 32 valid rows. No
// additional selectors, work buffers or partial stores are required.
func shiftTail(p *Plan) {
	tail := p.m % 32
	if tail == 0 || p.m < 32 {
		return
	}
	s := 16 * p.Slots()
	at := (p.m / 32) * s
	for j := at; j < at+s; j += 16 {
		var full [16]byte
		for lane := range 32 {
			offset, n := j-s, lane+tail
			if n >= 32 {
				offset, n = j, n-32
			}
			v := p.index[offset+n%16] >> uint(4*(n/16))
			full[lane%16] |= (v & 15) << uint(4*(lane/16))
		}
		copy(p.index[j:j+16], full[:])
	}
}

// PackTiled uses the same search as PackSpread. It leaves the direct
// fallback and the scalar case (m<32) untouched.
func PackTiled(cols []byte, m, k, d int, layout Layout) (Product, Preparation, error) {
	if layout > Narrow {
		return nil, Preparation{}, ErrShape
	}
	q, stats, err := PackSpread(cols, m, k, d)
	if err != nil || m < 32 {
		return q, stats, err
	}
	var x tiled
	switch v := q.(type) {
	case *Plan:
		x.p = v
	case *placed:
		x.p, x.order = v.p, v.order
	default:
		return q, stats, nil
	}
	x.layout = layout
	shiftTail(x.p)
	return &x, stats, nil
}

func (x *tiled) Bytes() int    { return x.p.Bytes() + len(x.order) }
func (x *tiled) WorkLen4() int { return x.p.WorkLen4() }

func (x *tiled) blocks(dst []int32, table []int8, index []byte, count int) {
	n := len(x.p.panels)
	switch x.layout {
	case Transposed:
		columnRows(&dst[0], &table[0], &index[0], &x.p.panels[0], count, n, 0)
	case Narrow:
		narrowRows(&dst[0], &table[0], &index[0], &x.p.panels[0], count, n, 0)
	default:
		tableRows(&dst[0], &table[0], &index[0], &x.p.panels[0], count, n, 0)
	}
}

func (x *tiled) Mul4(dst []int32, b []int8, work []uint32) error {
	if x == nil || x.p == nil || len(dst) != 4*x.p.m || len(b) != 4*x.p.k || len(work) < x.WorkLen4() {
		return ErrShape
	}
	p := x.p
	table := unsafe.Slice((*int8)(unsafe.Pointer(&work[0])), 4*p.WorkLen4())
	at := 0
	for n, bin := range p.panels {
		w := int(bin.width)
		row := table[n*64 : (n+1)*64]
		if x.layout == Overlap {
			if len(x.order) == 0 {
				copy(row, b[4*at:4*(at+w)])
			} else {
				for j, c := range x.order[at : at+w] {
					i := 4 * int(c)
					copy(row[4*j:4*j+4], b[i:i+4])
				}
			}
			clear(row[4*w:])
		} else {
			if w < 16 {
				clear(row)
			}
			for j := range w {
				src := at + j
				if len(x.order) != 0 {
					src = int(x.order[src])
				}
				v := b[4*src : 4*src+4]
				row[j], row[16+j], row[32+j], row[48+j] = v[0], v[1], v[2], v[3]
			}
		}
		at += w
	}
	x.blocks(dst, table, p.index, p.m/32)
	if p.m%32 != 0 {
		// The overlap writes identical answers to the same locations.
		x.blocks(dst[4*(p.m-32):], table, p.index[len(p.index)-16*p.Slots():], 1)
	}
	return nil
}
