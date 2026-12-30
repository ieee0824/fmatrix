package productgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func symbolGrid(widths []int, seed uint64) ([]int64, int) {
	n := 1
	for _, w := range widths {
		n *= w
	}
	a := make([]int64, n*n)
	r := rand.New(rand.NewPCG(seed, 37))
	row, col := r.Perm(n), r.Perm(n)
	// The binary interactions 21/10 and 8/3 are non-integral.
	table := [2][4]int64{{3, 2, 5, 7}, {4, 3, 1, 2}}
	for i := range n {
		for j := range n {
			x, y := row[i], col[j]
			q := int64(42 * (i%11 + 1) * (j%17 + 1))
			if (i%3 == 0) != (j%5 == 1) {
				q = -q
			}
			for h, w := range widths {
				u, v := x%w, y%w
				if w == 2 {
					q *= table[h%2][2*u+v]
				} else if u == v {
					q *= int64(2 + u + h)
				}
				x /= w
				y /= w
			}
			a[i*n+j] = q
		}
	}
	return a, n
}

func TestFlexible(t *testing.T) {
	for _, widths := range [][]int{
		{2}, {3}, {2, 2}, {3, 4}, {2, 2, 9}, {2, 3, 2, 4, 2}, {2, 2, 2, 2, 2, 2, 2, 2},
	} {
		for seed := range uint64(7) {
			a, n := symbolGrid(widths, seed)
			c := slices.Clone(a)
			p, e := CompileFlexible(c, n)
			if e != nil || !slices.Equal(a, c) {
				t.Fatal(widths, seed, e)
			}
			clear(c)
			if p.Stats().Axes != len(widths) || p.RetainedBytes() == 0 {
				t.Fatal(p.Stats())
			}
			checkProducts(t, a, n, p)
			x, y, w := make([]int64, n), make([]int64, n), make([]int64, n)
			if p.Mul(y, x, 1, w[:n-1]) != ErrWork || p.MulTranspose(y, x, 0, w) != ErrShape {
				t.Fatal("shape")
			}
			if testing.AllocsPerRun(3, func() { _ = p.Mul(y, x, 1, w) }) != 0 {
				t.Fatal("alloc")
			}
		}
	}
	for _, a := range [][]int64{{math.MinInt64, 1, 1, math.MinInt64}, {1, 1, 1, 4}, {12, 12, 12, 144}, {1, math.MinInt64, 1, -1}, {2, 1, 1, 3}} {
		p, err := CompileFlexible(a, 2)
		if err != nil {
			t.Fatal(a, err)
		}
		checkProducts(t, a, 2, p)
	}
	if _, err := CompileFlexible(nil, math.MaxInt); err != ErrShape {
		t.Fatal(err)
	}
}

func TestRejectChangingInteraction(t *testing.T) {
	// Every slice encountered in a binary recursion is rank one,
	// but the second interaction changes with the first output bit.
	var a []int64
	for i := range 4 {
		for j := range 4 {
			x := 1
			if i&j&1 != 0 {
				x *= 2
			}
			if i&j&2 != 0 {
				x *= 2 + i%2
			}
			a = append(a, int64(x))
		}
	}
	if peaks(a, 4) == nil {
		t.Fatal("expected plausible labels")
	}
	if _, err := CompileFlexible(a, 4); err != ErrGrid {
		t.Fatal("varying cross ratio", err)
	}
	b, n := symbolGrid([]int{2, 3, 2, 4}, 3)
	for i, v := range b {
		for _, bad := range []int64{-v, 0, v + 1} {
			b[i] = bad
			if _, err := CompileFlexible(b, n); err != ErrGrid {
				t.Fatal(i, bad, err)
			}
		}
		b[i] = v
	}
}
