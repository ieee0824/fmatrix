package main

import (
	"math/bits"
	"testing"
)

// These tiny oracles do not call orbit's fit, selection or encoding.
// groups stores physical coefficient rows by group. plain uses a single
// artificial group whose bias is forced to zero.
type spaceInput struct {
	groups [][][]int64
	plain  bool
}

func (p spaceInput) dims() (m, n, g int) {
	for _, r := range p.groups {
		m += len(r)
	}
	g = len(p.groups)
	if p.plain {
		g = 0
	}
	return m, len(p.groups[0][0]), g
}

type spaceModel struct {
	header int // per present stream, excluding the common object
	width  int // zero omits working memory
}

func (s spaceModel) base(m, n, g int, data, bias bool) int {
	p := 8 * s.width * n
	if data {
		p += s.header
	}
	if bias {
		p += s.header + 8*s.width*g
		if g > 1 {
			p += 4 * m
		}
	}
	return p
}

func spaceID(n int) int {
	switch {
	case n <= 256:
		return 1
	case n <= 65536:
		return 2
	default:
		return 4
	}
}

// Numbering for the parent is signed one-based, with zero for the
// virtual root. The child is the physical zero-based column.
type spaceArc struct{ parent, child int }

func (e spaceArc) diff(row []int64) int64 {
	if e.parent == 0 {
		return row[e.child]
	}
	if e.parent < 0 {
		return row[e.child] + row[-e.parent-1]
	}
	return row[e.child] - row[e.parent-1]
}

func spaceRooted(a []spaceArc) bool {
	for i := range a {
		v := i + 1
		for h := 0; h < len(a) && v != 0; h++ {
			v = a[v-1].parent
			if v < 0 {
				v = -v
			}
		}
		if v != 0 {
			return false
		}
	}
	return true
}

func spaceTrees(n int) [][]spaceArc {
	var out [][]spaceArc
	edges := make([]spaceArc, n)
	var visit func(int)
	visit = func(i int) {
		if i == n {
			if spaceRooted(edges) {
				out = append(out, append([]spaceArc(nil), edges...))
			}
			return
		}
		for u := -n; u <= n; u++ {
			if u == i+1 || u == -i-1 {
				continue
			}
			edges[i] = spaceArc{u, i}
			visit(i + 1)
		}
	}
	visit(0)
	return out
}

const spaceInf = 1 << 26

// Physical masks in these tests fit a single word. Count a nonempty
// column only after all groups on the same edge have been combined.
type spaceItems struct {
	rows            uint64
	terms, other, q int
}

func (x *spaceItems) put(i int, v int64) {
	if v == 0 {
		return
	}
	x.rows |= uint64(1) << i
	x.terms++
	if v == 1 || v == -1 {
		return
	}
	x.other++
	switch {
	case v >= -128 && v < 128:
		x.q = max(x.q, 1)
	case v >= -32768 && v < 32768:
		x.q = max(x.q, 2)
	case v >= -1<<31 && v < 1<<31:
		x.q = max(x.q, 4)
	default:
		x.q = 8
	}
}

func (x spaceItems) join(y spaceItems) spaceItems {
	return spaceItems{x.rows | y.rows, x.terms + y.terms, x.other + y.other, max(x.q, y.q)}
}

func (x spaceItems) subset(y spaceItems) bool {
	return x.rows&^y.rows == 0 && x.terms <= y.terms && x.other <= y.other && x.q <= y.q
}

func (x spaceItems) size(m, n, cols int) int {
	rows := bits.OnesCount64(x.rows)
	return min(16*rows+spaceID(n)*x.terms, 16*cols+spaceID(m)*x.terms) + x.q*x.other
}

type spacePair struct{ data, bias spaceItems }

func (x spacePair) join(y spacePair) spacePair {
	return spacePair{x.data.join(y.data), x.bias.join(y.bias)}
}

