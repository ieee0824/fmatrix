package main

import (
	"fmt"
	"slices"
	"unsafe"

	"fmatrix/factorgrid"
)

// repCounts separates the arithmetic in the representative product,
// rescaling, thin correction and materialization. products and adds
// include the corresponding local counts. Local negations are separate.
type repCounts struct {
	tableCounts
	local                         factorgrid.MergeFlowStats
	sx, sxy, centered, overlaps   uint64
	direct, correction, finalAdds uint64
	p, q, exceptions              int
	bitmapBytes, cacheBytes       uint64
	factorBytes, maskBytes        uint64
	localBytes, blockBytes        uint64
	correctionBytes               uint64
}

func (s repCounts) operations() uint64 {
	return s.products + s.adds + s.local.Negations
}

// These are explicit data-buffer sizes, not allocator or RSS peaks.
// blockBytes includes the grouped panels and one live plan/worker.
// correctionBytes includes the thin factors and streamed table.
// Neither includes A, B, the returned product, temporary compiler
// internals, the radix sorter scratch, stack frames or allocator rounding.
func repBytes[T any](x []T) uint64 {
	var t T
	return uint64(cap(x)) * uint64(unsafe.Sizeof(t))
}

func repGroupBytes(groups []group, n, width int) uint64 {
	// Groups reference a single n*width matrix and n sorted positions.
	return repBytes(groups) + 8*uint64(n*width) + uint64(n)*uint64(unsafe.Sizeof(int(0)))
}

// The two orientations use the same signed GCD convention. Unlike the
// original primitive control, either side may contain non-unit terms.
// Restrict the domain before taking absolute values, including MinInt64.
func repPrimitive(a []int64, n, r, block int, columns bool, s *repCounts) ([]group, []int64, bool, error) {
	data, scales := make([]int64, n*r), make([]int64, n)
	signs := true
	for i := range n {
		start, step := i*n+block*r, 1
		if columns {
			start, step = block*r*n+i, n
		}
		var g int64
		for j := range r {
			v := a[start+j*step]
			if v == 0 || v < -64 || v > 64 {
				return nil, nil, false, fmt.Errorf("representative control needs 1 <= |coefficient| <= 64")
			}
			if g == 1 {
				continue
			}
			if v < 0 {
				v = -v
			}
			for v != 0 {
				g, v = v, g%v
				s.remainders++
			}
		}
		if a[start] < 0 {
			g = -g
		}
		scales[i] = g
		for j := range r {
			v := a[start+j*step] / g
			data[i*r+j] = v
			signs = signs && (v == 1 || v == -1)
			s.divisions++
		}
	}
	groups, err := groupRows(data, n, r)
	return groups, scales, signs, err
}

func repLocal(left []group, r int) (*factorgrid.MergeFlowWorker, uint64, error) {
	a := make([]int64, len(left)*r)
	for i, g := range left {
		copy(a[i*r:], g.row)
	}
	p, err := factorgrid.CompileMergeFlow(a, len(left), r, factorgrid.MergeBalanced)
	if err != nil {
		return nil, 0, err
	}
	w := p.NewWorker()
	return w, p.RetainedBytes() + w.RetainedBytes(), nil
}

// A nil worker selects a literal dot product. If either operand consists
// of signs, its normalized first coefficient is +1.
func repColumn(dst []int64, left []group, h []int64, aSigns, bSigns bool, w *factorgrid.MergeFlowWorker, s *repCounts) error {
	if w != nil {
		v, err := w.Mul(dst, h, 1, factorgrid.FlowGuarded)
		if err != nil {
			return err
		}
		d := &s.local
		d.Products += v.Products
		d.Adds += v.Adds
		d.Negations += v.Negations
		d.Repairs += v.Repairs
		d.Inputs += v.Inputs
		d.Outputs += v.Outputs
		d.Leaves += v.Leaves
		d.Edges += v.Edges
		d.Pairs += v.Pairs
		d.Cancelled += v.Cancelled
		return nil
	}
	for i, g := range left {
		a, b := g.row, h
		if !aSigns && bSigns {
			a, b = b, a
		}
		var total int64
		if aSigns || bSigns {
			total = b[0]
			for j := 1; j < len(a); j++ {
				if a[j] < 0 {
					total -= b[j]
				} else {
					total += b[j]
				}
			}
		} else {
			total = a[0] * b[0]
			for j := 1; j < len(a); j++ {
				total += a[j] * b[j]
			}
			s.local.Products += uint64(len(a))
		}
		s.local.Adds += uint64(len(a) - 1)
		dst[i] = total
	}
	return nil
}

// The scale cache survives across blocks. A cached product is nonzero
// because the domain bound prevents overflow and no key contains zero.
type repPrefix struct {
	residual, x, product int64
	values               []int64
}

