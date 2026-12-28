package trittail

import (
	"bytes"
	"slices"
	"testing"
)

func expectOne(a, b []int8, m, k int) []int32 {
	dst := make([]int32, m)
	for i := range m {
		for j, x := range b {
			dst[i] += int32(a[i*k+j]) * int32(x)
		}
	}
	return dst
}

func verifyOne(t *testing.T, p *Plan, a, b []int8) {
	t.Helper()
	m, k := p.m, p.k
	right := slices.Clone(b)
	want := expectOne(a, b, m, k)
	old := bytes.Clone(p.data)
	const guard = 0x216a40c3
	w, d := make([]uint32, p.WorkLen1()+2), make([]int32, m+2)
	for j := range w {
		w[j] = guard
	}
	for j := range d {
		d[j] = guard
	}
	if e := p.Mul1(d[1:1+m], right, w[1:1+p.WorkLen1()]); e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(d[1:1+m], want) {
		for i, v := range want {
			if d[i+1] != v {
				t.Fatalf("m=%d k=%d row=%d mode=%d got=%d want=%d", m, k, i, p.mode, d[i+1], v)
			}
		}
	}
	if w[0] != guard || w[len(w)-1] != guard || d[0] != guard || d[len(d)-1] != guard ||
		!slices.Equal(right, b) || !bytes.Equal(old, p.data) || p.WorkLen1() > p.WorkLen4() {
		t.Fatal("guard")
	}
	if p.Mul1(d[:m-1], right, w) != ErrShape || p.Mul1(d[:m], right[:k-1], w) != ErrShape ||
		(p.WorkLen1() > 0 && p.Mul1(d[:m], b, w[:p.WorkLen1()-1]) != ErrShape) {
		t.Fatal("shape")
	}
	if p.mode == direct {
		oneScalar(d[:m], p.data, right, m, k)
	} else {
		p.onePortable(d[:m], right, make([]int16, p.slots))
	}
	if !slices.Equal(d[:m], want) {
		t.Fatal("portable")
	}
}

func TestOneLayouts(t *testing.T) {
	for k := 1; k <= 127; k++ {
		const m = 23
		a, b := samples(m, k)
		for _, capB := range []int{2048, 4096} {
			for _, mode := range []format{direct, masks, four, five} {
				l, _ := candidate(m, k, capB, mode)
				p, e := pack(a, m, k, l)
				if e != nil {
					t.Fatal(e)
				}
				verifyOne(t, p, a, b[:k])
				for j := range k {
					b[j] = -128
				}
				verifyOne(t, p, a, b[:k])
				for j := range k {
					b[j] = int8(129*j + 13)
				}
			}
		}
	}
}

func TestOneShared(t *testing.T) {
	var empty *Plan
	if empty.Mul1(nil, nil, nil) != ErrShape || new(Plan).Mul1(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	if _, e := PackDirect([]int8{2}, 1, 1, 2048); e != ErrShape {
		t.Fatal("direct")
	}
	for _, m := range []int{1, 7, 8, 9, 509, 4096} {
		for _, k := range []int{1, 2, 5, 15, 16, 27, 28, 63, 64, 65, 96, 127} {
			a, b := samples(m, k)
			for _, prepare := range []func([]int8, int, int, int) (*Plan, error){Pack, PackDirect} {
				p, e := prepare(a, m, k, 4096)
				if e != nil {
					t.Fatal(e)
				}
				verifyOne(t, p, a, b[:k])
				checkProduct(t, p, a, b, 4096)
				w := make([]uint32, p.WorkLen4())
				dst := make([]int32, m)
				if n := testing.AllocsPerRun(3, func() {
					if p.Mul1(dst, b[:k], w) != nil {
						panic("bad Mul1")
					}
				}); n != 0 {
					t.Fatal(n)
				}
			}
		}
	}
}