// Partition the entire word circle at the first offset of every run
// of equal storage classes. For d-b, decreasing through a breakpoint u
// changes class at b=d+1-u. The signed wrap itself stays in int64.
func spacePatterns(d []int64, group, start int, plain bool) []spacePair {
	points := [...]int64{-1 << 31, -32768, -128, -1, 0, 1, 2, 128, 32768, 1 << 31}
	var out []spacePair
	add := func(b int64) {
		var p spacePair
		p.bias.put(group, b)
		for i, v := range d {
			p.data.put(start+i, v-b)
		}
		// Monotone in every field, even after union with another edge.
		for _, old := range out {
			if old.data.subset(p.data) && old.bias.subset(p.bias) {
				return
			}
		}
		keep := out[:0]
		for _, old := range out {
			if !p.data.subset(old.data) || !p.bias.subset(old.bias) {
				keep = append(keep, old)
			}
		}
		out = append(keep, p)
	}
	add(0)
	if !plain {
		for _, u := range points {
			add(u)
			for _, v := range d {
				add(v + 1 - u)
			}
		}
	}
	return out
}

func spacePatternsFor(p spaceInput, e spaceArc) []spacePair {
	out := []spacePair{{}}
	first := 0
	for h, rows := range p.groups {
		d := make([]int64, len(rows))
		for i, row := range rows {
			d[i] = e.diff(row)
		}
		one := spacePatterns(d, h, first, p.plain)
		first += len(rows)
		next := make([]spacePair, 0, len(one)*len(out))
		for _, x := range out {
			for _, y := range one {
				next = append(next, x.join(y))
			}
		}
		out = next
	}
	return out
}

// Evaluate physical unions after each choice of a complete edge.
// There are no anchor or stream-layout assumptions in this reference.
func spaceBrute(p spaceInput, model spaceModel) int {
	m, n, g := p.dims()
	if m > 64 || g > 64 {
		panic("space oracle exceeds mask width")
	}
	best := spaceInf
	cache := map[spaceArc][]spacePair{}
	for _, tree := range spaceTrees(n) {
		send := 0
		for _, e := range tree {
			if e.parent != 0 {
				send += 8
			}
			if cache[e] == nil {
				cache[e] = spacePatternsFor(p, e)
			}
		}
		var visit func(int, spacePair, int, int)
		visit = func(i int, x spacePair, dc, bc int) {
			price := send + x.data.size(m, n, dc) + x.bias.size(g, n, bc) + model.base(m, n, g, dc > 0, bc > 0)
			if price >= best {
				return
			}
			if i == n {
				best = price
				return
			}
			for _, edge := range cache[tree[i]] {
				a, b := dc, bc
				if edge.data.terms > 0 {
					a++
				}
				if edge.bias.terms > 0 {
					b++
				}
				visit(i+1, x.join(edge), a, b)
			}
		}
		visit(0, spacePair{}, 0, 0)
	}
	return best
}

func TestPackSpaceDirections(t *testing.T) {
	for i, want := range []int{1, 5, 49, 729} {
		if got := len(spaceTrees(i + 1)); got != want {
			t.Fatal("signed trees", i+1, got, want)
		}
	}
	rows := make([][]int64, 17)
	for j := range rows {
		rows[j] = []int64{0, 128}
	}
	p := spaceInput{[][][]int64{rows}, true}
	if got := spaceBrute(p, spaceModel{}); got != 67 {
		t.Fatal("true directed optimum", got)
	}
	// Pricing the legal direction from 128 to 0 as if it were
	// available both ways gives 58, less than the attainable 67.
	for _, parent := range []int{1, -1} {
		if v := (spaceArc{parent, 1}).diff(rows[0]); v != 128 || int64(int8(v)) == v {
			t.Fatal("illegal direction")
		}
	}
	v := (spaceArc{2, 0}).diff(rows[0])
	if int64(int8(v)) != v || v != -128 || 16+len(rows)*2+8 != 58 {
		t.Fatal("reverse direction")
	}
}

func TestPackSpacePhysical(t *testing.T) {
	for _, tc := range []struct {
		d    int
		want int
	}{{256, 1}, {257, 2}, {65536, 2}, {65537, 4}} {
		if spaceID(tc.d) != tc.want {
			t.Fatal("index threshold", tc)
		}
	}
	// With one active row, the row layout wins even with 32-bit
	// column indices. With one active column the reverse is true.
	x := spaceItems{rows: 1, terms: 5, other: 1, q: 2}
	if got := x.size(5, 65537, 5); got != 38 {
		t.Fatal(got)
	}
	x.rows = 31
	if got := x.size(65537, 5, 1); got != 38 {
		t.Fatal(got)
	}
}
