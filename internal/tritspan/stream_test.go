package tritspan

import (
	"slices"
	"testing"
)

func TestStreamRows(t *testing.T) {
	test := func(m, k int) {
		t.Helper()
		state := uint32(m*1663 + k + 1)
		next := func() int { state = 1664525*state + 1013904223; return int(state >> 8) }
		src := make([]int8, m*k+3)
		a := src[3:]
		for i := range a {
			a[i] = int8(next()%3) - 1
		}
		p, e := Pack(a, m, k)
		if e != nil || p.Bytes() != m*k/4 || p.BackingBytes() != p.Bytes() {
			t.Fatal(m, k, e)
		}
		left := slices.Clone(p.data)
		for _, n := range []int{1, 2} {
			raw := make([]int8, k*n+3)
			b := raw[3:]
			for i := range b {
				b[i] = int8(next())
			}
			b[0], b[len(b)-1] = -128, 127
			old := slices.Clone(raw)
			want := wideExpected(a, b, m, k, n)
			y := make([]int32, m*n+2)
			dst := y[1 : len(y)-1]
			for _, rows := range []int{16, 48} {
				for i := range y {
					y[i] = -1 << 30
				}
				if err := p.MulStream(dst, b, n, rows); err != nil {
					t.Fatal(m, k, n, rows, err)
				}
				for i, v := range want {
					if dst[i] != v {
						t.Fatalf("m=%d k=%d n=%d rows=%d i=%d got=%d want=%d", m, k, n, rows, i, dst[i], v)
					}
				}
				if !slices.Equal(left, p.data) || !slices.Equal(old, raw) || y[0] != -1<<30 || y[len(y)-1] != -1<<30 {
					t.Fatal("input or boundary", m, k, n, rows)
				}
				if k <= 384 {
					clear(dst)
					streamGo(dst, p.data, b, m, k, n, rows)
					if !slices.Equal(dst, want) {
						t.Fatal("Go mismatch", m, k, n, rows)
					}
				}
			}
		}
	}
	for m := 1; m <= 113; m++ {
		test(m, 128*(1+m%3))
	}
	for _, m := range []int{127, 128, 129, 159, 160, 161, 239, 240, 241, 509} {
		test(m, 128)
	}
	test(79, 1024)
	test(97, 4096)
	test(55, 65408)
}

func TestStreamBounds(t *testing.T) {
	const m, k = 95, 128
	a := make([]int8, m*k)
	for i := range a {
		a[i] = [3]int8{-1, 1, 0}[i/k%3]
	}
	p, e := Pack(a, m, k)
	if e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{1, 2} {
		b := make([]int8, k*n)
		for i := range b {
			b[i] = [2]int8{-128, 127}[i%n]
		}
		d := make([]int32, m*n)
		for _, rows := range []int{16, 48} {
			allocs := testing.AllocsPerRun(2, func() {
				if err := p.MulStream(d, b, n, rows); err != nil {
					panic(err)
				}
			})
			if allocs != 0 {
				t.Fatal("allocations", n, rows, allocs)
			}
			for j, v := range d {
				want := int32(a[j/n*k]) * int32(b[j%n]) * k
				if v != want {
					t.Fatal(j, n, rows, v, want)
				}
			}
		}
	}
}

func TestStreamInvalid(t *testing.T) {
	b := make([]int8, 2*128+1)
	dst := []int32{1234, 5678, 9012}
	p, _ := Pack(make([]int8, 128), 1, 128)
	for _, r := range []int{0, 1, 8, 17, 32, 47, 49, -1} {
		if p.MulStream(dst[:1], b[:128], 1, r) != ErrShape {
			t.Fatal("rows", r)
		}
	}
	for _, n := range []int{0, 3, 4, 8, -1} {
		if p.MulStream(dst[:1], b[:128], n, 16) != ErrShape {
			t.Fatal("n", n)
		}
	}
	for _, k := range []int{32, 96, 160, 65536} {
		q, _ := Pack(make([]int8, k), 1, k)
		if q.MulStream(dst[:1], make([]int8, k), 1, 48) != ErrShape {
			t.Fatal("k", k)
		}
	}
	for _, n := range []int{1, 2} {
		if (*Plan)(nil).MulStream(dst[:n], b[:128*n], n, 16) != ErrShape ||
			(&Plan{}).MulStream(nil, nil, n, 48) != ErrShape {
			t.Fatal("empty plan")
		}
		for _, shift := range []int{-1, 1} {
			if p.MulStream(dst[:n+shift], b[:128*n], n, 16) != ErrShape ||
				p.MulStream(dst[:n], b[:128*n+shift], n, 48) != ErrShape {
				t.Fatal("slice", n, shift)
			}
		}
	}
	if !slices.Equal(dst, []int32{1234, 5678, 9012}) {
		t.Fatal("invalid call modified output")
	}
}
