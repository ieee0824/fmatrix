package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate all assignments, even equivalent permutations of the colors.
// No graph, ordering heuristic, first-row pins or linear algebra is used.
func trialColors(a []int8, m, k int, g []atom, h int) bool {
	cover := make([][]int, h)
	for i := range cover {
		cover[i] = make([]int, m)
	}
	width := make([]int, h)
	var rec func(int) bool
	rec = func(v int) bool {
		if v == len(g) {
			for _, counts := range cover {
				for _, n := range counts {
					if n != 1 {
						return false
					}
				}
			}
			return true
		}
		for c := range h {
			w := len(g[v].columns)
			if width[c]+w > 16 {
				continue
			}
			width[c] += w
			valid := true
			for i := range m {
				for _, j := range g[v].columns {
					cover[c][i] += int(a[i*k+int(j)])
				}
				valid = valid && cover[c][i] <= 1
			}
			if valid && rec(v+1) {
				return true
			}
			for i := range m {
				for _, j := range g[v].columns {
					cover[c][i] -= int(a[i*k+int(j)])
				}
			}
			width[c] -= w
		}
		return false
	}
	return rec(0)
}

func TestColoringCompleteSmallGraphs(t *testing.T) {
	// All labelled nonempty graphs on 5 vertices as degree-two rows.
	var edges []int
	for x := range 32 {
		if bits.OnesCount(uint(x)) == 2 {
			edges = append(edges, x)
		}
	}
	for s := 1; s < 1<<len(edges); s++ {
		var rows []int
		for j, x := range edges {
			if (s>>j)&1 != 0 {
				rows = append(rows, x)
			}
		}
		a := binaryRows(5, rows)
		g := []atom{{columns: []byte{0}}, {columns: []byte{1}}, {columns: []byte{2}}, {columns: []byte{3}}, {columns: []byte{4}}}
		var other []atom
		h := 2
		for i := range g {
			if balanced(a, len(rows), 5, g[i:i+1]) {
				h -= g[i].ones
			} else {
				other = append(other, g[i])
			}
		}
		want := trialColors(a, len(rows), 5, other, h)
		p, info := colorClasses(a, len(rows), 5, g, 1000)
		if (p != nil) != want || !want && info.Status != "impossible" {
			t.Fatalf("edges=%v got %+v want %t", rows, info, want)
		}
	}
}

func TestColorConstraints(t *testing.T) {
	a := binaryRows(4, []int{3, 12})
	g := []atom{{columns: []byte{0}}, {columns: []byte{1}}, {columns: []byte{2}}, {columns: []byte{3}}}
	if _, info := colorClasses(a, 2, 4, g, 0); info.Status != "budget" || info.Steps != 0 {
		t.Fatal(info)
	}
	if _, info := colorClasses(a, 2, 4, g, 2); info.Status != "colored" || info.Steps != 2 {
		t.Fatal(info)
	}
	if _, _, err := CompareColored(a, 2, 4, -1); err != ErrShape {
		t.Fatal(err)
	}
	x := binaryRows(5, []int{3, 5, 6, 24})
	if _, info, err := CompareColored(x, 4, 5, 200); err != nil || info.Status != "multiple" {
		t.Fatal(info, err)
	}
	// Two rows have one entry each, in disjoint classes too wide to merge.
	classes := []atom{{columns: []byte{0, 1, 2, 3, 4, 5, 6, 7}}, {columns: []byte{8, 9, 10, 11, 12, 13, 14, 15, 16}}}
	if _, info := colorClasses(binaryRows(17, []int{1, 256}), 2, 17, classes, 32); info.Status != "impossible" {
		t.Fatal(info)
	}
}

func TestColoringOneHot(t *testing.T) {
	r := rand.New(rand.NewPCG(444541, 428))
	for _, k := range []int{12, 24, 48, 96, 192, 255} {
		const m = 257
		perm := r.Perm(k)
		a := make([]int8, m*k)
		for i := range m {
			// The first two features share an extra equality modulo two.
			sum := 0
			for j := 0; j < k; j += 3 {
				v := r.IntN(3)
				if j == 3 && (v != 0) != (sum != 0) {
					v = 0
					if sum != 0 {
						v = 1 + r.IntN(2)
					}
				}
				a[i*k+perm[j+v]] = 1
				sum = v
			}
		}
		z, info, err := CompareColored(a, m, k, DefaultBudget)
		if err != nil || info.Status != "colored" || info.Steps > DefaultBudget {
			t.Fatalf("k=%d, %#v, %v", k, info, err)
		}
		b := make([]int8, k*4)
		for j := range b {
			b[j] = int8(r.Uint32())
		}
		want := reference(a, b, m, k)
		check(t, z.Group4, b, want)
		check(t, z.Group8, b, want)
		if z.Changed {
			p := z.Group4.(*reordered)
			cp := slices.Clone(p.order)
			slices.Sort(cp)
			for j, x := range cp {
				if j != int(x) {
					t.Fatal("lost column")
				}
			}
			if p.p.Slots() != k/3 || total(z.Group4) >= total(z.Plain4) {
				t.Fatal("unexpected slots or cost")
			}
		}
	}
}
