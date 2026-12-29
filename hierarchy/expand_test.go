package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"testing"
)

func TestExpand(t *testing.T) {
	rng := rand.New(rand.NewPCG(131, 6))
	for _, b := range []int{2, 6, 8, 14, 36} {
		n := b * b
		var a []int64
		if b == 36 {
			if testing.Short() {
				continue
			}
			a = sumcases.HiddenHierarchy(6)
		} else if b == 2 {
			a = make([]int64, n*n)
		} else {
			a = sample(b, (b/2-1)/2, rng)
		}
		for depth := range 2 {
			p, err := CompileWith(a, n, Options{MaxDepth: depth})
			if err != nil {
				t.Fatal(err)
			}
			initial := p.Stats()
			dense := p.ExpandTransfers()
			q, err := dense.Refit(a)
			if err != nil {
				t.Fatal(b, depth, err)
			}
			s := dense.Stats()
			want := 3 * b * b * b
			if b == 2 {
				want = n * n
			}
			if b == 36 && depth == 0 {
				want = 93312
			}
			// A full m-by-m transfer needs m fewer additions than
			// multiplies. There are 4b transfers at every internal node.
			adds := want - n
			if b != 2 {
				adds -= 2 * n
			}
			if b == 36 && depth == 0 {
				adds -= 4 * n
			}
			if initial != p.Stats() || q.Stats() != s || dense.ExpandTransfers().Stats() != s || s.Multiplies != want || s.Additions != adds || s.Transfers != initial.Transfers || s.Corrections != 0 || dense.WorkLen() != p.WorkLen() || dense.RetainedBytes() != q.RetainedBytes() {
				t.Fatal(b, depth, initial, s, q.Stats(), want)
			}
			check(t, a, q, 4, true)
			check(t, a, dense, 1, true)
			check(t, a, p, 2, true)
			t.Log("order", n, "depth", s.Levels, "dense transfers", s.Multiplies, "sparse", initial.Multiplies, "bytes", dense.RetainedBytes(), p.RetainedBytes())
		}
	}
	var zero *Matrix
	if zero.ExpandTransfers() != nil {
		t.Fatal("nil plan")
	}
}
