package flowcases

import (
	"math"
	"slices"
)

// An absent tuple has ID zero. When many rows have that ID, omit them
// and store the remaining row positions alongside their narrow IDs.
type dictionary struct {
	first, width int
	words        [][4]int64
	rows         []uint32
	id8          []uint8
	id16         []uint16
	id32         []uint32
}

func (p *Plan) packGroups(a []int64) {
	ids := make([]uint32, p.m)
	unique := make(map[[4]int64]uint32)
	for j := 0; j < p.k; j += 4 {
		clear(unique)
		g := dictionary{first: j, width: min(4, p.k-j)}
		active := 0
		for i := range p.m {
			var row [4]int64
			copy(row[:], a[i*p.k+j:][:g.width])
			if row == [4]int64{} {
				ids[i] = 0
				continue
			}
			id := unique[row]
			if id == 0 {
				g.words = append(g.words, row)
				id = uint32(len(g.words))
				unique[row] = id
			}
			ids[i] = id
			active++
		}
		if active == 0 {
			continue
		}
		g.words = slices.Clone(g.words)
		p.peak = max(p.peak, 1+len(g.words)) // include the zero tuple
		size := uint64(1)
		if len(g.words) > math.MaxUint16 {
			size = 4
		} else if len(g.words) > math.MaxUint8 {
			size = 2
		}
		code := ids
		if uint64(active)*(4+size) < uint64(p.m)*size {
			g.rows = make([]uint32, 0, active)
			code = ids[:0]
			for i, id := range ids {
				if id != 0 {
					g.rows = append(g.rows, uint32(i))
					code = append(code, id)
				}
			}
		}
		switch size {
		case 1:
			g.id8 = make([]uint8, len(code))
			for i, id := range code {
				g.id8[i] = uint8(id)
			}
		case 2:
			g.id16 = make([]uint16, len(code))
			for i, id := range code {
				g.id16[i] = uint16(id)
			}
		default:
			g.id32 = slices.Clone(code)
		}
		p.groups = append(p.groups, g)
	}
	p.groups = slices.Clone(p.groups)
}

// Both tuple and input are zero-padded within the last short group.
// Bitwise OR tests for exact all-zero results, including modular zeros.
func (g *dictionary) evaluate(table, x []int64, n int) bool {
	var any int64
	if n == 1 {
		var b [4]int64
		copy(b[:], x)
		if b[0]|b[1]|b[2]|b[3] == 0 {
			return false
		}
		for i, a := range g.words {
			v := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
			table[i+1] = v
			any |= v
		}
		return any != 0
	}
	for h := range n {
		var b [4]int64
		for j := range g.width {
			b[j] = x[j*n+h]
		}
		for i, a := range g.words {
			v := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
			table[(i+1)*n+h] = v
			any |= v
		}
	}
	return any != 0
}

func emit[T uint8 | uint16 | uint32](y, table []int64, n int, ids []T, rows []uint32, add bool) {
	if n == 1 {
		switch {
		case rows != nil:
			for i, id := range ids {
				y[rows[i]] += table[id]
			}
		case add:
			for i, id := range ids {
				y[i] += table[id]
			}
		default:
			for i, id := range ids {
				y[i] = table[id]
			}
		}
		return
	}
	for i, id := range ids {
		r := i
		if rows != nil {
			r = int(rows[i])
		}
		dst, v := y[r*n:][:n], table[int(id)*n:][:n]
		if !add {
			copy(dst, v)
		} else if n == 4 {
			dst[0] += v[0]
			dst[1] += v[1]
			dst[2] += v[2]
			dst[3] += v[3]
		} else {
			for j, t := range v {
				dst[j] += t
			}
		}
	}
}

func (p *Plan) dictionary(y, x []int64, n int, work []int64) {
	if p.peak != 0 {
		clear(work[:n])
	}
	written := false
	for i := range p.groups {
		g := &p.groups[i]
		if !g.evaluate(work, x[g.first*n:][:g.width*n], n) {
			continue
		}
		// Only the first *surviving* group may initialize the result.
		// A dense code array writes even the implicit zero tuple.
		if !written && g.rows != nil {
			clear(y)
			written = true
		}
		switch {
		case g.id8 != nil:
			emit(y, work, n, g.id8, g.rows, written)
		case g.id16 != nil:
			emit(y, work, n, g.id16, g.rows, written)
		default:
			emit(y, work, n, g.id32, g.rows, written)
		}
		written = true
	}
	if !written {
		clear(y)
	}
}
