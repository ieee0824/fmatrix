package indexpanel

import (
	"math"
	"unsafe"
)

// Mul4 overwrites dst with A*B. WorkLen4 reports uint32 words. The
// destination, right operand and scratch must not overlap.
func (p *Plan) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(work) < p.WorkLen4() {
		return ErrShape
	}
	if p.maxOnes == 0 {
		clear(dst)
		return nil
	}
	// The final lane of every short panel is explicitly zero, even when
	// the caller reuses dirty scratch from another multiplication.
	table := unsafe.Slice((*int8)(unsafe.Pointer(&work[0])), 4*p.WorkLen4())
	src := 0
	for i, part := range p.panels {
		row := table[64*i : 64*(i+1)]
		n := 4 * int(part.width)
		copy(row, b[src:src+n])
		clear(row[n:])
		src += n
	}
	done := 0
	if p.maxOnes <= 256 && p.m >= 32 {
		done = mulBlocks(dst, table, p.index, p.panels, p.m/32, p.wide)
	}
	if done < p.m {
		p.scalar(dst, table, done)
	}
	return nil
}

func (p *Plan) scalar(dst []int32, table []int8, from int) {
	step := 16
	if p.wide {
		step = 32
	}
	stride := p.Slots() * step
	for i := from; i < p.m; i++ {
		var sum [4]int32
		at := (i/32)*stride + i%step
		shift := uint(4 * ((i % 32) / step))
		for j, part := range p.panels {
			for range part.slots {
				idx := (p.index[at] >> shift) & 15
				pos := 64*j + 4*int(idx)
				for lane := range sum {
					sum[lane] += int32(table[pos+lane])
				}
				at += step
			}
		}
		copy(dst[4*i:], sum[:])
	}
}

// Direct8 is an independent control for row-regular binary matrices with
// at most 256 columns. It omits both the values and the row pointers.
type Direct8 struct {
	m, k, degree int
	columns      []byte
}

func PackDirect(a []int8, m, k int) (*Direct8, error) {
	if m <= 0 || k <= 0 || k > 256 || m > len(a)/k || m*k != len(a) || m > math.MaxInt/4 {
		return nil, ErrShape
	}
	d := 0
	for _, v := range a[:k] {
		if uint8(v) > 1 {
			return nil, ErrShape
		}
		d += int(v)
	}
	p := &Direct8{m: m, k: k, degree: d, columns: make([]byte, m*d)}
	for i := range m {
		at := 0
		for j, v := range a[i*k : (i+1)*k] {
			if v == 0 {
				continue
			}
			if v != 1 || at >= d {
				return nil, ErrShape
			}
			p.columns[i*d+at] = byte(j)
			at++
		}
		if at != d {
			return nil, ErrShape
		}
	}
	return p, nil
}

func (p *Direct8) Bytes() int    { return len(p.columns) }
func (p *Direct8) WorkLen4() int { return 0 }

func (p *Direct8) Mul4(dst []int32, b []int8, _ []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	if p.degree == 0 {
		clear(dst)
		return nil
	}
	if directRows(dst, b, p.columns, p.m, p.degree) {
		return nil
	}
	for i := range p.m {
		var sum [4]int32
		for _, c := range p.columns[i*p.degree : (i+1)*p.degree] {
			for j := range sum {
				sum[j] += int32(b[4*int(c)+j])
			}
		}
		copy(dst[4*i:], sum[:])
	}
	return nil
}
