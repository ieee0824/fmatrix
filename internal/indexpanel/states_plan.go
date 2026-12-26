//go:build !armprobe || statesprobe

package indexpanel

import (
	"cmp"
	"math/bits"
	"slices"
)

// StateOptions controls the search and the representation separately.
// Sparse and ByteRows never change the segmentation chosen for compact
// storage. This permits a matched comparison with exactly the same sums.
type StateOptions struct {
	Natural   bool // leave live columns in input order
	MaxTables int  // 0 means 3. Otherwise 3 through 8.
	Sparse    bool // retain parent IDs and append changed children
	ByteRows  bool // one byte per reference, even for constant tables
}

// StateTables supports binary rows with or without a fixed number of ones.
// All program operands and row codes are stored together in wire order.
type StateTables struct {
	m, k, entries    int
	sparse, byteRows bool
	data             []byte
}

// The matrix is transposed once. A stage scans bytes in row order while
// updating at most 256 class IDs. No row index is stored in the result.
type stateColumns struct {
	m    int
	live []byte
	col  [][]byte
}

func stateTranspose(a []int8, m, k int) (stateColumns, error) {
	var c stateColumns
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(a) != m*k {
		return c, ErrShape
	}
	c.m = m
	c.col = make([][]byte, k)
	raw := make([]byte, len(a))
	for j := range k {
		col := raw[j*m : (j+1)*m]
		c.col[j] = col
		var live byte
		for i := range m {
			x := byte(a[i*k+j])
			live |= x
			col[i] = x
		}
		if live > 1 {
			return c, ErrShape
		}
		if live != 0 {
			c.live = append(c.live, byte(j))
		}
	}
	if len(c.live) == 0 {
		c.live = []byte{0}
	}
	return c, nil
}

// Connect endpoints of different chains by descending squared Pearson
// correlation. Constant columns score zero, and ties use column IDs.
func (c stateColumns) path() []byte {
	type edge struct {
		u, v  byte
		score float64
	}
	var mask [128][]uint64
	var count [128]int64
	var chain [128][]byte
	m := int64(c.m)
	for _, j := range c.live {
		mask[j] = make([]uint64, (c.m+63)/64)
		for i, x := range c.col[j] {
			count[j] += int64(x)
			mask[j][i/64] |= uint64(x) << uint(i%64)
		}
		chain[j] = []byte{j}
	}
	n := len(c.live)
	edges := make([]edge, 0, n*(n-1)/2)
	for i, v := range c.live {
		for _, u := range c.live[:i] {
			var dot int64
			for h, word := range mask[u] {
				dot += int64(bits.OnesCount64(word & mask[v][h]))
			}
			a, b := count[u], count[v]
			t := m*dot - a*b
			// m <= 65535 bounds the numerator and denominator by 2^60.
			edges = append(edges, edge{u, v, float64(t*t) / float64(max(1, a*(m-a)*b*(m-b)))})
		}
	}
	slices.SortFunc(edges, func(x, y edge) int {
		if x.score != y.score {
			return cmp.Compare(y.score, x.score)
		}
		if x.u != y.u {
			return cmp.Compare(x.u, y.u)
		}
		return cmp.Compare(x.v, y.v)
	})
	for _, e := range edges {
		x, y := chain[e.u], chain[e.v]
		if x[0] == y[0] || (x[0] != e.u && x[len(x)-1] != e.u) || (y[0] != e.v && y[len(y)-1] != e.v) {
			continue
		}
		if x[len(x)-1] != e.u {
			slices.Reverse(x)
		}
		if y[0] != e.v {
			slices.Reverse(y)
		}
		z := append(x, y...)
		for _, j := range z {
			chain[j] = z
		}
		if len(z) == n {
			break
		}
	}
	return chain[c.live[0]]
}

type stateStage struct {
	// For each old class, bit 0 means a zero occurs, bit 1 a one.
	seen                     [256]byte
	count, splits, extra, op int
	flip                     byte
}

// Return the canonical opcode for a split-only or correction-only map.
func statePeriod(seen []byte, want byte) int {
	if seen[0] != want {
		return 0
	}
	step := 1
	for step < len(seen) && seen[step] != want {
		step++
	}
	for i := step; i < len(seen); i += step {
		if seen[i] != want {
			return 0
		}
		for j := i + 1; j < min(i+step, len(seen)); j++ {
			if seen[j] == want {
				return 0
			}
		}
	}
	return step
}

