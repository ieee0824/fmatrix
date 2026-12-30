package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent dense oracle for signed forests. Permute the vertices
// so neither original axis has to use a topological physical order.
func TestTwinChainsRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(0xceb, 0x3d9))
	for trial := range 128 {
		m, n := 1+rng.IntN(16), 1+rng.IntN(19)
		p := &TwinPlan{m: m, n: n}
		a := make([]int64, m*n)
		for _, k := range rng.Perm(m * n)[:rng.IntN(m*n+1)] {
			x := int64(rng.Uint64() | 1)
			if trial%3 == 0 {
				x = -1 << 63
			} else if trial%3 == 1 {
				x = int64(1 - 2*rng.IntN(2))
			}
			a[k] = x
			p.terms = append(p.terms, twinTerm{int32(k / n), int32(k % n), x})
		}
		for axis, size := range []int{m, n} {
			order := rng.Perm(size)
			for k, i := range order {
				if k == 0 || rng.IntN(5) == 0 {
					continue
				}
				j, s := order[rng.IntN(k)], 1-2*rng.IntN(2)
				if axis == 0 {
					p.row = append(p.row, twinStep{int32(i), int32((j + 1) * s)})
					for u := range n {
						a[i*n+u] += int64(s) * a[j*n+u]
					}
				} else {
					p.col = append(p.col, twinStep{int32(j), int32((i + 1) * s)})
					for u := range m {
						a[u*n+i] += int64(s) * a[u*n+j]
					}
				}
			}
		}
		slices.Reverse(p.col)
		r, c, z := slices.Clone(p.row), slices.Clone(p.col), slices.Clone(p.terms)
		q := p.Chains()
		if q == p || q.m != m || q.n != n || q.Lower() != p.Lower() ||
			q.RowLinks() != len(r) || q.ColLinks() != len(c) ||
			len(q.terms) > 4*len(z) || cap(q.terms) != len(q.terms) ||
			!slices.Equal(r, p.row) || !slices.Equal(c, p.col) || !slices.Equal(z, p.terms) {
			t.Fatal("size, price or mutation", trial)
		}
		seen := make([]bool, m*n)
		for _, e := range q.terms {
			at := int(e.row)*n + int(e.col)
			if e.value == 0 || seen[at] {
				t.Fatal("zero or duplicate", e)
			}
			seen[at] = true
		}
		again := q.Chains()
		if !slices.Equal(q.row, again.row) || !slices.Equal(q.col, again.col) ||
			!slices.Equal(q.terms, again.terms) {
			t.Fatal("not stable", trial)
		}
		buf := make([]int64, max(m, n)*n)
		for i := range n {
			buf[i*n+i] = 1
		}
		if err := q.Mul(buf[:m*n], buf[:n*n], n, make([]int64, q.WorkLen(n))); err != nil ||
			!slices.Equal(buf[:m*n], a) {
			t.Fatal("identity panel", trial, m, n, err)
		}
	}
}

func TestTwinChainsCancellation(t *testing.T) {
	for _, x := range []int64{7, -1 << 63} {
		p := &TwinPlan{
			m: 3, n: 3,
			row:   []twinStep{{1, -1}, {2, 1}},
			col:   []twinStep{{0, -3}, {0, 2}},
			terms: []twinTerm{{1, 1, x}, {1, 2, -x}, {2, 1, -x}, {2, 2, x}},
		}
		q := p.Chains()
		if !slices.Equal(q.terms, []twinTerm{{1, 1, x}}) {
			t.Fatal("failed to cancel four corners", q.terms)
		}
	}
}

func TestTwinChainsRecognized(t *testing.T) {
	if (*TwinPlan)(nil).Chains() != nil {
		t.Fatal("nil receiver")
	}
	for _, a := range [][]int64{
		make([]int64, 20),
		{0, -3, 3, 1, 0, 0, 3, -3, -1, 0, 0, -1, 1, 1, 0, 0, 0, 0, 0, 0},
	} {
		p, ok, err := RecognizeTwin(a, 4, 5)
		if !ok || err != nil {
			t.Fatal("recognition", ok, err)
		}
		q := p.Chains()
		if q.Lower() != p.Lower() {
			t.Fatal("lost bound")
		}
		checkTwin(t, q, a, 4, 5, false)
	}
}

func TestTwinChainsStar(t *testing.T) {
	for _, leaves := range []int{5, 9, 31, 129} {
		p := &TwinPlan{m: leaves + 1, n: leaves + 1, bound: 4*leaves + 2}
		p.terms = []twinTerm{{0, 0, 1}}
		for u := range leaves {
			i := int32(u + 1)
			p.row = append(p.row, twinStep{i, 1})
			p.col = append(p.col, twinStep{0, i + 1})
			p.terms = append(p.terms, twinTerm{i, int32(2*u%leaves + 1), 1})
		}
		q := p.Chains()
		h, k := q.Operations()
		if h != 4*leaves-3 || h+k != 10*leaves-6 || q.Lower() != p.bound {
			t.Fatal("star", leaves, h, k, q.Lower())
		}
	}
}

func TestTwinChainsDeepSparse(t *testing.T) {
	const n = 8192
	p := &TwinPlan{m: n, n: n, terms: []twinTerm{{0, 0, 3}}}
	for i := int32(1); i < n; i++ {
		p.row = append(p.row, twinStep{i, -i})
		p.col = append(p.col, twinStep{n - 1 - i, n + 1 - i})
	}
	q := p.Chains()
	if !slices.Equal(q.row, p.row) || !slices.Equal(q.col, p.col) || !slices.Equal(q.terms, p.terms) {
		t.Fatal("deep sparse chains")
	}
}