type repBank struct {
	right [129]uint8
	size  int
	keys  []repPrefix
}

func (b *repBank) index(y []int64) {
	for _, v := range y {
		if b.right[v+64] == 0 {
			b.size++
			b.right[v+64] = uint8(b.size)
		}
	}
}

func (b *repBank) prefix(residual, x int64, s *repCounts) *repPrefix {
	for i := range b.keys {
		row := &b.keys[i]
		if row.residual == residual && row.x == x {
			if len(row.values) < b.size {
				next := make([]int64, b.size)
				copy(next, row.values)
				row.values = next
			}
			return row
		}
	}
	b.keys = append(b.keys, repPrefix{residual, x, residual * x, make([]int64, b.size)})
	s.sx++
	return &b.keys[len(b.keys)-1]
}

func (b *repBank) bytes() uint64 {
	n := uint64(unsafe.Sizeof(*b)) + repBytes(b.keys)
	for _, row := range b.keys {
		n += repBytes(row.values)
	}
	return n
}

// The correction's right entries can exceed the [-64,64] radix range,
// in particular after transposition. Sort their exact integer vectors.
func repFold(columns [][]int64, n int) []group {
	e := len(columns)
	v := make([]int64, n*e)
	for j, col := range columns {
		for i, x := range col {
			v[i*e+j] = x
		}
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	row := func(i int) []int64 { return v[i*e:][:e] }
	slices.SortFunc(order, func(i, j int) int { return slices.Compare(row(i), row(j)) })
	var groups []group
	for lo := 0; lo < n; {
		key, hi := row(order[lo]), lo+1
		for hi < n && slices.Equal(key, row(order[hi])) {
			hi++
		}
		groups = append(groups, group{key, order[lo:hi]})
		lo = hi
	}
	return groups
}

// Count physical occurrences before deduplication. Scanning signed
// bins in increasing order breaks equal frequencies toward smaller keys.
func repModes(u [][]int64) ([]int64, []int64) {
	a, b := make([]int64, len(u)), make([]int64, len(u))
	for j, values := range u {
		var counts [129]int
		for _, v := range values {
			counts[v+64]++
		}
		first, second := -1, -1
		for key, f := range counts {
			if f == 0 {
				continue
			}
			if first < 0 || f > counts[first] {
				first, second = key, first
			} else if second < 0 || f > counts[second] {
				second = key
			}
		}
		if second < 0 {
			second = first
		}
		a[j], b[j] = int64(first-64), int64(second-64)
	}
	return a, b
}

type repException struct {
	row, col int
	value    int64
}

// Use one subset table and one correction column. No p by q array is
// stored. Direct evaluation remains available for small dictionaries
// and whenever a full mask table would exceed 4096 int64 values.
func repCorrect(out []int64, n int, us, vs [][]int64, s *repCounts) {
	e := len(us)
	if e == 0 {
		return
	}
	left, right := repFold(us, n), repFold(vs, n)
	s.p, s.q = len(left), len(right)
	s.offsetDots = uint64(s.p * s.q)
	s.direct = s.offsetDots * uint64(2*e-1)
	a, b := repModes(us)
	for _, g := range left {
		for j, x := range g.row {
			if x != a[j] && x != b[j] {
				s.exceptions++
			}
		}
	}
	h := s.exceptions
	before := s.adds + s.products
	var table []int64
	var masks []int
	var extra []repException
	if e <= 12 && uint64(e+h+s.q*(3*e+(1<<e)-2+2*h)) < s.direct {
		table = make([]int64, 1<<e)
		masks = make([]int, s.p)
		extra = make([]repException, 0, h)
		for i, g := range left {
			for j, x := range g.row {
				if x == a[j] {
					continue
				}
				if x == b[j] {
					masks[i] |= 1 << j
				} else {
					extra = append(extra, repException{i, j, x - a[j]})
				}
			}
		}
		for j := range b {
			b[j] -= a[j]
		}
		s.adds += uint64(e + len(extra))
	}
	values := make([]int64, s.p)
	s.maskBytes = repBytes(table)
	s.correctionBytes = s.factorBytes + repGroupBytes(left, n, e) + repGroupBytes(right, n, e) +
		repBytes(a) + repBytes(b) + repBytes(masks) + repBytes(extra) + s.maskBytes + repBytes(values)
	for _, g := range right {
		v := g.row
		if table == nil {
			for i, row := range left {
				dot := row.row[0] * v[0]
				for j := 1; j < e; j++ {
					dot += row.row[j] * v[j]
				}
				values[i] = dot
			}
			s.products += uint64(e * s.p)
			s.adds += uint64((e - 1) * s.p)
		} else {
			base := a[0] * v[0]
			for j := 1; j < e; j++ {
				base += a[j] * v[j]
			}
			table[0] = base
			for j, delta := range b {
				term, half := delta*v[j], 1<<j
				for index := range half {
					table[half+index] = table[index] + term
				}
			}
			for i, mask := range masks {
				values[i] = table[mask]
			}
			for _, x := range extra {
				values[x.row] += x.value * v[x.col]
			}
			s.products += uint64(2*e + len(extra))
			s.adds += uint64(e - 1 + len(table) - 1 + len(extra))
		}
		// Always add the correction, even when its value is zero.
		for i, row := range left {
			value := values[i]
			for _, physical := range row.indices {
				y := out[physical*n:][:n]
				for _, col := range g.indices {
					y[col] += value
				}
			}
		}
	}
	s.correction = s.adds + s.products - before
	s.finalAdds = uint64(n * n)
	s.adds += s.finalAdds
	s.writes += s.finalAdds
}

// repTableProduct uses only the physical inputs and their block width.
// local selects balanced, signed, guarded sharing in each small product.
// reverse scans columns of B against rows of A and returns (AB)^T in
// row-major order, without forming a separate transpose of either input.
// Both directions choose strict column majorities in their own layout.
//
// This control targets the dense families of this command. With r <= 32
// and coefficients of magnitude <= 64, each normalized dot is bounded
// by 2^17. Even a centered residual scaled by both GCDs is <= 2^30.
// Sums across all blocks and the separate mask corrections fit in int64.
func repTableProduct(a, b []int64, n, r int, local, reverse bool) ([]int64, repCounts, error) {
	var s repCounts
	if (r != 8 && r != 16 && r != 32) || n != r*r || len(a) != n*n || len(b) != n*n {
		return nil, s, fmt.Errorf("expected square n = r*r with r in {8,16,32}")
	}
	if reverse {
		a, b = b, a
	}
	out := make([]int64, n*n)
	seen := make([]uint64, (n*n+63)/64)
	s.bitmapBytes = repBytes(seen)
	us, vs := make([][]int64, 0, n/r), make([][]int64, 0, n/r)
	s.factorBytes = repBytes(us) + repBytes(vs)
	var bank repBank
	for j := 0; j < n/r; j++ {
		left, x, aSigns, err := repPrimitive(a, n, r, j, reverse, &s)
		if err != nil {
			return nil, s, err
		}
		right, y, bSigns, err := repPrimitive(b, n, r, j, !reverse, &s)
		if err != nil {
			return nil, s, err
		}
		if len(left) > r || len(right) > r {
			return nil, s, fmt.Errorf("block %d exceeds %d representatives per side", j, r)
		}
		var w *factorgrid.MergeFlowWorker
		var localBytes uint64
		if local {
			w, localBytes, err = repLocal(left, r)
			if err != nil {
				return nil, s, err
			}
			s.localBytes = max(s.localBytes, localBytes)
		}
		bank.index(y)
		column := make([]int64, len(left))
		var v []int64
		for _, h := range right {
			if err := repColumn(column, left, h.row, aSigns, bSigns, w, &s); err != nil {
				return nil, s, err
			}
			base := majority(column)
			if base != 0 {
				if v == nil {
					v = make([]int64, n)
				}
				for _, l := range h.indices {
					v[l] = base * y[l]
					s.products++
					s.centered++
				}
			}
			for p, dot := range column {
				s.dots++
				if dot != 0 {
					s.nonzeros++
				}
				if dot == base {
					continue
				}
				if base != 0 {
					dot -= base
					s.adds++
					s.centered++
				}
				s.residual++
				for _, i := range left[p].indices {
					row := bank.prefix(dot, x[i], &s)
					for _, l := range h.indices {
						key := bank.right[y[l]+64] - 1
						value := row.values[key]
						if value == 0 {
							value = row.product * y[l]
							row.values[key] = value
							s.sxy++
						}
						pos := i*n + l
						bit := uint64(1) << (pos & 63)
						// A prior sum can be zero again after cancellation.
						if seen[pos>>6]&bit != 0 {
							out[pos] += value
							s.adds++
							s.overlaps++
						} else {
							seen[pos>>6] |= bit
							out[pos] = value
						}
						s.writes++
					}
				}
			}
		}
		s.cacheBytes = bank.bytes()
		s.blockBytes = max(s.blockBytes, s.bitmapBytes+s.factorBytes+s.cacheBytes+
			repGroupBytes(left, n, r)+repGroupBytes(right, n, r)+
			repBytes(x)+repBytes(y)+repBytes(v)+repBytes(column)+localBytes)
		if v != nil {
			us, vs = append(us, x), append(vs, v)
			s.factorBytes += repBytes(x) + repBytes(v)
		}
	}
	s.products += s.sx + s.sxy + s.local.Products
	s.adds += s.local.Adds
	s.offsets = uint64(len(us))
	repCorrect(out, n, us, vs, &s)
	return out, s, nil
}
