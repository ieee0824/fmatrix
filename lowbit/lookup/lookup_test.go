package lookup_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"fmatrix/lowbit/lookup"
)

func scalar(a, x []int8, m, k, n int) []int32 {
	dst := make([]int32, m*n)
	for i := range m {
		for j := range n {
			var v int64
			for t := range k {
				v += int64(a[i*k+t]) * int64(x[t*n+j])
			}
			dst[i*n+j] = int32(v)
		}
	}
	return dst
}

func methods(w int) []lookup.Options {
	var cfg []lookup.Options
	for i := lookup.Pairs; i <= lookup.SparseDual; i++ {
		cfg = append(cfg, lookup.Options{Method: i}, lookup.Options{Method: i, MaxTableBytes: 2048})
	}
	for _, g := range []int{4, 8} {
		cfg = append(cfg, lookup.Options{Group: g, Banded: true, MaxTableBytes: 3072})
	}
	for _, g := range []int{1, 4, 8} {
		for _, method := range []lookup.Method{lookup.SparsePairs, lookup.SparseDual} {
			cfg = append(cfg, lookup.Options{Method: method, Group: g, MaxTableBytes: 4103})
			if g == 4 && w == 4 {
				cfg = append(cfg, lookup.Options{Method: method, Group: g, MaxTableBytes: 8192, CachePatterns: true})
			}
		}
	}
	return cfg
}

func TestPlans(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 112))
	const m = 9
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 31, 127, 258, 1051} {
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
			}
			clear(a[:k])
			for _, cfg := range methods(w) {
				src := slices.Clone(a)
				plan, err := lookup.Pack(src, m, k, w, cfg)
				if err != nil {
					t.Fatal(w, k, cfg, err)
				}
				clear(src)
				h, d, b := plan.Dims()
				if h != m || d != k || b != w || plan.Bytes() <= 0 || plan.WorkLen() <= 0 || (cfg.MaxTableBytes != 0 && 4*plan.WorkLen() > cfg.MaxTableBytes) {
					t.Fatal(cfg, plan)
				}
				work := make([]uint32, plan.WorkLen()+1)
				work[len(work)-1] = 0xfafafafa
				for _, n := range []int{1, 3, 4, 9} {
					x := make([]int8, k*n)
					for i := range x {
						x[i] = int8(rng.IntN(256) - 128)
					}
					original := slices.Clone(x)
					got := make([]int32, m*n+1)
					got[m*n] = -339
					ref := scalar(a, x, m, k, n)
					if err := plan.Mul(got[:m*n:m*n], x, n, work[:len(work)-1:len(work)-1]); err != nil ||
						!slices.Equal(got[:m*n], ref) || got[m*n] != -339 || work[len(work)-1] != 0xfafafafa || !slices.Equal(x, original) {
						t.Fatal(k, n, w, cfg, err)
					}
					if err := plan.Mul(got[:m*n], x, n, work[2:]); err != lookup.ErrLayout {
						t.Fatal(cfg, err)
					}
					if err := plan.Mul(got[:m*n], x[1:], n, work); err != lookup.ErrShape {
						t.Fatal(cfg, err)
					}
					if err := plan.Mul(got, x, n, work); err != lookup.ErrShape {
						t.Fatal(cfg, err)
					}
				}
			}
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, cfg := range []lookup.Options{
		{Group: 1}, {Group: 7}, {Method: lookup.SparseDual, Group: 3}, {Method: lookup.BudgetFour, Group: 4},
		{Method: lookup.RankedFour, Banded: true}, {Method: lookup.SignedTree, CachePatterns: true},
		{Method: lookup.SparsePairs, Group: 8, CachePatterns: true}, {Method: lookup.SparsePairs, MaxTableBytes: 63},
		{Method: lookup.SparseDual, MaxTableBytes: 127}, {Method: lookup.SparseDual, Banded: true},
		{Method: lookup.DirectFour, MaxTableBytes: 1023}, {MaxTableBytes: -1}, {Method: lookup.Method(254)},
	} {
		if p, err := lookup.Pack([]int8{0}, 1, 1, 4, cfg); p != nil || err != lookup.ErrLayout {
			t.Fatal(cfg, p, err)
		}
	}
	for _, tc := range []struct {
		a       []int8
		m, k, w int
		err     error
	}{
		{nil, 0, 0, 1, lookup.ErrShape}, {nil, math.MaxInt32, 2, 1, lookup.ErrShape},
		{[]int8{1}, 1, 1, 1, lookup.ErrValue}, {[]int8{0}, 1, 1, 8, lookup.ErrWidth},
	} {
		for _, cfg := range []lookup.Options{{}, {Method: lookup.SparseDual}} {
			if p, err := lookup.Pack(tc.a, tc.m, tc.k, tc.w, cfg); p != nil || !errors.Is(err, tc.err) {
				t.Fatal(tc, cfg, err)
			}
		}
	}
	for _, p := range []*lookup.Plan{nil, {}} {
		if p.Mul(nil, nil, 1, nil) != lookup.ErrShape || p.WorkLen() != 0 || p.Bytes() != 0 {
			t.Fatal("zero plan")
		}
	}
}

func TestReuse(t *testing.T) {
	a := []int8{0, -1, -2, 1, 1, 0, -2, 0}
	x := []int8{3, 2, 1, 0, 0, 0, -4, 5, -128, 127, -128, 0, 3, 1, 2, 5}
	want := scalar(a, x, 2, 4, 4)
	for _, opt := range methods(4) {
		plan, err := lookup.Pack(a, 2, 4, 4, opt)
		if err != nil {
			t.Fatal(err)
		}
		work, dst := make([]uint32, plan.WorkLen()), make([]int32, 8)
		if testing.AllocsPerRun(5, func() {
			if err := plan.Mul(dst, x, 4, work); err != nil {
				panic(err)
			}
		}) != 0 {
			t.Fatal("heap allocation", opt)
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				buf, got := make([]uint32, plan.WorkLen()), make([]int32, 8)
				for range 4 {
					if err := plan.Mul(got, x, 4, buf); err != nil || !slices.Equal(got, want) {
						t.Error(opt, got, err)
					}
				}
			})
		}
		wg.Wait()
	}
}