func (s *stateStage) tag() int {
	switch {
	case s.splits == s.count:
		return 0
	case s.splits+s.extra == 0:
		return 1
	case s.splits > 0 && s.extra > 0:
		return 4
	case s.splits > 0:
		if v := statePeriod(s.seen[:s.count], 3); v >= 1 && v <= 123 {
			return 4 + v
		}
		return 2
	default:
		if v := statePeriod(s.seen[:s.count], 2-s.flip); v >= 1 && v <= 128 {
			return 127 + v
		}
		return 3
	}
}

func (s *stateStage) meta() int {
	n := (s.count + 7) / 8
	switch s.op {
	case 2, 3:
		return 2 + n
	case 4:
		return 2 + 2*n
	}
	return 2
}

// Extend the canonical lexicographic prefix classes. A byte is sufficient
// for all IDs, including 255. For a one-only parent at prefix offset 0,
// byte(-1)+1 intentionally wraps to zero.
func (s *stateStage) extend(ids, col []byte, p int) bool {
	s.count = p
	clear(s.seen[:p])
	for i, v := range col {
		s.seen[ids[i]] |= 1 << v
	}
	var base [256]byte
	size, ones := 0, 0
	for j, v := range s.seen[:p] {
		base[j] = byte(size)
		if v == 2 {
			ones++
			base[j]--
		}
		size++
		if v == 3 {
			size++
		}
	}
	if size > 256 {
		return false
	}
	s.splits = size - p
	zeros := p - s.splits - ones
	s.flip = 0
	if ones > zeros {
		s.flip = 1
	}
	s.extra = min(ones, zeros)
	s.op = s.tag()
	for i, v := range col {
		ids[i] = base[ids[i]] + v
	}
	return true
}

type stateCost struct {
	bits, adds int
}

type statePath struct {
	stateCost
	cuts  [8]byte
	count int
	order []byte
}

// A fixed number of tables is optimized first by bits, then by additions
// and lexicographic endpoints. Different orders are considered in priority
// order, and fewer tables win an otherwise exact tie.
func (c stateColumns) solve(order, ids []byte, limit int, best *statePath) {
	n := len(order)
	d := n + 1
	graph := make([]stateCost, d*d)
	var s stateStage
	for start := range n {
		clear(ids)
		p, meta, adds := 1, 3, 0
		for j := start; j < n; j++ {
			if !s.extend(ids, c.col[order[j]], p) {
				break
			}
			p += s.splits
			meta += s.meta()
			adds += s.splits + s.extra + int(s.flip)
			graph[start*d+j+1] = stateCost{8*(meta+8*p) + c.m*bits.Len(uint(p-1)), adds}
		}
	}
	last, next := make([]statePath, d), make([]statePath, d)
	last[0].order = order
	for g := 1; g <= min(n, limit); g++ {
		clear(next)
		for left, z := range last {
			if z.order == nil {
				continue
			}
			for right := left + 1; right <= n; right++ {
				cost := graph[left*d+right]
				if cost.bits == 0 {
					break
				}
				bits, adds := z.bits+cost.bits, z.adds+cost.adds
				dst := &next[right]
				if dst.order != nil && (bits > dst.bits || bits == dst.bits &&
					(adds > dst.adds || adds == dst.adds && slices.Compare(z.cuts[:g-1], dst.cuts[:g-1]) >= 0)) {
					continue
				}
				*dst = z
				dst.bits, dst.adds, dst.count = bits, adds, g
				dst.cuts[g-1] = byte(right)
			}
		}
		last, next = next, last
		v := last[n]
		if v.order != nil && g >= min(n, 3) && (best.order == nil || v.bits < best.bits ||
			v.bits == best.bits && (v.adds < best.adds || v.adds == best.adds && g < best.count)) {
			*best = v
		}
	}
}

// PackStates tries natural column order and both directions of a
// correlation path. At most 256 different observed patterns are allowed
// per table. It returns ErrShape if the requested budget is infeasible.
func PackStates(a []int8, m, k int, o StateOptions) (*StateTables, error) {
	if o.MaxTables == 0 {
		o.MaxTables = 3
	}
	if o.MaxTables < 3 || o.MaxTables > 8 {
		return nil, ErrShape
	}
	cols, err := stateTranspose(a, m, k)
	if err != nil {
		return nil, err
	}
	ids := make([]byte, m)
	var best statePath
	cols.solve(cols.live, ids, o.MaxTables, &best)
	if !o.Natural && len(cols.live) > 1 {
		path := cols.path()
		reverse := slices.Clone(path)
		slices.Reverse(reverse)
		for _, order := range [][]byte{path, reverse} {
			if !slices.Equal(cols.live, order) {
				cols.solve(order, ids, o.MaxTables, &best)
			}
		}
	}
	if best.order == nil {
		return nil, ErrShape
	}
	return cols.emit(best, ids, o), nil
}
