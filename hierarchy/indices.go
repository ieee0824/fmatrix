package hierarchy

import (
	"encoding/binary"
	"slices"
)

// A square magnitude view for index recovery, optionally transposed.
type view struct {
	data       []int64
	n          int
	transposed bool
}

func (v view) get(row, col int) int64 { return magnitude(v.raw(row, col)) }
func (v view) raw(row, col int) int64 {
	if v.transposed {
		row, col = col, row
	}
	return v.data[row*v.n+col]
}
func (v view) transpose() view { v.transposed = !v.transposed; return v }

type ratio struct{ num, den int64 }

func gcd(a, b int64) int64 {
	for b > 0 {
		a, b = b, a%b
	}
	return a
}
func frac(a, b int64) ratio {
	g := gcd(a, b)
	return ratio{a / g, b / g}
}

type anchor struct {
	half, outer []int
}

// For one reference row, collect the positions of ALL ratios occurring
// at least b/2 times against each other row. In a generic member the
// nonempty subsets are two complementary halves, with b-1 and b/2-1
// peers. Comparing just the single most frequent ratio would lose axes.
func (v view) scan(ref, b int) (anchor, bool) {
	m := b / 2
	counts := make(map[ratio]int, v.n)
	keys := make([]ratio, v.n)
	mask := make([]byte, (v.n+7)/8)
	groups := make(map[string][]int)
	for i := range v.n {
		if i == ref {
			continue
		}
		clear(counts)
		for j := range v.n {
			key := frac(v.get(i, j), v.get(ref, j))
			keys[j] = key
			counts[key]++
		}
		clear(mask)
		size := 0
		for j, key := range keys {
			if counts[key] >= m {
				mask[j/8] |= 1 << uint(j%8)
				size++
			}
		}
		if size != v.n/2 {
			continue
		}
		k := string(mask)
		groups[k] = append(groups[k], i)
	}
	// Ignore incomplete votes. A tied winner or an oversized support
	// is ambiguous. Accepted candidates are still checked entry by entry.
	var best string
	var rows []int
	tie := false
	for k, votes := range groups {
		if len(votes) > len(rows) {
			best, rows, tie = k, votes, false
		} else if len(votes) == len(rows) {
			tie = true
		}
	}
	if tie || len(rows) < m || len(rows) >= b {
		return anchor{}, false
	}
	a := anchor{outer: append([]int{ref}, rows...)}
	for j := range v.n {
		if best[j/8]>>uint(j%8)&1 != 0 {
			a.half = append(a.half, j)
		}
	}
	return a, true
}

func complement(n int, list []int) []int {
	out := make([]int, 0, n-len(list))
	at := 0
	for i := range n {
		if at < len(list) && list[at] == i {
			at++
		} else {
			out = append(out, i)
		}
	}
	return out
}

// Partition selected rows by the primitive integer vector seen on
// the columns in axes. Map equality includes every normalized entry.
func (v view) classes(rows, axes []int, count, length int) [][]int {
	who := make(map[string]int)
	key := make([]byte, 8*len(axes))
	var groups [][]int
	for _, i := range rows {
		d := int64(0)
		for _, j := range axes {
			d = gcd(d, v.get(i, j))
			if d == 1 {
				break
			}
		}
		for k, j := range axes {
			binary.LittleEndian.PutUint64(key[8*k:], uint64(v.get(i, j)/d))
		}
		g, ok := who[string(key)]
		if !ok {
			if len(groups) >= count {
				return nil
			}
			g = len(groups)
			who[string(key)] = g
			groups = append(groups, make([]int, 0, length))
		}
		if len(groups[g]) == length {
			return nil
		}
		groups[g] = append(groups[g], i)
	}
	if len(groups) != count || len(rows) != count*length {
		return nil
	}
	return groups
}

// The intersections, not the order in which the bins were found,
// determine the map from an outer/inner pair to a physical index.
func crossing(n, b int, outer, inner [][]int) []int {
	if len(outer) != b/2 || len(inner) != b {
		return nil
	}
	idx := make([]int, n)
	for p, group := range inner {
		for _, x := range group {
			idx[x] = p + 1
		}
	}
	out := make([]int, n/2)
	for i, group := range outer {
		for _, x := range group {
			p := idx[x] - 1
			if p < 0 || out[i*b+p] != 0 {
				return nil
			}
			out[i*b+p] = 1 + x
		}
	}
	for i, x := range out {
		if x == 0 {
			return nil
		}
		out[i]--
	}
	return out
}

func (v view) indices(b int) *branches {
	n, m := v.n, b/2
	u := v.transpose()
	a0, ok := v.scan(0, b)
	if !ok {
		return nil
	}
	c0, ok := u.scan(a0.half[0], b)
	if !ok {
		return nil
	}
	r := [2][]int{complement(n, c0.half), c0.half}
	c := [2][]int{a0.half, complement(n, a0.half)}
	if r[0][0] != 0 {
		return nil
	}
	a1, ok := v.scan(r[1][0], b)
	if !ok || !slices.Equal(a1.half, c[1]) {
		return nil
	}
	c1, ok := u.scan(c[1][0], b)
	if !ok || !slices.Equal(c1.half, r[0]) {
		return nil
	}

	z := &branches{b: b}
	var left, right, p, q [2][][]int
	for g := range 2 {
		rows := [2]anchor{a0, a1}[g].outer
		cols := [2]anchor{c1, c0}[g].outer
		q[g] = u.classes(c[g], rows, b, m)
		p[g] = v.classes(r[g], cols, b, m)
		if q[g] == nil || p[g] == nil {
			return nil
		}
	}
	for g := range 2 {
		left[g] = v.classes(r[g], q[g][0], m, b)
		right[g] = u.classes(c[g], p[1-g][0], m, b)
		z.rows[g] = crossing(n, b, left[g], p[g])
		z.cols[g] = crossing(n, b, right[g], q[g])
		if z.rows[g] == nil || z.cols[g] == nil {
			return nil
		}
	}
	return z
}
