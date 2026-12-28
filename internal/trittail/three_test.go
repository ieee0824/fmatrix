package trittail

import (
	"bytes"
	"slices"
	"testing"
)

func checkThree(t *testing.T, p *Plan, a, b []int8) {
	t.Helper()
	m, k := p.m, p.k
	oldA, oldB := bytes.Clone(p.data), slices.Clone(b)
	want := make([]int32, 3*m)
	for i := range m {
		for j, q := range a[i*k : (i+1)*k] {
			for r := range 3 {
				want[3*i+r] += int32(q) * int32(b[3*j+r])
			}
		}
	}
	const guard = 0x58316749
	out, w := make([]int32, 3*m+2), make([]uint32, p.WorkLen3()+2)
	for i := range out {
		out[i] = guard
	}
	for i := range w {
		w[i] = guard
	}
	if p.WorkLen3() != p.WorkLen4() || p.Mul3(out[1:3*m+1], b, w[1:len(w)-1]) != nil {
		t.Fatal("shape")
	}
	for i, x := range want {
		if out[i+1] != x {
			t.Fatalf("m=%d k=%d mode=%d i=%d got=%d want=%d", m, k, p.mode, i, out[i+1], x)
		}
	}
	if out[0] != guard || out[len(out)-1] != guard || w[0] != guard || w[len(w)-1] != guard || !bytes.Equal(oldA, p.data) || !slices.Equal(oldB, b) {
		t.Fatal("guard or input")
	}
	if p.Mul3(out[:3*m-1], b, w) != ErrShape || p.Mul3(out[:3*m], b[1:], w) != ErrShape ||
		p.WorkLen3() > 0 && p.Mul3(out[:3*m], b, w[:p.WorkLen3()-1]) != ErrShape {
		t.Fatal("shape accepted")
	}
	p.portableThree(out[:3*m], b, w[:p.WorkLen3()])
	if !slices.Equal(out[:3*m], want) {
		t.Fatal("portable")
	}
}

func TestThree(t *testing.T) {
	if (*Plan)(nil).Mul3(nil, nil, nil) != ErrShape || new(Plan).Mul3(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for k := 1; k <= 127; k++ {
		m := 47
		a, b := samples(m, k)
		for j := range b {
			b[j] = int8(j*73 - 128)
		}
		for _, capB := range []int{2048, 4096} {
			for _, mode := range []format{direct, masks, four, five} {
				l, _ := candidate(m, k, capB, mode)
				p, e := pack(a, m, k, l)
				if e != nil {
					t.Fatal(e)
				}
				checkThree(t, p, a, b[:3*k])
			}
		}
	}
}

func TestThreeShared(t *testing.T) {
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 27, 28, 63, 64, 65, 96, 127} {
		for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 32, 33, 64, 509, 4096} {
			a, b := samples(m, k)
			for j := range b {
				b[j] = -128
			}
			for i := range m {
				for j := range k {
					if k <= 4 {
						a[i*k+j] = int8((i/powers[j])%3) - 1
					} else if i < 3 {
						a[i*k+j] = int8(i - 1)
					}
				}
			}
			for _, prepare := range []func([]int8, int, int, int) (*Plan, error){Pack, PackDirect} {
				p, e := prepare(a, m, k, 4096)
				if e != nil {
					t.Fatal(e)
				}
				checkThree(t, p, a, b[:3*k])
				dst, w := make([]int32, 3*m), make([]uint32, p.WorkLen4())
				if testing.AllocsPerRun(3, func() {
					if p.Mul3(dst, b[:3*k], w) != nil {
						panic("shape")
					}
				}) != 0 {
					t.Fatal("alloc")
				}
			}
		}
	}
}
