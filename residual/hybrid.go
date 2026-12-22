package residual

import "math"

// Hybrid stores each right row either as contiguous float32s or as
// (column, value) pairs. It does not keep a view of the dense input.
type Hybrid struct {
	k, n   int
	rows   []rowRange
	dense  []float32
	sparse []entry
}

type entry struct {
	j uint32
	x float32
}
type rowRange struct{ start, end uint32 }

const contiguous = 1 << 31

// EncodeHybrid minimizes payload bytes per row between two encodings,
// favoring contiguous rows on a tie. It scans b twice. Row metadata
// costs eight bytes even for empty rows.
func EncodeHybrid(b []float32, k, n int) (*Hybrid, error) {
	if !size(k, n) || len(b) != k*n {
		return nil, ErrShape
	}
	h := &Hybrid{k: k, n: n, rows: make([]rowRange, k)}
	var d, s uint32
	for t := range k {
		var z uint32
		for _, v := range b[t*n : (t+1)*n] {
			u := math.Float32bits(v)
			if u == 1<<31 || u&0x7fffffff >= 0x7f800000 {
				return nil, ErrValue
			}
			if v != 0 {
				z++
			}
		}
		if 2*z >= uint32(n) {
			h.rows[t] = rowRange{d | contiguous, d + uint32(n)}
			d += uint32(n)
		} else {
			h.rows[t] = rowRange{s, s + z}
			s += z
		}
	}
	h.dense, h.sparse = make([]float32, d), make([]entry, s)
	for t, r := range h.rows {
		row := b[t*n : (t+1)*n]
		if r.start&contiguous != 0 {
			copy(h.dense[r.start&^contiguous:r.end], row)
		} else {
			p := r.start
			for j, v := range row {
				if v != 0 {
					h.sparse[p] = entry{uint32(j), v}
					p++
				}
			}
		}
	}
	return h, nil
}

// Bytes counts the retained arrays including the range index.
func (h *Hybrid) Bytes() int64 {
	return 8*(int64(len(h.rows))+int64(len(h.sparse))) + 4*int64(len(h.dense))
}

// Values counts stored scalar values, including zeros of dense rows.
func (h *Hybrid) Values() int { return len(h.sparse) + len(h.dense) }

// Weights returns the scalar products required by each row of B when
// multiplied by one nonzero of a left residual. Pass to WeightedLeft.
func (h *Hybrid) Weights() []uint32 {
	w := make([]uint32, h.k)
	for t, r := range h.rows {
		w[t] = r.end - (r.start &^ contiguous)
	}
	return w
}

// Products returns the actual scalar multiply count, including zeros
// in contiguous rows.
func (h *Hybrid) Products(l Left) int64 {
	if h.k != l.k {
		panic(ErrShape)
	}
	var cost int64
	for _, t := range l.data.index {
		r := h.rows[t]
		cost += int64(r.end - (r.start &^ contiguous))
	}
	return cost
}

// Unpack writes the original k by n matrix to b.
func (h *Hybrid) Unpack(b []float32) {
	if len(b) != h.k*h.n {
		panic(ErrShape)
	}
	for t, r := range h.rows {
		row := b[t*h.n : (t+1)*h.n]
		if r.start&contiguous != 0 {
			copy(row, h.dense[r.start&^contiguous:r.end])
		} else {
			clear(row)
			for _, e := range h.sparse[r.start:r.end] {
				row[e.j] = e.x
			}
		}
	}
}

// ProductGrid certifies an exact product on the stated grid. For each
// inner coordinate the largest value in its right row suffices, because
// there are no references between columns.
func (h *Hybrid) ProductGrid(l Left) Grid {
	if h.k != l.k {
		panic(ErrShape)
	}
	mass := make([]Grid, h.k)
	for i, t := range l.data.index {
		mass[t].term(l.data.value[i])
	}
	return h.grid(mass)
}

func (h *Hybrid) grid(mass []Grid) Grid {
	var total Grid
	for t, r := range h.rows {
		x := mass[t]
		if x.Units == 0 {
			continue
		}
		var y Grid
		if r.start&contiguous != 0 {
			for _, v := range h.dense[r.start&^contiguous : r.end] {
				y.maximum(v)
			}
		} else {
			for _, e := range h.sparse[r.start:r.end] {
				y.maximum(e.x)
			}
		}
		total.add(x.Units*y.Units, x.Exponent+y.Exponent)
	}
	return total
}

// Mul multiplies a compressed left operand by this right operand,
// writing every output into c. It uses no additional storage.
func (h *Hybrid) Mul(c []float32, l Left) {
	n := h.n
	if l.k != h.k || !size(l.m, n) || len(c) != l.m*n {
		panic(ErrShape)
	}
	s := &l.data
	for pos := range l.m {
		i := s.vertex(pos)
		row := c[i*n : (i+1)*n]
		a, end, link := s.offset[i], s.offset[i+1], s.parent[i]
		if a == end {
			fill(row, parentRow(c, n, link), 0, n, 0, link < 0)
			continue
		}
		if a+1 == end && link > 0 {
			r := h.rows[s.index[a]]
			if r.start&contiguous != 0 {
				update(row, parentRow(c, n, link), h.dense[r.start&^contiguous:r.end], s.value[a])
				continue
			}
		}
		clear(row)
		for ; a < end; a++ {
			r, x := h.rows[s.index[a]], s.value[a]
			if r.start&contiguous != 0 {
				update(row, row, h.dense[r.start&^contiguous:r.end], x)
			} else {
				for _, e := range h.sparse[r.start:r.end] {
					row[e.j] += float32(x * e.x)
				}
			}
		}
		restoreRow(c, i, n, link)
	}
}
