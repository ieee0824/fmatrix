package rowsum

import (
	"math/bits"
	"testing"
)

// With row pairs as candidates, four support-three choices can block
// the best local choices in 24 edge-disjoint copies of abc,abc,ab.
func sharpGraph(t *testing.T) ([]uint64, []uint64, relation) {
	t.Helper()
	r, c := make([]uint64, 44), make([]uint64, 48)
	g := relation{rows: 44, cols: 48}
	insert := func(y, x int) {
		if r[y]>>x&1 != 0 {
			t.Fatal("repeated cell", y, x)
		}
		r[y] |= 1 << x
		c[x] |= 1 << y
		g.edges = append(g.edges, edge{y, x})
	}
	for s := range 4 {
		for x := range 6 {
			i, j := x/3, x%3
			l := int([3]string{"0011", "0101", "0110"}[j][s] - '0')
			w := int([3]string{"0101", "0011", "0011"}[j][s] - '0')
			u, v, z := 2*s+i, 8+2*x+w, 20+6*s+x
			a, b, d := 2*x+l, 12+3*s+(j+i*s)%3, 24+6*s+x
			for _, y := range []int{u, v, z} {
				insert(y, a)
				insert(y, b)
				if y != z {
					insert(y, d)
				}
			}
		}
	}
	return r, c, g
}

func commonCounts(v []uint64) [10]int {
	var h [10]int
	for i, a := range v {
		for _, b := range v[:i] {
			h[bits.OnesCount64(a&b)]++
		}
	}
	return h
}

func profileBound(a relation) int {
	x, y, rev, _, _ := adjacent(a, 1<<60)
	if rev {
		x, y = y, x
	}
	return profileLower(x, y)
}

// Independent replay. A tie is legal only if the selected support is
// maximal in both orientations. The program need not use these ties.
func TestSharpGreedy(t *testing.T) {
	rows, cols, a := sharpGraph(t)
	if len(a.edges) != 192 {
		t.Fatal(a)
	}
	direct := len(a.edges) - a.rows
	upper := 0
	for i, r := range rows {
		d := bits.OnesCount64(r)
		if i < 8 && d != 9 || i >= 8 && i < 20 && d != 6 || i >= 20 && d != 2 {
			t.Fatal(i, d)
		}
		upper += d - (d+2)/3
	}
	hist := commonCounts(cols)
	// A gate can cover at most one occurrence per selected pair
	// per output. Fill the largest capacities first.
	if upper != 120 || hist[3] != 24 || hist[2] < 24 {
		t.Fatal(upper, hist)
	}
	proof := 120 - 24 - 24
	build := 24*2 + 8*2 + 12
	if proof != 72 || build != direct-proof {
		t.Fatal(proof, build)
	}

	if commonCounts(rows) != [10]int{672, 192, 54, 28} || hist != [10]int{750, 288, 66, 24} {
		t.Fatal(hist)
	}
	if bound := profileBound(a); bound != 76 {
		t.Fatal(bound)
	}

	gain := 0
	for j := range 10 {
		if j == 4 && (commonCounts(rows) != [10]int{724, 168, 54} || commonCounts(cols) != [10]int{858, 216, 54}) {
			t.Fatal("intermediate")
		}
		y := 2 * j
		hit := rows[y] & rows[y+1]
		f := bits.OnesCount64(hit)
		if j < 4 && f != 3 || j >= 4 && f != 2 {
			t.Fatal(j, hit)
		}
		for _, lines := range [][]uint64{rows, cols} {
			for size, n := range commonCounts(lines) {
				if n > 0 && size > f {
					t.Fatal("nonmaximum", j, size)
				}
			}
		}
		for z := hit; z != 0; z &= z - 1 {
			x := bits.TrailingZeros64(z)
			cols[x] &^= uint64(3) << y
		}
		rows[y] &^= hit
		rows[y+1] &^= hit
		gain += f - 1
	}
	if commonCounts(rows) != [10]int{778, 168} || commonCounts(cols) != [10]int{912, 216} || 36*gain != 7*proof {
		t.Fatal(gain)
	}
	t.Log("direct", direct, "optimum", build, "saved", proof, "greedy saved", gain)
}

// Scalar parts of the packing proof. The size inequality for s>=6
// repeats with a gain of at least 12 every two more leaves. For t>=7
// the cost per unit of gain is decreasing.
func TestPackingConstants(t *testing.T) {
	last := [2]int{}
	for s := 1; s <= 200; s++ {
		e := func(j int) int { return max(0, (s-j+2)/2) }
		v2 := s - 1
		if s >= 3 && s <= 5 {
			v2 = s
		}
		gap := 50*e(2) + 20*v2 + 30*e(3) + 13*e(4) + 6*(s/7) + 9*e(5) + 6*e(6) + 4*e(7) - 70*(s-1)
		if gap < 0 || s >= 8 && gap-last[s%2] < 12 {
			t.Fatal(s, gap, last)
		}
		last[s%2] = gap
	}
	for n := 2; n <= 1000; n++ {
		v := []int{0, 0, 90, 120, 135, 144, 150, 154}[min(n, 7)]
		if 2*n*v > 360*(n-1) {
			t.Fatal(n)
		}
	}
}

func TestProfileOracle(t *testing.T) {
	o := allFour()
	tight := 0
	for v := range 1 << 16 {
		r := []int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12}
		d := o.cost(r)
		b := profileBound(fromMasks(r, 4))
		if b > d || b < 0 {
			t.Fatal(v, r, d, b)
		}
		if b == d {
			tight++
		}
	}
	for set := range len(o.best) {
		var rows []int
		for m, q := range o.bit {
			if set&q != 0 {
				rows = append(rows, m)
			}
		}
		if b := profileBound(fromMasks(rows, 4)); b > o.cost(rows) || b < 0 {
			t.Fatal(set, rows, b)
		}
	}
	t.Log("both profiles tight", tight, "of 65536")
}
