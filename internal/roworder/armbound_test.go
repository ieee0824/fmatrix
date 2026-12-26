package roworder

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestARMExcessPotential(t *testing.T) {
	// Both sides are affine on each region. Also enumerate complete
	// rows and columns across boundaries and at the largest counts.
	check := func(x, y, full, base int64) {
		if full < base || 595584*(full-base) > 2176*base+8079*(x-y) {
			t.Fatalf("potential violation for %d,%d: %d vs %d", x, y, full, base)
		}
	}
	for i := 0; i <= 65535; i++ {
		k := int64(i)
		base := int64(6) + 9*k
		if i == 0 {
			base = 15
		} else if i == 1 {
			base++
		}
		check(0, k, int64(ARMStart(i)), base)
		for _, j := range []int{0, 1, 126, 127, 128, 253, 254, 255, 256, 257, 32768, 65535} {
			m := int64(j)
			check(k, m, int64(ARMChange(i, j)), 15+9*(k+m))
			check(m, k, int64(ARMChange(j, i)), 15+9*(k+m))
		}
	}
}

func TestARMShortEdges(t *testing.T) {
	var useful int
	for a := 1; a <= 257; a++ {
		for b := 1; b <= 257; b++ {
			for common := 0; common <= min(a, b); common++ {
				x, y := a-common, b-common
				if x+y == 0 {
					continue
				}
				if 2*common-a > 1 {
					useful++
					if ARMChange(x, y) != uint32(15+9*(x+y)) || ARMChange(x, y) >= ARMStart(b) {
						t.Fatalf("discount should retain %d -> %d with %d shared", a, b, common)
					}
				} else if ARMChange(x, y) < ARMStart(b) {
					t.Fatalf("unexpected saving %d -> %d with %d shared", a, b, common)
				}
			}
		}
	}
	t.Logf("%d profitable triples", useful)
}

// Try every permutation and every restart decision via the two costs of a
// step. The relaxed side deducts all wide surcharges, including at a start.
func allARMOrders(rows [][]uint16) (int64, int64) {
	best, simple := int64(1<<62), int64(1<<62)
	var visit func(int, int, int64, int64)
	visit = func(used, last int, total, estimate int64) {
		if used == (1<<len(rows))-1 {
			best, simple = min(best, total), min(simple, estimate)
			return
		}
		for i, r := range rows {
			if used&(1<<i) != 0 {
				continue
			}
			c, l := ARMStart(len(r)), ARMStart(len(r))
			if len(r) >= 32768 {
				l -= 5
			}
			if last >= 0 {
				x, y := Changes(rows[last], r)
				c = min(c, ARMChange(x, y))
				l = min(l, 15+9*uint32(x+y))
			}
			visit(used|(1<<i), i, total+int64(c), estimate+int64(l))
		}
	}
	visit(0, -1, 0, 0)
	return best, simple
}

func TestARMSharpRowLength(t *testing.T) {
	b := make([]uint16, 258)
	for i := range b {
		b[i] = uint16(i)
	}
	if c, l := allARMOrders([][]uint16{b[:130], b, b[128:]}); c != 3516 || l != 3510 {
		t.Fatalf("boundary example: %d vs %d", c, l)
	}
	rng := rand.New(rand.NewPCG(4, 128))
	for it := range 300 {
		lim := 257
		if it%2 == 0 {
			lim = 1000
		}
		rows := make([][]uint16, 2+rng.IntN(5))
		for i := range rows {
			if i > 0 && rng.IntN(5) == 0 {
				rows[i] = rows[rng.IntN(i)]
				continue
			}
			r := make([]uint16, rng.IntN(lim+1))
			off := rng.IntN(140)
			for j := range r {
				r[j] = uint16(j + off)
			}
			rows[i] = r
		}
		c, l := allARMOrders(rows)
		if c < l || 4653*c > 4670*l || lim == 257 && c != l {
			t.Fatalf("limit %d: %d vs %d", lim, c, l)
		}
	}
}

// Replace every vertex of a bipartite cubic graph by its three incidences.
// The useful transitions in the discount-one objective are exactly the
// triangle edges and the pairs of opposite incidences.
func TestARMFourEntryRows(t *testing.T) {
	type incidence struct{ u, v int }
	for _, size := range []int{4, 6, 8, 16} {
		d := make([][]uint16, 2*size)
		ids := map[incidence]uint16{}
		var pairs []incidence
		for u := range size {
			for _, j := range []int{0, 1, 3} {
				v := (u+j)%size + size
				n := uint16(len(pairs) / 2)
				ids[incidence{u, v}], ids[incidence{v, u}] = n, n
				d[u], d[v] = append(d[u], n), append(d[v], n)
				pairs = append(pairs, incidence{u, v}, incidence{v, u})
			}
		}
		var rows [][]uint16
		support := make([][]int, 3*size)
		for i, e := range pairs {
			w := d[e.v]
			extra := w[(slices.Index(w, ids[e])+1)%3]
			r := append(slices.Clone(d[e.u]), extra)
			slices.Sort(r)
			rows = append(rows, r)
			for _, k := range r {
				support[k] = append(support[k], i)
			}
		}
		seen := map[string]bool{}
		for _, s := range support {
			key := fmt.Sprint(s)
			if len(s) != 8 || seen[key] {
				t.Fatal("column multiplicity", key)
			}
			seen[key] = true
		}
		for i, a := range pairs {
			for j, b := range pairs[:i] {
				x, y := Changes(rows[i], rows[j])
				useful := ARMChange(x, y) < ARMStart(4)
				if useful != (a.u == b.u || a.u == b.v && a.v == b.u) {
					t.Fatal("unexpected incidence", a, b)
				}
			}
		}
	}
}
