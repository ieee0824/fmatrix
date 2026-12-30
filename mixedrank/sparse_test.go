package mixedrank

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPriceSeparation(t *testing.T) {
	d := Shape{6, 6, 2, 2}
	a := make([]uint16, 0, 36)
	for _, c := range "111121211112121221112222111212221211" {
		a = append(a, uint16(c-'0'))
	}
	var dense, sparse []int
	for mask := 0; mask < 512; mask++ {
		side := make([]bool, 9)
		for i := range side {
			side[i] = mask>>i&1 != 0
		}
		p, s, err := Compile(a, d, Split{ByRow: side})
		if err != nil {
			t.Fatal(err)
		}
		q := p.Sparse()
		if q.Multiplies() < 30 || s.Multiplies < 32 {
			t.Fatal("lower", mask, s, q.Multiplies())
		}
		if q.Multiplies() == 30 {
			sparse = append(sparse, mask)
			if s.Multiplies != 36 || s.Rank != 12 {
				t.Fatal(mask, s)
			}
		}
		if s.Multiplies == 32 {
			dense = append(dense, mask)
			if q.Multiplies() != 32 || s.Rank != 14 {
				t.Fatal(mask, s, q.Multiplies())
			}
		}
	}
	if !slices.Equal(sparse, []int{0}) || !slices.Equal(dense, []int{259, 385, 387, 392, 403, 424, 428}) {
		t.Fatal(dense, sparse)
	}
	checkSparseOpt(t, a, d, 30)
}

func checkSparseOpt(t *testing.T, a []uint16, d Shape, want int) {
	t.Helper()
	split, lb, err := ComponentCut(a, d)
	if err != nil || lb != want {
		t.Fatal("cut", lb, want, err)
	}
	p, s, err := Compile(a, d, split)
	if err != nil {
		t.Fatal(err)
	}
	q := p.Sparse()
	if q.Multiplies() != want || q.Additions() != want-d.Rows || q.RetainedBytes() == 0 {
		t.Fatal("sparse", s, q.Multiplies(), want, q.Additions())
	}
	checkField(t, q, d, a)
	t.Log("dimension", d.Rows, "dense", s.Multiplies, "sparse", q.Multiplies(), "proved", lb)
}

func TestComponentCut(t *testing.T) {
	for _, s := range []int{2, 3} {
		u, b := s*s, s*s*s
		n := b * b
		h := b * (u*u + b - u)
		a := sumcases.RankGap(s)
		d := Shape{n, n, b, b}
		checkSparseOpt(t, a, d, (b-1)*h+b*n)
	}

	for _, b := range []int{7, 9, 11, 15, 23, 31} {
		n := b * b
		d := Shape{n, n, b, b}
		a := sumcases.MixedRankTwo(b)
		checkSparseOpt(t, Project(a), d, 2*n*(3*b-4))
		for _, mode := range []Mode{RowsOnly, ColsOnly} {
			p, s, _, err := CompileInteger(a, d, Options{Mode: mode})
			if err != nil || s.Fallbacks != 0 {
				t.Fatal(b, mode, s, err)
			}
			want := n * (b*b + 5*b - 6) / 2
			if mode == ColsOnly {
				want = n * (b*b + 7*b - 10) / 2
			}
			if got := p.Sparse().Multiplies(); got != want {
				t.Fatal(b, mode, got, want)
			}
		}
	}
}

func TestSparseProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(105, 20261229))
	trials, pruned, empty := 0, 0, 0
	for rep := range 520 {
		h, w := rng.IntN(4)+1, rng.IntN(5)+1
		d := Shape{h * (rng.IntN(5) + 1), w * (rng.IntN(6) + 1), h, w}
		a := make([]int64, d.Rows*d.Cols)
		for i := range a {
			switch rep % 6 {
			case 0:
				a[i] = int64(rng.Uint64())
			case 1:
				a[i] = int64(rng.IntN(3) - 1)
			case 2:
				if rng.IntN(8) == 0 {
					a[i] = 1
				}
			case 3:
				a[i] = Prime * int64(rng.IntN(17))
			case 4:
				a[i] = int64(rng.IntN(3))
			}
		}
		residue := Project(a)
		cut, lb, err := ComponentCut(residue, d)
		if err != nil {
			t.Fatal(err)
		}

		random := make([]bool, len(cut.ByRow))
		for j := range random {
			random[j] = rng.IntN(2) == 1
		}
		for _, x := range []Split{cut, {ByRow: random}} {
			p, s, err := Compile(residue, d, x)
			if err != nil {
				t.Fatal(err)
			}
			q := p.Sparse()
			if q.Multiplies() > s.Multiplies || q.Multiplies() < lb || q.Additions() < 0 || q.Additions() > s.Additions {
				t.Fatal("bounds", d, q.Multiplies(), s, lb)
			}
			if q.Multiplies() < s.Multiplies {
				pruned++
			}
			if q.active < s.ContributingRows {
				empty++
			}
			checkField(t, q, d, residue)
			i, si, err := CompileLifted(a, d, x)
			if err != nil {
				t.Fatal(err)
			}
			j := i.Sparse()
			if j.Multiplies() < lb || j.Multiplies() > si.Multiplies || j.Additions() > si.Additions {
				t.Fatal(j.Multiplies(), si, lb)
			}
			y, z, rhs := make([]int64, 4*d.Rows), make([]int64, 4*d.Rows), make([]int64, 4*d.Cols)
			work := make([]int64, j.WorkLen())
			for k := range z {
				z[k] = -908
			}
			for k := range rhs {
				rhs[k] = int64(rng.Uint64())
			}
			if i.Mul(y, rhs, 4, work) != nil || j.Mul(z, rhs, 4, work) != nil || !slices.Equal(y, z) {
				t.Fatal("integer sparse", d, x, y, z)
			}
			trials++
		}
	}
	if empty == 0 || pruned == 0 {
		t.Fatal(pruned, empty)
	}
	t.Log("programs", trials, "pruned", pruned, "fewer active outputs", empty)
}
