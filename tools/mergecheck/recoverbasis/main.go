// Command recoverbasis finds inner-coordinate groups in unlabeled matrices.
// It compares complete products with dense integer arithmetic, not timings.
//
//	go run ./tools/mergecheck/recoverbasis -max 256 -seed 91
package main

import (
	"encoding/binary"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math/big"
	"math/bits"
	"os"
	"slices"
	"strconv"

	"fmatrix/factorgrid"
)

// The generators are the only code that knows the hidden permutations.
type input struct {
	n    int
	a, b []int64 // row-major
}

type stream uint32

func (s *stream) next() uint32 {
	*s += 0x9e3779b9
	v := uint32(*s)
	v = (v ^ (v >> 16)) * 0x21f0aaad
	v = (v ^ (v >> 15)) * 0x735a2d97
	return (v ^ (v >> 15)) >> 8
}

func indices(n int) []int {
	a := make([]int, n)
	for i := range a {
		a[i] = i
	}
	return a
}

func (s *stream) perm(n int) []int {
	a := indices(n)
	for i := n - 1; i > 0; i-- {
		j := int(s.next()) % (i + 1)
		a[i], a[j] = a[j], a[i]
	}
	return a
}

func sign(x, y int) int64 { return 1 - 2*int64(bits.OnesCount(uint(x&y))&1) }

// A scaled reflection with distinct coefficient magnitudes at every column.
func reflection(b int) (w, h []int64) {
	t := make([]int64, b)
	t[0] = int64(32 * b)
	norm := t[0] * t[0]
	for v := 1; v < b; v++ {
		t[v] = 1
		if v&(v-1) == 0 {
			t[v] += int64(v)
		}
		norm += t[v] * t[v]
	}
	h = make([]int64, b)
	w = make([]int64, b*b)
	for i := range b {
		for j, v := range t {
			h[i] += sign(i, j) * v
		}
		for j, v := range t {
			w[i*b+j] = norm*sign(i, j) - 2*h[i]*v
		}
	}
	return w, h
}

