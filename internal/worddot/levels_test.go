package worddot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLevelsFourColumns(t *testing.T) {
	a := []int8{7, 6, 5, 1, -1, -6, -8, -8}
	x := rotations()
	p, err := PackLevels(a, 1, 8, 4, 8)
	if err != nil || p.Bytes() != 25 {
		t.Fatal(p, err)
	}
	tr, _, ok := choose(x, 4, 0, 4, 4, 0, 8, Budget, false, p.rule(0))
	if !ok || tr.width != 32 {
		t.Fatal(tr)
	}
	s := centeredEdge(x, 4, 0, 0, 8, 0, -1, 1, Budget, 4, p.rule(0))
	if s.pos != 127 || s.neg != 126 {
		t.Fatal(s)
	}
	dst := make([]int32, 4)
	count, err := p.MulTree(dst, x, 4, 4, Budget, false, make([]uint32, p.WorkLen(8)))
	if err != nil || count.Together != 1 || !slices.Equal(dst, dense(a, x, 1, 8, 4)) {
		t.Fatal(err, count, dst)
	}
}

// Use minimum and maximum over every feasible left row. Test rank
// constraints using sorted values rather than the threshold-count code.
func TestLevelBounds(t *testing.T) {
	r := rand.New(rand.NewPCG(5515, 53))
	tested := 0
	for k := 1; k <= 5; k++ {
		for iter := range 150 {
			const m = 3
			a := make([]int8, k*m)
			x := make([]int8, k)
			var pp, nn int
			var plus, minus [2]int
			for i := range m {
				var pos, neg []int
				var p, n int
				for j := range k {
					v := r.IntN(4) - 2
					a[i*k+j] = int8(v)
					p += max(v, 0)
					n += max(-v, 0)
					pos = append(pos, max(v, 0))
					neg = append(neg, max(-v, 0))
				}
				pp, nn = max(pp, p), max(nn, n)
				slices.Sort(pos)
				slices.Sort(neg)
				for q := range k / 2 {
					plus[q] = max(plus[q], pos[k-q-1])
					minus[q] = max(minus[q], neg[k-q-1])
				}
			}
			for i := range x {
				x[i] = int8(r.IntN(19) - 9)
			}
			l, err := PackLevels(a, m, k, 2, 8)
			if err != nil {
				t.Fatal(err)
			}
			got := centeredEdge(x, 1, 0, 0, k, 0, -1, 1, Budget, 2, l.rule(0))
			var low, high int32
			for code := range 1 << (2 * k) {
				var pos, neg [5]int
				var p, n int
				var value int32
				for j, y := range x {
					v := (code>>(2*j))&3 - 2
					pos[j] = max(v, 0)
					neg[j] = max(-v, 0)
					p += pos[j]
					n += neg[j]
					value += int32(v) * (int32(y) - got.center)
				}
				if p > pp || n > nn {
					continue
				}
				slices.Sort(pos[:k])
				slices.Sort(neg[:k])
				fits := true
				for q := range k / 2 {
					fits = fits && pos[k-q-1] <= plus[q] && neg[k-q-1] <= minus[q]
				}
				if fits {
					low = min(low, value)
					high = max(high, value)
				}
			}
			if int32(got.pos) != high || int32(got.neg) != -low {
				t.Fatal(k, iter, a, x, l.rule(0), got, low, high)
			}
			tested++
		}
	}
	t.Log("rank-limited intervals", tested)
}

func TestLevelProducts(t *testing.T) {
	const m = 7
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 3, 7, 8, 24, 31, 32, 33, 257, 545} {
			for _, n := range []int{3, 4, 7} {
				a, x := sample(w, m, k, n)
				for i := range a {
					if i%5 != 0 {
						a[i] /= 2
					}
				}
				q := PanelLen(w)
				l, err := PackLevels(a, m, k, w, q)
				if err != nil {
					t.Fatal(err)
				}
				if l.Bytes() != m*((k+7)/8)*w+(2*m+4+(1<<w)-1)*((k+q-1)/q) {
					t.Fatal(l.Bytes())
				}
				dst := make([]int32, m*n)
				_, err = l.MulTree(dst, x, n, 4, Budget, false, make([]uint32, l.WorkLen(8)))
				if err != nil || !slices.Equal(dst, dense(a, x, m, k, n)) {
					t.Fatal(w, k, n, err)
				}
			}
		}
	}
}
