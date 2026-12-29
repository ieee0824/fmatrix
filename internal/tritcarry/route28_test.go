package tritcarry

import (
	"slices"
	"testing"
)

func TestRoute28Cut(t *testing.T) {
	sweeps := func(n int) int { return n/4 + n%4 }
	for n := 0; n <= 256; n++ {
		for e := 0; e <= n; e++ {
			best := -1
			for s := 0; s <= e; s++ {
				diff := sweeps(s) + sweeps(n-s) - sweeps(n)
				if diff == 0 {
					best = s
				} else if diff != 3 {
					t.Fatal(n, e, s, diff)
				}
			}
			if route28Cut(n, e, true) != best || route28Cut(n, e, false) != e || e-best > 3 {
				t.Fatal(n, e, best)
			}
		}
	}
}

func route28Check(t *testing.T, m, k int, overlap bool, bad func(int) bool) {
	t.Helper()
	a := linear28Input(m, k, bad)
	p, err := PackColumns(a, m, k, Lookup28, overlap)
	if err != nil {
		t.Fatal(err)
	}
	z := slices.Clone(p.core.data)
	v, err := p.CheckLinear28()
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{false, true} {
		r, err := v.Route(keep)
		if err != nil {
			t.Fatal(err)
		}
		used, eligible, total := r.Routed()
		exp := 0
		for j := 0; j < m/10; j++ {
			if !bad(j) {
				exp++
			}
		}
		if total != m/10 || eligible != exp || used != route28Cut(total, exp, keep) {
			t.Fatal(m, keep, used, eligible, exp)
		}
		extra := 0
		if used > 0 && used < total {
			extra = 2 * (1 + total)
			if len(r.order) != 1+total || int(r.order[0]) != used {
				t.Fatal("size")
			}
			seen := make([]bool, total)
			for i, u := range r.order[1:] {
				if int(u) >= total || seen[u] || i < used && bad(int(u)) {
					t.Fatal("not a permutation", i, u)
				}
				if i != 0 && i != used && r.order[i] >= u {
					t.Fatal("unstable partition", i, u)
				}
				seen[u] = true
			}
		}
		if r.Bytes() != p.Bytes()+extra || r.BackingBytes() != p.BackingBytes()+extra {
			t.Fatal("bytes")
		}
		for _, n := range []int{1, 2} {
			b := make([]int8, k*n)
			for i := range b {
				b[i] = int8(i*71 + i/5 + 128)
			}
			want := streamReference(a, b, m, k, n)
			before := slices.Clone(b)
			y := make([]int32, len(want))
			for _, fn := range []func([]int32, []int8, int) error{r.Mul, r.MulLookup} {
				for i := range y {
					y[i] = 0x77777777
				}
				if err := fn(y, b, n); err != nil || !slices.Equal(y, want) {
					t.Fatalf("m=%d k=%d n=%d keep=%v err=%v", m, k, n, keep, err)
				}
				if !slices.Equal(b, before) || !slices.Equal(p.core.data, z) {
					t.Fatal("modified input")
				}
				if m == 230 && testing.AllocsPerRun(3, func() {
					if fn(y, b, n) != nil {
						panic("invalid")
					}
				}) != 0 {
					t.Fatal("allocated during product")
				}
			}
		}
	}
}

func TestRoute28Products(t *testing.T) {
	for _, m := range []int{1, 9, 10, 20, 30, 40, 50, 60, 69, 70, 80, 90, 98, 100, 110, 120, 130, 140, 150, 160, 190, 200, 230, 259} {
		for _, fn := range []func(int) bool{
			func(i int) bool { return true }, func(i int) bool { return false },
			func(i int) bool { return i%2 == 0 }, func(i int) bool { return i%3 == 2 },
			func(i int) bool { return i < 3 }, func(i int) bool { return i >= 5 },
		} {
			route28Check(t, m, 128, false, fn)
			if m%10 >= 8 {
				route28Check(t, m, 384, true, fn)
			}
		}
	}
	route28Check(t, 80, MaxInner, false, func(i int) bool { return i%2 == 1 })
}

func TestRoute28Windows(t *testing.T) {
	const n = route28Window + 13
	// Check the scheduler without allocating a multi-megabyte operand.
	v := Linear28{core: &Plan{m: 10 * n, k: 128}, mask: make([]byte, (n+7)/8)}
	for i := range n {
		if i%7 == 0 {
			v.mask[i/8] |= 1 << uint(i%8)
			v.fast++
		}
	}
	for _, keep := range []bool{true, false} {
		r, err := v.Route(keep)
		if err != nil || len(r.order) != n+2 {
			t.Fatal(err, len(r.order))
		}
		buf := r.order
		used := 0
		for base := 0; base < n; base += route28Window {
			size := min(route28Window, n-base)
			e := 0
			for j := range size {
				if (base+j)%7 == 0 {
					e++
				}
			}
			want := route28Cut(size, e, keep)
			if int(buf[0]) != want {
				t.Fatal("split", base)
			}
			seen := make([]bool, size)
			for j, h := range buf[1 : size+1] {
				if int(h) >= size || seen[h] || j < want && (base+int(h))%7 != 0 {
					t.Fatal(base, j, h)
				}
				seen[h] = true
			}
			buf = buf[size+1:]
			used += want
		}
		if len(buf) != 0 || used != r.used {
			t.Fatal(used, r.used)
		}
	}
}

func TestRoute28Shape(t *testing.T) {
	var v *Linear28
	if _, err := v.Route(true); err != ErrShape {
		t.Fatal(err)
	}
	var r *Route28
	if r.Mul(nil, nil, 1) != ErrShape {
		t.Fatal("nil")
	}
	r = &Route28{core: &Plan{m: 10, k: 128}}
	d, b := make([]int32, 10), make([]int8, 128)
	if r.Mul(d, b, 0) != ErrShape || r.Mul(d, b, 3) != ErrShape || r.Mul(d[:9], b, 1) != ErrShape || r.Mul(d, b[:127], 1) != ErrShape {
		t.Fatal("shape")
	}
}
