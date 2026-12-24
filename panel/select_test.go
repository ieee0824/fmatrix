package panel

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSelect(t *testing.T) {
	rng := rand.New(rand.NewPCG(9137, 802372))
	seen := map[Format]bool{}
	for _, dims := range [][3]int{{1, 1, 1}, {11, 7, 4}, {12, 16, 7}, {137, 129, 4}, {32, 257, 67},
		{7, 2049, 3}, {8, 4097, 9}, {7, 8191, 5}, {8, 8193, 6}, {8, 16384, 8}, {5, 16385, 1}, {4, MaxInner, 4}} {
		m, k, n := dims[0], dims[1], dims[2]
		for j := 0; j < 4; j++ {
			a := make([]int8, m*k+j)[j:]
			b := make([]int8, k*n)
			for i := range a {
				if j == 1 || j == 2 && rng.IntN(7) == 0 || j == 3 && (i%k < 121 || i%k == k-1) {
					a[i] = int8(rng.Uint32()) | 1
				}
			}
			for i := range b {
				b[i] = int8(rng.Uint32())
			}
			old := slices.Clone(a)
			want := reference(a, b, m, k, n)
			for _, uses := range []int{0, 1, 2, 10, 100, 1000, math.MaxInt} {
				got, err := Select(a, m, k, n, uses)
				if err != nil || !slices.Equal(a, old) || n <= 4 && uses == 1 && j == 1 && got != Dense {
					t.Fatal(dims, uses, got, err)
				}
				again, err := Select(a, m, k, n, uses)
				if got != again || err != nil {
					t.Fatal("unstable")
				}
				seen[got] = true
				p, err := Prepare(a, m, k, got)
				if err != nil {
					t.Fatal(err)
				}
				s, err := p.Sizes(n)
				if err != nil {
					t.Fatal(err)
				}
				out := make([]int32, m*n)
				if p.Mul(out, b, n, s.Make()) != nil || !slices.Equal(out, want) {
					t.Fatal("wrong product", dims, uses, got)
				}
			}
		}
	}
	if len(seen) < 4 {
		t.Fatal(seen)
	}
}

func TestSelectionCostAndShape(t *testing.T) {
	a := make([]int8, 64*1024)
	for i := 0; i < len(a); i++ {
		if i%1024 < 224 || i%1024 == 659 {
			a[i] = -127
		}
	}
	for _, uses := range []int{0, 1, 2, 10, 100, 1000} {
		if testing.AllocsPerRun(5, func() {
			if _, err := Select(a, 64, 1024, 4, uses); err != nil {
				panic(err)
			}
		}) != 0 {
			t.Fatal("allocated", uses)
		}
	}
	for _, d := range [][4]int{{1, 0, 1, 1}, {0, 1, 1, 1}, {1, 1, 0, 1}, {1, 1, 1, -1}, {1, 1, 1, 1}, {64, 1024, math.MaxInt, 0}, {1, MaxInner + 1, 1, 0}} {
		if _, err := Select(a, d[0], d[1], d[2], d[3]); err != ErrShape {
			t.Fatal(d, err)
		}
	}
}

func TestBalancedSamples(t *testing.T) {
	for _, n := range []int{4, 8} {
		for m := n; m <= n*n+160; m++ {
			for _, state := range []uint32{0, 3913899513, math.MaxUint32} {
				mask, start := 0, 0
				for rank := range n {
					width := m / n
					if rank < m%n {
						width++
					}
					i := sampleAt(start, width, n, rank, state)
					if i < start || i >= start+width {
						t.Fatal("escaped stratum", m, n, rank, state, i)
					}
					mask |= 1 << (i % n)
					start += width
				}
				if start != m || m >= n*n && mask != (1<<n)-1 {
					t.Fatal("missed phase", m, n, mask)
				}
			}
		}
	}
}

func TestRelatedRows(t *testing.T) {
	ix := [8]int{0, 1, 2, 3, 4, 5, 6, 7}
	for _, k := range []int{16, 64, 1024, 8192} {
		a := make([]int8, 8*k)
		var z [8]int
		for i := range ix {
			z[i] = k / 2
		}
		for votes := 0; votes <= 4; votes++ {
			clear(a)
			for i := range 8 {
				for j := range k {
					ok := j%2 == 0
					if i%2 == 1 {
						if i/2 < votes {
							ok = (j % 2) == (i/2)%2
						} else {
							ok = j%4 < 2
						}
					}
					if ok {
						a[i*k+j] = -127
					}
				}
			}
			if relatedRows(a, k, ix, z) != (votes >= 3) {
				t.Fatal(k, votes)
			}
		}
		if relatedRows(a, k, ix, [8]int{0, k, k, 0, k, k, k, k}) {
			t.Fatal("zero variance")
		}
	}
}
