package main

import (
	"slices"
	"testing"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

// One identity RHS compares every individual coefficient at once.
// An unrelated full-width vector also checks modular arithmetic.
func blindIdentity(t *testing.T, a []int64, m, n, damage int) *orbit.BlindPlan {
	t.Helper()
	x := make([]int64, n*n)
	y := make([]int64, m*n)
	for i := range n {
		x[i*n+i] = 1
	}
	left := slices.Clone(a)
	p, err := orbit.CompileBlind(left, m, n, damage)
	if err != nil {
		t.Fatal(err)
	}
	clear(left)
	if err = p.Mul(y, x, n, make([]int64, p.WorkLen(n))); err != nil || !slices.Equal(y, a) {
		t.Fatalf("standard basis %d by %d, plan %+v, err %v", m, n, p.Stats(), err)
	}
	for j := range n {
		x[j] = int64(j*37%103 - 52)
	}
	x[0] = -1 << 63
	x[n-1] = 1<<63 - 1
	if err = p.Mul(y[:m], x[:n], 1, make([]int64, p.WorkLen(1))); err != nil {
		t.Fatal(err)
	}
	for i := range m {
		var want int64
		for j := range n {
			want += a[i*n+j] * x[j]
		}
		if y[i] != want {
			t.Fatalf("row %d got %d want %d", i, y[i], want)
		}
	}
	return p
}

func TestBlindBasisGrid(t *testing.T) {
	t.Log("n,damage,groups,group_terms,cell_terms,initial_edits,pairs,mul,add,total,retained_B,work_one_B")
	cases := []struct {
		q, e, group, cell, edits, pairs, prod, add int
	}{
		{4, 0, 0, 36, 1, 0, 17, 97},
		{4, 1, 0, 0, 0, 0, 256, 256},
		{8, 0, 92, 66, 1, 0, 33, 411},
		{8, 1, 89, 194, 2, 59, 103, 478},
		{12, 0, 215, 143, 1, 0, 39, 931},
		{12, 1, 214, 430, 2, 141, 186, 1077},
		{16, 0, 383, 255, 1, 0, 51, 1659},
		{16, 1, 383, 765, 2, 255, 307, 1915},
	}
	for _, f := range cases {
		if testing.Short() && f.q > 8 {
			continue
		}
		n := f.q * f.q
		a, _, _ := matrixcases.BasisGrid(f.q, f.e > 0)
		p := blindIdentity(t, a, n, n, f.e)
		s := p.Stats()
		prod, add := p.Operations()
		t.Logf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", n, f.e, s.Groups, s.GroupTerms, s.CellTerms, s.InitialEdits, s.Pairs, prod, add, prod+add, p.RetainedBytes(), 8*p.WorkLen(1))
		if prod != f.prod || add != f.add || s.GroupTerms != f.group || s.CellTerms != f.cell || s.InitialEdits != f.edits || s.Pairs != f.pairs {
			t.Fatalf("independent fixture %+v, got %+v with %d+%d", f, s, prod, add)
		}
		if f.q == 4 && f.e == 1 {
			if !s.Dense {
				t.Fatal("small failed recovery should use dense path")
			}
		} else if s.Dense || !s.Polynomial || !s.Progression || s.Groups != 4*f.q || s.Pivot != 1 || s.Rejected != 0 {
			t.Fatal("recovery", f, s)
		}
	}
}

// The first difference has no slope. Later steps have both signs,
// irregular group coordinates, shared and individual perturbations,
// and one arbitrarily damaged cell per observed column.
func TestBlindIrregular(t *testing.T) {
	const m, n, seed = 173, 97, 43
	u := []int{0, 1, 3, 7, 9, 11, 13, 15, 17, 19, 25}
	g := len(u)
	for _, concentrated := range []bool{false, true} {
		a := make([]int64, m*n)
		for row := range m {
			i := (23*row + seed) % m
			values := make([]int64, n)
			values[0] = int64((i + 1) * 10000)
			for t := 0; t < n-1; t++ {
				b := 3 + (17*t+seed)%11
				if t%7 == 0 {
					b = 0
				} else if t%2 == 1 {
					b = -b
				}
				v := 2000 + (23*t+seed)%113 + b*u[i%g]
				if i%g == (5*t+seed)%g {
					if t%2 == 1 {
						v += 53
					} else {
						v -= 41
					}
				}
				if i == (31*t+seed)%m {
					v -= 17
				}
				values[t+1] = values[t] + int64(v)
			}
			for col := range n {
				j := (7*col + seed) % n
				v := values[j]
				if (i%3 != 0) != (j%2 != 0) {
					v = -v
				}
				if concentrated && row == 0 || !concentrated && row == (7*col+seed)%m {
					v = int64(1-col*col*101) - v
				}
				a[row*n+col] = v
			}
		}
		p := blindIdentity(t, a, m, n, 1)
		s := p.Stats()
		if s.Dense || s.Polynomial || s.Pivot != 2 || s.Groups != g || s.GroupTerms != 96 {
			t.Fatal(s)
		}
		prod, add := p.Operations()
		if concentrated {
			if s.Rejected != 1 || s.CellTerms != 191 || prod != 589 || add != 759 {
				t.Fatal(s, prod, add)
			}
		} else if s.Rejected != 0 || s.CellTerms != 288 || prod != 591 || add != 761 {
			t.Fatal(s, prod, add)
		}
	}
}

// One group mimics another for 57 of 96 transitions. The last case
// has only a single informative transition in the common trend.
func TestBlindSplit(t *testing.T) {
	const size, n = 48, 97
	const m = 16 * size
	for _, f := range []struct {
		extra, single bool
		groups, terms int
	}{{false, false, 16, 39}, {true, false, 16, 135}, {true, true, 17, 134}} {
		a := make([]int64, m*n)
		for i := range m {
			values := make([]int64, n)
			values[0] = int64(10000 * (i + 1))
			for t := 1; t < n; t++ {
				c := i / size
				if c == 1 && t <= 57 {
					c = 0
				}
				extra := (2*t + 1) * c
				if f.single && t > 1 {
					extra = 0
					if c == 1 {
						extra = 73
					}
				}
				if f.extra && i == t*13%m {
					extra += 19
				}
				values[t] = values[t-1] + int64(5000+t+extra)
			}
			for j := range n {
				a[(m-1-i)*n+j] = values[(11*j+4)%n]
			}
		}
		p := blindIdentity(t, a, m, n, 0)
		s := p.Stats()
		if s.Dense || s.Depth != 1 || s.Groups != f.groups || s.GroupTerms+s.CellTerms != f.terms {
			t.Fatal(f, s)
		}
	}
}