func fixture(b int, family string, seed uint32) input {
	n := b * b
	m := input{n, make([]int64, n*n), make([]int64, n*n)}
	rng := stream(seed)
	rows, inner, cols := rng.perm(n), rng.perm(n), rng.perm(n)
	scale := 64 * int64(n) * int64(n) * int64(n)
	shift := 44 - 4*bits.TrailingZeros(uint(n))
	rng = 17
	offsets := make([]int64, 2*n)
	for i := range offsets {
		high, low := rng.next(), rng.next()
		offsets[i] = scale + int64((uint64(high)<<24|uint64(low))>>shift)
	}
	w, h := reflection(b)
	drift := family == "drift" || family == "flat-drift"
	flat := family == "flat-signed" || family == "flat-drift"
	for k, pos := range inner {
		u, v := pos/b, pos%b
		for i, row := range rows {
			x := sign(row, pos)
			if family == "reflection" {
				x = sign(row/b, u) * w[(row%b)*b+v]
			} else if drift {
				x += 2
			}
			m.a[i*n+k] = x
		}
		for j, col := range cols {
			r, s := col/b, col%b
			if family == "reflection" {
				f := (s + u - r + b) % b
				amp := int64(3*n+r) + int64(b)*(h[0]-h[f])
				if u == r {
					amp *= int64(16 * b)
				}
				m.b[k*n+j] = amp * w[f*b+v]
				continue
			}
			f := u ^ r ^ s
			amp := int64(4 * (n*u + col + 1))
			if flat {
				amp += scale * sign(u, r)
			} else if u == r {
				amp += scale
			}
			x := amp*sign(f, v) + sign(f^r, v)
			if drift {
				x += offsets[pos] + offsets[n+col]
			}
			m.b[k*n+j] = x
		}
	}
	return m
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

// Bounds for these fixtures only. In particular every dense product prefix
// must fit, not just the final (possibly cancelled) sum.
func (m input) bounded() bool {
	if m.n < 1 || m.n > 256 || len(m.a) != m.n*m.n || len(m.b) != m.n*m.n {
		return false
	}
	var a, b int64
	for i, v := range m.a {
		x := m.b[i]
		if v < -300000 || v > 300000 || x < -1<<48 || x > 1<<48 {
			return false
		}
		a, b = max(a, abs(v)), max(b, abs(x))
	}
	return b <= (1<<63-1)/int64(m.n)/max(1, a)
}

func (m input) dense() []int64 {
	n := m.n
	y := make([]int64, n*n)
	for i := range n {
		for k := range n {
			v := m.a[i*n+k]
			for j := range n {
				y[i*n+j] += v * m.b[k*n+j]
			}
		}
	}
	return y
}

type counts struct {
	// Recognition and preparation, separate from applying a recovered basis.
	pairs, delta, radix, probes, labels, build, permute int
	// Core input visits include leaves in every mode.
	leaves, transfers, classes, columns, ops            int
	anchorLeaves, anchorInputs                          int
	gram, setup, moments, roots, check, energy, scatter int
}

// Sort exact signed differences, without comparing hashes or using an
// O(log n) comparison sort at every probe. Two key scans per byte.
func order(a []int64, c *counts) []int {
	x, y := indices(len(a)), make([]int, len(a))
	for shift := 0; shift < 64; shift += 8 {
		var hist [256]int
		digit := func(i int) byte { return byte((uint64(a[i]) ^ (uint64(1) << 63)) >> shift) }
		for _, i := range x {
			hist[digit(i)]++
		}
		at := 0
		for i, v := range hist {
			hist[i], at = at, at+v
		}
		for _, i := range x {
			d := digit(i)
			y[hist[d]] = i
			hist[d]++
		}
		c.radix += 2 * len(a)
		x, y = y, x
	}
	return x
}

func (m input) diff(j, l int, c *counts) []int64 {
	d := make([]int64, m.n)
	for k := range d {
		d[k] = m.b[k*m.n+j] - m.b[k*m.n+l]
	}
	c.pairs++
	c.delta += m.n
	return d
}

func (m input) partition(j, l int, c *counts) [][]int {
	a := m.diff(j, l, c)
	x := order(a, c)
	c.probes += len(a)
	var groups [][]int
	for len(x) != 0 {
		h := 1
		for h < len(x) && a[x[h]] == a[x[0]] {
			h++
		}
		groups = append(groups, x[:h:h])
		x = x[h:]
	}
	return groups
}

// A pair of columns with the same hidden z gives at most 18 values.
// For other pairs retain the left rows that mix at most 18 level sets.
func (m input) byCount(c *counts) [][]int {
	const noise = 18
	n := m.n
	var first [][]int
	other := -1
	for j := 1; j < n; j++ {
		g := m.partition(0, j, c)
		if len(g) <= noise {
			other = j
		} else if first == nil {
			first = g
		}
		if first != nil && other >= 0 {
			break
		}
	}
	if first == nil || other < 0 {
		return nil
	}
	rows := indices(n)
	filter := func(g [][]int) {
		if len(g) <= noise {
			return
		}
		c.probes += len(rows) * n
		keep := rows[:0]
		for _, i := range rows {
			mixed := 0
			for _, set := range g {
				var different bool
				x := m.a[i*n+set[0]]
				for _, k := range set[1:] {
					if m.a[i*n+k] != x {
						different = true
					}
				}
				if different {
					mixed++
				}
			}
			if mixed <= noise {
				keep = append(keep, i)
			}
		}
		rows = keep
	}
	filter(first)
	h := len(rows)
	if h == 0 || h*h > 64*n {
		return nil
	}
	for _, anchor := range []int{0, other} {
		for j := 0; j < min(n, 8*h+1) && len(rows)*len(rows) > n; j++ {
			if j != anchor {
				filter(m.partition(anchor, j, c))
			}
		}
	}
	if len(rows)*len(rows) != n {
		return nil
	}
	g := bySignature(n, rows, func(k, i int) int64 { return m.a[i*n+k] }, c)
	if len(g) != len(rows) {
		return nil
	}
	for _, set := range g {
		if len(set) != len(rows) {
			return nil
		}
	}
	return g
}

// Group exact vectors by their full encoded keys in first-occurrence order.
func bySignature(n int, fields []int, value func(int, int) int64, c *counts) [][]int {
	ids := make(map[string]int)
	key := make([]byte, 8*len(fields))
	var groups [][]int
	for i := range n {
		for j, k := range fields {
			binary.LittleEndian.PutUint64(key[8*j:], uint64(value(i, k)))
		}
		id, ok := ids[string(key)]
		if !ok {
			id = len(groups)
			ids[string(key)] = id
			groups = append(groups, nil)
		}
		groups[id] = append(groups[id], i)
	}
	c.labels += n * len(fields)
	return groups
}

// A large coordinate belongs to the union of the two active groups.
// For equal groups it can only belong to that one group. We keep the
// centered differences here for reproducible scan counts.
func (m input) byPeak(divisor int64, c *counts) [][]int {
	n := m.n
	d := make([][]int64, n)
	var top int64
	for j := range n {
		x := m.diff(j, 0, c)
		median := x[order(x, c)[n/2]]
		for i, v := range x {
			x[i] = abs(v - median)
			top = max(top, x[i])
		}
		c.delta += n
		d[j] = x
	}
	sets := make([][]int, n)
	wide := 0
	for j, col := range d {
		for k, x := range col {
			if x*divisor > top {
				sets[j] = append(sets[j], k)
			}
		}
		wide = max(wide, len(sets[j]))
	}
	c.probes += 2 * n * n // maximum and threshold
	if wide == 0 {
		return nil
	}
	freq, full := make([]int, n), 0
	for _, set := range sets {
		if len(set) == wide {
			full++
			for _, k := range set {
				c.probes++
				freq[k]++
			}
		}
	}
	owner := make([]int, n)
	groups := make([][]int, 1)
	for k, v := range freq {
		if v == full {
			groups[0] = append(groups[0], k)
			owner[k] = 1
		}
	}
	if len(groups[0])*2 != wide {
		return nil
	}
	for _, set := range sets {
		if len(set) != wide {
			continue
		}
		var g []int
		for _, k := range set {
			c.probes++
			if owner[k] != 1 {
				g = append(g, k)
			}
		}
		if len(g)*2 != wide {
			return nil
		}
		old := owner[g[0]]
		for _, k := range g {
			c.probes++
			if owner[k] != old {
				return nil
			}
		}
		if old == 0 {
			groups = append(groups, g)
			for _, k := range g {
				owner[k] = len(groups)
			}
		}
	}
	if slices.Contains(owner, 0) {
		return nil
	}
	return groups
}

// At an internal node, pair[j] is the left index meeting right index j.
// Only nonzeros are listed. The value arrays are allocated once per plan.
type node struct {
	k    int
	l, r *node
	pair []int
	val  []int64
	live []int
}

func (p *node) put(i int, v int64) {
	if v != 0 {
		p.val[i] = v
		p.live = append(p.live, i)
	}
}

func (p *node) reset() {
	for _, i := range p.live {
		p.val[i] = 0
	}
	p.live = p.live[:0]
}

func (p *node) eval(x []int64, c *counts) {
	c.columns++
	if p.l == nil {
		p.put(0, x[p.k])
		c.leaves++
		return
	}
	p.l.eval(x, c)
	p.r.eval(x, c)
	a, b := p.l, p.r
	c.transfers += len(a.live) + len(b.live)
	for _, j := range b.live {
		i := p.pair[j]
		u, v := a.val[i], b.val[j]
		if u == 0 {
			p.put(i, v)
			p.put(i+len(a.val), -v)
			c.ops++
		} else {
			p.put(i, u+v)
			p.put(i+len(a.val), u-v)
			c.ops += 2
			a.val[i] = 0
		}
	}
	for _, i := range a.live {
		if u := a.val[i]; u != 0 {
			p.put(i, u)
			p.put(i+len(a.val), u)
		}
	}
	a.reset()
	b.reset()
}

func partitionOK(g [][]int, n int) bool {
	seen := make([]bool, n)
	for _, set := range g {
		if len(set) == 0 {
			return false
		}
		for _, k := range set {
			if k < 0 || k >= n || seen[k] {
				return false
			}
			seen[k] = true
		}
	}
	return !slices.Contains(seen, false)
}

type basis struct {
	root       *node
	rows, keys []int
	sum        int
	shift      int64
}

// Check that rows at every split form a bijective pairing of child
// signatures, with both relative signs. No hidden labels are consulted.
func (m input) compile(groups [][]int, c *counts) (*basis, error) {
	if !partitionOK(groups, m.n) {
		return nil, fmt.Errorf("no partition")
	}
	n := m.n
	c.probes += n*n + n // partition and alphabet
	hi := slices.Max(m.a)
	if hi != 1 && hi != 3 {
		return nil, fmt.Errorf("unsupported alphabet")
	}
	p := &basis{shift: hi - 1}
	all, constant := indices(n), []int{}
	positive := make([]int, n)
	unitRow := -1
	for i := range n {
		ones, flat := 0, true
		for _, g := range groups {
			for _, k := range g {
				x := m.a[i*n+k]
				if x == hi {
					ones++
					positive[k]++
				} else if x != hi-2 {
					return nil, fmt.Errorf("not two symbols")
				}
				if x != m.a[i*n+g[0]] {
					flat = false
				}
			}
		}
		if flat {
			constant = append(constant, i)
		}
		if ones == n {
			unitRow = i
		}
	}
	c.labels += n * n
	if unitRow < 0 || !slices.Contains(positive, n) {
		return nil, fmt.Errorf("no positive row or column")
	}
	var build func([][]int, bool) (*node, []int, error)
	build = func(g [][]int, top bool) (*node, []int, error) {
		if len(g) == 1 {
			if top {
				single := make([][]int, len(g[0]))
				for i := range single {
					single[i] = g[0][i : i+1]
				}
				return build(single, false)
			}
			k := g[0][0]
			p.keys = append(p.keys, k)
			c.classes++
			c.build += n
			return &node{k: k, val: make([]int64, 1)}, make([]int, n), nil
		}
		candidates := all
		if top {
			candidates = constant
		}
		pivot := -1
		for _, i := range candidates {
			c.probes += 2
			if m.a[i*n+g[0][0]] != m.a[i*n+g[1][0]] {
				pivot = i
				break
			}
		}
		if pivot < 0 {
			return nil, nil, fmt.Errorf("no separating row")
		}
		var left, right [][]int
		swap := false
		for _, set := range g {
			c.probes++
			if m.a[pivot*n+set[0]] == m.a[pivot*n+g[0][0]] {
				left = append(left, set)
			} else {
				right = append(right, set)
				for _, k := range set {
					if positive[k] == n {
						swap = true
					}
				}
			}
		}
		if len(left) != len(right) {
			return nil, nil, fmt.Errorf("unbalanced split")
		}
		if swap {
			left, right = right, left
		}
		l, li, err := build(left, top)
		if err != nil {
			return nil, nil, err
		}
		r, ri, err := build(right, top)
		if err != nil {
			return nil, nil, err
		}
		size := len(l.val)
		if size != len(r.val) {
			return nil, nil, fmt.Errorf("unequal child widths")
		}
		q := &node{k: l.k, l: l, r: r, pair: make([]int, size), val: make([]int64, 2*size)}
		reverse, seen := make([]int, size), make([]bool, 2*size)
		for i := range size {
			q.pair[i], reverse[i] = -1, -1
		}
		for i := range n {
			x, y := li[i], ri[i]
			if q.pair[y] >= 0 && q.pair[y] != x || reverse[x] >= 0 && reverse[x] != y {
				return nil, nil, fmt.Errorf("inconsistent matching")
			}
			q.pair[y], reverse[x] = x, y
			if m.a[i*n+l.k] != m.a[i*n+r.k] {
				li[i] += size
			}
			seen[li[i]] = true
		}
		if slices.Contains(seen, false) {
			return nil, nil, fmt.Errorf("missing sign")
		}
		c.classes += len(q.val)
		c.build += n
		return q, li, nil
	}
	var err error
	p.root, p.rows, err = build(groups, true)
	if err != nil {
		return nil, err
	}
	if len(p.keys) != n || positive[p.root.k] != n {
		return nil, fmt.Errorf("invalid root orientation")
	}
	p.sum = p.rows[unitRow]
	return p, nil
}

func (p *basis) apply(m input, c *counts) []int64 {
	n := m.n
	answer, x := make([]int64, n*n), make([]int64, n)
	for j := range n {
		for k := range n {
			x[k] = m.b[k*n+j]
			if p.shift != 0 && j != 0 {
				x[k] -= m.b[k*n]
				c.ops++
			}
		}
		p.root.eval(x, c)
		var base int64
		if p.shift != 0 {
			base = p.shift * p.root.val[p.sum]
			c.ops++
		}
		for i, a := range p.rows {
			v := p.root.val[a]
			if p.shift != 0 {
				v += base
				c.ops++
				if j != 0 {
					v += answer[i*n]
					c.ops++
				}
			}
			answer[i*n+j] = v
		}
		p.root.reset()
	}
	return answer
}

// A frame stores the Gram diagonal and two measurement rows. Rows of
// opposite signs share a representative. The sign is encoded in ±(i+1).
type frame struct {
	rows       [][]int64
	members    [][]int
	u, v, diag []int64
}

func (m input) makeFrame(g []int, c *counts) (*frame, error) {
	n, w := m.n, len(g)
	sg := make([]int64, n)
	for i := range n {
		sg[i] = 1
		for _, k := range g {
			c.probes++
			if x := m.a[i*n+k]; x != 0 {
				if x < 0 {
					sg[i] = -1
				}
				break
			}
		}
	}
	at := func(i, k int) int64 { return sg[i] * m.a[i*n+k] }
	sets := bySignature(n, g, at, c)
	if len(sets)*w > 4*n {
		return nil, fmt.Errorf("Gram budget exceeded")
	}
	f := &frame{
		members: sets, rows: make([][]int64, len(sets)),
		u: make([]int64, w), v: make([]int64, w), diag: make([]int64, w),
	}
	for a, set := range sets {
		row := make([]int64, w)
		for j, k := range g {
			row[j] = at(set[0], k)
			f.u[j] += row[j]
			f.v[j] += int64(a) * row[j]
			c.setup += 2
		}
		f.rows[a] = row
		for h, i := range set {
			set[h] = int(sg[i]) * (i + 1)
		}
	}
	for j := range w {
		for k := 0; k <= j; k++ {
			var v int64
			for a, row := range f.rows {
				v += int64(len(sets[a])) * row[j] * row[k]
				c.gram++
			}
			if j == k {
				f.diag[j] = v
			} else if v != 0 {
				return nil, fmt.Errorf("Gram not diagonal")
			}
		}
	}
	return f, nil
}

func bigDot(a, x []int64) *big.Int {
	var total, t, u big.Int
	for i, v := range a {
		t.SetInt64(v)
		t.Mul(&t, u.SetInt64(x[i]))
		total.Add(&total, &t)
	}
	return &total
}

// A moment match is only a proposal. Check the candidate dot product
// and the exact (not wrapping) sum of squares before accepting.
func (f *frame) locate(x []int64, c *counts) (int, int64, error) {
	m0, m1 := bigDot(f.u, x), bigDot(f.v, x)
	c.moments += 2 * len(x)
	var total, t, u big.Int
	for k, v := range x {
		t.SetInt64(v)
		t.Mul(&t, &t)
		t.Mul(&t, u.SetInt64(f.diag[k]))
		total.Add(&total, &t)
		c.energy++
	}
	if total.Sign() == 0 {
		return -1, 0, nil
	}
	if m0.Sign() == 0 {
		return -1, 0, fmt.Errorf("zero moment with positive energy")
	}
	id := -1
	for i := range f.rows {
		t.Mul(m0, u.SetInt64(int64(i)))
		c.roots++
		if t.Cmp(m1) == 0 {
			id = i
		}
	}
	if id < 0 {
		return -1, 0, fmt.Errorf("no integer support")
	}
	actual := bigDot(f.rows[id], x)
	c.check += len(x)
	t.Mul(actual, actual)
	t.Mul(&t, u.SetInt64(int64(len(f.members[id]))))
	if actual.Cmp(m0) != 0 || t.Cmp(&total) != 0 || !actual.IsInt64() {
		return -1, 0, fmt.Errorf("uncertified support")
	}
	return id, actual.Int64(), nil
}

func (m input) oneTerm(groups [][]int, c *counts) ([]int64, error) {
	if !partitionOK(groups, m.n) {
		return nil, fmt.Errorf("no peak partition")
	}
	n := m.n
	c.probes += n
	y := make([]int64, n*n)
	for _, g := range groups {
		f, err := m.makeFrame(g, c)
		if err != nil {
			return nil, err
		}
		c.classes += len(f.rows)
		x := make([]int64, len(g))
		for j := range n {
			c.columns++
			for k, loc := range g {
				x[k] = m.b[loc*n+j]
				c.leaves++
			}
			a, v, err := f.locate(x, c)
			if err != nil {
				return nil, err
			}
			if a < 0 {
				continue
			}
			for _, h := range f.members[a] {
				if h < 0 {
					y[(-h-1)*n+j] -= v
				} else {
					y[(h-1)*n+j] += v
				}
				c.scatter++
			}
		}
	}
	return y, nil
}

// Return the exact leaf-pair count of a full equality dictionary.
// The lower bound does not need to build or evaluate that dictionary.
func (m input) leafPairs() int {
	cells := 0
	for k := range m.n {
		l, r := make(map[int64]bool), make(map[int64]bool)
		for i := range m.n {
			l[m.a[i*m.n+k]] = true
			r[m.b[k*m.n+i]] = true
		}
		cells += len(l) * len(r)
	}
	return cells
}

func (m input) reordered(keys []int, c *counts) input {
	n := m.n
	x := input{n, make([]int64, n*n), make([]int64, n*n)}
	for k, old := range keys {
		for i := range n {
			x.a[i*n+k] = m.a[i*n+old]
			x.b[k*n+i] = m.b[old*n+i]
		}
	}
	c.permute += 2 * n * n
	return x
}

// Use the same public frontier implementation as tools/mergecheck/frontier.
// Its initial column and shift accounting are part of Operations().
func (m input) frontier(shift bool, width int, c *counts) ([]int64, error) {
	n := m.n
	p, err := factorgrid.CompileMergeTwoSide(m.a, n, n, factorgrid.MergeBalanced)
	if err != nil {
		return nil, err
	}
	opt := factorgrid.MergeFrontierOptions{Columns: factorgrid.FrontierPhysical}
	if shift {
		opt.Difference, opt.Shift = true, 2
	}
	if width <= 0 || n%width != 0 || shift && width != n {
		return nil, fmt.Errorf("unsupported panel")
	}
	c.build += n * (2*n - 1)
	y := make([]int64, n*n)
	x, out := m.b, y
	if width < n {
		x, out = make([]int64, n*width), make([]int64, n*width)
	}
	for start := 0; start < n; start += width {
		if width < n {
			for i := range n {
				copy(x[i*width:(i+1)*width], m.b[i*n+start:i*n+start+width])
			}
			c.permute += n * width
		}
		s, err := p.Frontier(out, x, width, opt)
		if err != nil {
			return nil, err
		}
		if width < n {
			for i := range n {
				copy(y[i*n+start:i*n+start+width], out[i*width:(i+1)*width])
			}
			c.permute += n * width
		}
		if shift {
			c.anchorLeaves = int(s.LeafCells) / (n - 1)
			c.anchorInputs = 2 * int(s.BaseAdds)
		}
		c.classes += int(s.LeftClasses)
		c.columns += int(s.ColumnVisits)
		c.leaves += int(s.LeafCells)
		c.transfers += int(s.Transfers)
		c.ops += int(s.Operations())
	}
	return y, nil
}

var columns = []string{
	"family", "n", "seed", "method", "verified_outputs", "raw_leaf_pairs",
	"search_pairs", "search_subtracts", "radix_key_visits", "probe_visits",
	"label_cells", "build_rows", "permute_cells", "input_cells", "output_cells",
	"classes", "column_visits", "leaf_cells", "transfers", "anchor_leaves", "anchor_inputs", "leaf_plus_transfers",
	"scalar_ops", "gram_terms", "moment_setup", "moment_terms", "id_tests",
	"dot_checks", "energy_terms", "scatter",
}

func compare(out *csv.Writer, b int, family string, seed uint32) error {
	m := fixture(b, family, seed)
	if !m.bounded() {
		return fmt.Errorf("unsafe reference bounds")
	}
	n := m.n
	want, pairs := m.dense(), m.leafPairs()
	record := func(name string, y []int64, c counts) error {
		if !slices.Equal(y, want) {
			return fmt.Errorf("%s: integer output mismatch", name)
		}
		fields := []string{family, strconv.Itoa(n), strconv.FormatUint(uint64(seed), 10), name}
		for _, v := range []int{
			len(y), pairs, c.pairs, c.delta, c.radix, c.probes, c.labels, c.build,
			c.permute, 2 * n * n, n * n, c.classes, c.columns, c.leaves, c.transfers,
			c.anchorLeaves, c.anchorInputs, c.leaves + c.transfers + c.anchorLeaves + c.anchorInputs,
			c.ops, c.gram, c.setup, c.moments, c.roots, c.check,
			c.energy, c.scatter,
		} {
			fields = append(fields, strconv.Itoa(v))
		}
		if name == "moment-1" {
			// Multiword square checks are not scalar ring operations.
			fields[slices.Index(columns, "scalar_ops")] = ""
		}
		return out.Write(fields)
	}
	shift := family == "drift" || family == "flat-drift"
	width := n
	if family == "reflection" {
		// Physical columns are independent. Bound the cumulative work of
		// each call and charge both panel copies, in both coordinate orders.
		width = min(64, n)
	}
	baseline := func(name string, a input, c counts) error {
		c.classes = 0 // separate the new frontier plan from the discovery plan
		y, err := a.frontier(shift, width, &c)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return record(name, y, c)
	}
	if err := baseline("frontier-input", m, counts{}); err != nil {
		return err
	}

	var prep counts
	if family == "reflection" {
		groups := m.byPeak(8, &prep)
		c := prep
		y, err := m.oneTerm(groups, &c)
		if err != nil {
			return err
		}
		if err := record("moment-1", y, c); err != nil {
			return err
		}
		var keys []int
		for _, g := range groups {
			keys = append(keys, g...)
		}
		reordered := m.reordered(keys, &prep)
		return baseline("frontier-groups", reordered, prep)
	}

	var groups [][]int
	if n >= 256 {
		groups = m.byCount(&prep)
	} else {
		groups = m.byPeak(3, &prep)
	}
	p, err := m.compile(groups, &prep)
	if err != nil {
		return err
	}
	c := prep
	y := p.apply(m, &c)
	if err := record("butterfly", y, c); err != nil {
		return err
	}
	reordered := m.reordered(p.keys, &prep)
	return baseline("frontier-found", reordered, prep)
}

func run(dst io.Writer, limit int, seed uint32) error {
	if limit != 64 && limit != 256 {
		return fmt.Errorf("-max must be 64 or 256")
	}
	out := csv.NewWriter(dst)
	if err := out.Write(columns); err != nil {
		return err
	}
	for b := 8; b*b <= limit; b *= 2 {
		families := []string{"signed", "drift", "reflection"}
		if b >= 16 {
			families = append(families, "flat-signed", "flat-drift")
		}
		for _, family := range families {
			if err := compare(out, b, family, seed); err != nil {
				return fmt.Errorf("%s n=%d: %w", family, b*b, err)
			}
		}
	}
	out.Flush()
	return out.Error()
}

func main() {
	limit := flag.Int("max", 64, "largest matrix order (64 or 256)")
	seed := flag.Uint64("seed", 91, "permutation seed (0 through 2^32-1)")
	flag.Parse()
	if flag.NArg() != 0 || *seed > 1<<32-1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(os.Stdout, *limit, uint32(*seed)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
