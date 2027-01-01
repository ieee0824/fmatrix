package digitwork

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTableSigns(t *testing.T) {
	var w Scratch
	g := rand.New(rand.NewPCG(51, 3))
	for num := 1; num <= 5; num++ {
		rows := make([]group, num)
		for i := range rows {
			for j := range tile {
				rows[i][j] = g.Uint64()
			}
		}
		w.build(rows)
		size := 1
		for range num {
			size *= 3
		}
		for code := -size / 2; code <= size/2; code++ {
			idx := code + 121
			var want group
			for _, row := range rows {
				for j := range tile {
					want[j] += uint64(idx%3-1) * row[j]
				}
				idx /= 3
			}
			w.sum = make([]group, 1)
			w.add([]int8{int8(code)})
			if w.sum[0] != want {
				t.Fatal(num, code, w.sum[0], want)
			}
		}
	}
}

func TestWordIntervals(t *testing.T) {
	for k := 1; k <= 2047; k++ {
		for d := 5; d <= 12; d++ {
			r := NewRight(make([]int8, k), k, 1, d)
			if (r.flag == 0) != (k < 1<<(d-1)) {
				t.Fatal(d, k)
			}
			prev := 0
			for _, end := range r.checks {
				limit := 1 << (d - 1)
				if prev == 0 {
					limit = 3*(1<<(d-2)) - 1
				}
				size := end - prev
				if size < 1 || size > limit {
					t.Fatal(k, d, r.checks, size, limit)
				}
				prev += size
			}
			if r.flag != 0 && prev != k {
				t.Fatal(d, k, prev)
			}
		}
	}
}

func TestWordExact(t *testing.T) {
	g := rand.New(rand.NewPCG(576, 5))
	for _, k := range []int{1, 3, 4, 5, 6, 15, 16, 19, 20, 21, 31, 32, 61, 63, 64, 65, 125, 126, 127, 128, 190, 224, 255, 256, 260, 511, 512, 1023, 1024, 2047} {
		m, n := 5, 135
		a, b := make([]int8, m*k), make([]int8, k*n)
		for trial := 0; trial < 4; trial++ {
			for i := range a {
				a[i] = int8(g.IntN(3) - 1)
			}
			for i := range b {
				b[i] = int8(g.IntN(3) - 1)
			}
			if trial == 1 || trial == 2 {
				for i := range a {
					a[i] = 1 - 2*int8(i/k%2)
				}
				for i := range b {
					b[i] = 1 - 2*int8(i%n%2)
					if trial == 2 && i/n >= k/2 {
						b[i] = -b[i]
					}
				}
			}
			if trial == 3 {
				clear(a)
			}
			ref, dst := make([]float32, m*n), make([]float32, m*n)
			for i := range m {
				for q := range k {
					for j := range n {
						ref[i*n+j] += float32(a[i*k+q] * b[q*n+j])
					}
				}
			}
			for _, l := range []*Left{NewLeft(a, m, k), SingleLeft(a, m, k)} {
				w := l.Scratch()
				stage := NewStagedRight(b, k, n)
				if got := w.Mul(dst, l, stage); got != 0 || !slices.Equal(dst, ref) {
					t.Fatal("widening", k, trial, got)
				}
				for _, d := range []int{5, 6, 7, 8, 9, 10, 11, 12, 0} {
					r := NewRight(b, k, n, d)
					for j := range dst {
						dst[j] = 12345
					}
					repaired := w.Mul(dst, l, r)
					if !slices.Equal(dst, ref) {
						t.Fatalf("k=%d d=%d trial=%d repairs=%d", k, d, trial, repaired)
					}
					if r.flag == 0 && repaired != 0 || trial == 3 && repaired != 0 {
						t.Fatal("unneeded repair")
					}
					if r.flag != 0 && trial == 1 && repaired != m*((n+r.t-1)/r.t) {
						t.Fatal(k, d, trial, repaired)
					}
					if trial == 2 && k == 1024 && d == 9 && repaired == 0 {
						t.Fatal("intermediate carry missed")
					}
				}
				// Make sure that the first interval overwrites earlier
				// wide sums or sticky failure bits from the same workspace.
				for i := range dst {
					dst[i] = 12345
				}
				if got := w.Mul(dst, l, stage); got != 0 || !slices.Equal(dst, ref) {
					t.Fatal("widening after ordinary", k, trial, got)
				}
			}
		}
	}
}

func TestWordSingleRepair(t *testing.T) {
	const m, k, n = 4, 224, 193
	a, b := make([]int8, m*k), make([]int8, k*n)
	for i := 1; i <= k; i++ {
		a[m*k-i] = 1
		b[n*i-1] = 1
	}
	l, r := NewLeft(a, m, k), NewRight(b, k, n, 8)
	clear(a)
	clear(b) // No access to original inputs, even on repair.
	s := l.Scratch()
	dst := make([]float32, m*n)
	if got := testing.AllocsPerRun(5, func() {
		if s.Mul(dst, l, r) != 1 {
			t.Fatal("wrong repair count")
		}
	}); got != 0 {
		t.Fatal(got)
	}
	if dst[m*n-1] != k {
		t.Fatal(dst[m*n-1])
	}
	for _, v := range dst[:m*n-1] {
		if v != 0 {
			t.Fatal(v)
		}
	}
}

func TestMalformedWords(t *testing.T) {
	for _, f := range []func(){
		func() { NewRight([]int8{2}, 1, 1, 0) },
		func() { NewRight([]int8{0}, 1, 1, 4) },
		func() { NewRight([]int8{0}, 1, 1, 17) },
		func() { NewLeft([]int8{-2}, 1, 1) },
		func() { NewLeft([]int8{0}, 2, 1) },
		func() { NewRight([]int8{0}, 2, 1, 5) },
		func() {
			NewLeft([]int8{0}, 1, 1).Scratch().Mul(nil, NewLeft([]int8{0}, 1, 1), NewRight([]int8{0}, 1, 1, 8))
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("input accepted")
				}
			}()
			f()
		}()
	}
}
