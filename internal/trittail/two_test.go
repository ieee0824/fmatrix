package trittail

import (
	"bytes"
	"slices"
	"testing"
)

func verifyTwo(t *testing.T, p *Plan, a, b []int8) {
	t.Helper()
	m, k := p.m, p.k
	before, oldB := bytes.Clone(p.data), slices.Clone(b)
	const guard = 0x61982766
	want := make([]int32, 2*m)
	for i := range m {
		for j, x := range a[i*k : (i+1)*k] {
			for r := range 2 {
				want[2*i+r] += int32(x) * int32(b[2*j+r])
			}
		}
	}
	d, w := make([]int32, 2*m+2), make([]uint32, p.WorkLen2()+2)
	for j := range d {
		d[j] = guard
	}
	for j := range w {
		w[j] = guard
	}
	if p.WorkLen2() > p.WorkLen4() || p.Mul2(d[1:2*m+1], b, w[1:p.WorkLen2()+1]) != nil {
		t.Fatal("shape")
	}
	for j, v := range want {
		if d[j+1] != v {
			t.Fatalf("m=%d k=%d mode=%d lane=%d got=%d want=%d", m, k, p.mode, j, d[j+1], v)
		}
	}
	if d[0] != guard || d[len(d)-1] != guard || w[0] != guard || w[len(w)-1] != guard ||
		!bytes.Equal(p.data, before) || !slices.Equal(oldB, b) {
		t.Fatal("guard or input changed")
	}
	if p.Mul2(d[:2*m-1], b, w) != ErrShape || p.Mul2(d[:2*m], b[1:], w) != ErrShape ||
		(p.WorkLen2() > 0 && p.Mul2(d[:2*m], b, w[:p.WorkLen2()-1]) != ErrShape) {
		t.Fatal("bad shape accepted")
	}
	if p.mode == direct {
		twoScalar(d[:2*m], p.data, b, m, k)
	} else {
		p.twoPortable(d[:2*m], b, w[:p.WorkLen2()])
	}
	if !slices.Equal(d[:2*m], want) {
		t.Fatal("portable")
	}
}

func TestTwo(t *testing.T) {
	var nilPlan *Plan
	if nilPlan.Mul2(nil, nil, nil) != ErrShape || new(Plan).Mul2(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for k := 1; k <= 127; k++ {
		const m = 47
		a, b := samples(m, k)
		for j := range 2 * k {
			b[j] = int8(j*83 - 128)
		}
		for _, capB := range []int{2048, 4096} {
			for _, mode := range []format{direct, masks, four, five} {
				l, _ := candidate(m, k, capB, mode)
				p, e := pack(a, m, k, l)
				if e != nil {
					t.Fatal(e)
				}
				verifyTwo(t, p, a, b[:2*k])
			}
		}
	}
}

func TestShort(t *testing.T) {
	for k := 1; k <= 3; k++ {
		for m := 1; m <= 65; m++ {
			a, b := samples(m, k)
			for i := range m {
				for j := range k {
					a[i*k+j] = int8((i/powers[j])%3) - 1
				}
			}
			for j := range b {
				b[j] = int8(71*j - 128)
			}
			for _, prepare := range []func([]int8, int, int, int) (*Plan, error){Pack, PackDirect} {
				p, e := prepare(a, m, k, 2048)
				if e != nil {
					t.Fatal(e)
				}
				verifyOne(t, p, a, b[:k])
				verifyTwo(t, p, a, b[:2*k])
				checkProduct(t, p, a, b, 2048)
			}
		}
	}
}

func TestTwoShared(t *testing.T) {
	for _, m := range []int{1, 7, 8, 9, 509, 4096} {
		for _, k := range []int{1, 2, 3, 4, 5, 15, 16, 27, 28, 63, 64, 65, 96, 127} {
			a, b := samples(m, k)
			for j := range 2 * k {
				b[j] = -128
			}
			for _, prepare := range []func([]int8, int, int, int) (*Plan, error){Pack, PackDirect} {
				p, e := prepare(a, m, k, 4096)
				if e != nil {
					t.Fatal(e)
				}
				verifyTwo(t, p, a, b[:2*k])
				w := make([]uint32, p.WorkLen4())
				d := make([]int32, 2*m)
				if n := testing.AllocsPerRun(3, func() {
					if p.Mul2(d, b[:2*k], w) != nil {
						panic("shape")
					}
				}); n != 0 {
					t.Fatal(n)
				}
			}
		}
	}
}
