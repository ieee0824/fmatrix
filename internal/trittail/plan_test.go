package trittail

import (
	"bytes"
	"slices"
	"testing"
)

func samples(m, k int) ([]int8, []int8) {
	a, b := make([]int8, m*k), make([]int8, 4*k)
	seed := uint32(m*137 + k)
	for i := range a {
		seed = 1664525*seed + 1013904223
		x := int8((seed>>20)%3) - 1
		if row := i / k; row < 4 && m > 4 {
			x = [4]int8{-1, 0, 1, -1}[row]
			if row == 3 && i%2 == 0 {
				x = 1
			}
		}
		a[i] = x
	}
	for i := range b {
		seed = 1664525*seed + 1013904223
		b[i] = int8(seed >> 24)
		switch i & 3 {
		case 0:
			b[i] = -128
		case 1:
			b[i] = 127
		}
	}
	return a, b
}

func checkProduct(t *testing.T, p *Plan, a, b []int8, capB int) {
	t.Helper()
	m, k := p.m, p.k
	if p.Bytes() > m*((k+3)/4) || p.BackingBytes() != p.Bytes() || 4*p.WorkLen4() > capB {
		t.Fatalf("shape m=%d k=%d budget=%d plan=%+v", m, k, capB, p.layout)
	}
	const salt = 0x5c9d4267
	w := make([]uint32, p.WorkLen4()+2)
	d := make([]int32, 4*m+2)
	for i := range w {
		w[i] = salt
	}
	for i := range d {
		d[i] = salt
	}
	before, oldB := bytes.Clone(p.data), slices.Clone(b)
	if e := p.Mul4(d[1:4*m+1], b, w[1:1+p.WorkLen4()]); e != nil {
		t.Fatal(e)
	}
	generic := make([]int32, 4*m)
	p.portable(generic, b, w[1:1+p.WorkLen4()])
	if !slices.Equal(generic, d[1:4*m+1]) {
		t.Fatalf("portable m=%d k=%d cap=%d layout=%+v", m, k, capB, p.layout)
	}
	for i := range m {
		var want [4]int32
		for j, x := range a[i*k : (i+1)*k] {
			for l := range 4 {
				want[l] += int32(x) * int32(b[4*j+l])
			}
		}
		if got := [4]int32(d[1+4*i : 1+4*(i+1)]); got != want {
			t.Fatalf("m=%d k=%d bytes=%d plan=%+v row=%d got=%v want=%v", m, k, capB, p.layout, i, got, want)
		}
	}
	if w[0] != salt || w[len(w)-1] != salt || d[0] != salt || d[len(d)-1] != salt || !slices.Equal(b, oldB) || !bytes.Equal(p.data, before) {
		t.Fatal("input or guard overwritten")
	}
}

func TestAllLayouts(t *testing.T) {
	for k := 1; k <= 127; k++ {
		a, b := samples(19, k)
		for _, capB := range []int{2048, 4096} {
			for _, mode := range []format{direct, masks, four, five} {
				l, _ := candidate(19, k, capB, mode)
				p, e := pack(a, 19, k, l)
				if e != nil {
					t.Fatal(e)
				}
				checkProduct(t, p, a, b, capB)
			}
		}
	}
}

func TestSelected(t *testing.T) {
	for _, m := range [...]int{1, 2, 3, 32, 33, 511, 512, 513, 4096} {
		for _, k := range [...]int{1, 2, 3, 4, 5, 12, 13, 14, 15, 16, 23, 24, 25, 26, 27, 28, 63, 64, 65, 125, 126, 127} {
			a, b := samples(m, k)
			for _, capB := range []int{2048, 4096} {
				p, e := Pack(a, m, k, capB)
				if e != nil {
					t.Fatal(e)
				}
				checkProduct(t, p, a, b, capB)
				if m == 513 {
					for j := range b {
						b[j] = int8(63*j - 128)
					}
					checkProduct(t, p, a, b, capB)
				}
			}
		}
	}
}

func TestSelectors(t *testing.T) {
	for _, k := range []int{5, 7, 8, 14, 15, 16, 27, 28, 127} {
		a, b := samples(243, k)
		for _, capB := range []int{2048, 4096} {
			for _, mode := range []format{masks, four, five} {
				l, _ := candidate(243, k, capB, mode)
				for i := range 243 {
					for col := 0; col < k; col += l.width {
						// All 243 input patterns in range. Make adjacent groups distinct.
						z := (i + col*11) % 243
						for j := col; j < min(col+l.width, k); j++ {
							a[i*k+j] = int8(z%3) - 1
							z /= 3
						}
					}
				}
				p, e := pack(a, 243, k, l)
				if e != nil {
					t.Fatal(e)
				}
				checkProduct(t, p, a, b, capB)
			}
		}
	}
}

func TestShape(t *testing.T) {
	a := make([]int8, 127)
	for _, v := range [][3]int{{0, 127, 2048}, {4097, 127, 4096}, {1, 0, 2048}, {1, 128, 2048}, {1, 126, 2048}, {1, 127, 1024}, {1, 127, 2049}} {
		if _, e := Pack(a, v[0], v[1], v[2]); e != ErrShape {
			t.Fatal(v)
		}
	}
	for _, m := range []int{1, 2, 100} {
		row := make([]int8, m*127)
		for j := 0; j < 127; j++ {
			at := (m-1)*127 + j
			for _, x := range []int8{-128, -2, 2, 127} {
				row[at] = x
				if _, e := Pack(row, m, 127, 4096); e != ErrShape {
					t.Fatal(m, j, x)
				}
			}
			row[at] = 0
		}
		p, e := Pack(row, m, 127, 4096)
		if e != nil {
			t.Fatal(e)
		}
		b, d, w := make([]int8, 508), make([]int32, m*4), make([]uint32, p.WorkLen4())
		if p.Mul4(d[1:], b, w) != ErrShape || p.Mul4(d, b[:507], w) != ErrShape ||
			(len(w) > 0 && p.Mul4(d, b, w[1:]) != ErrShape) {
			t.Fatal("invalid shape")
		}
	}
	var empty *Plan
	if empty.Mul4(nil, nil, nil) != ErrShape || new(Plan).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

func TestNoAlloc(t *testing.T) {
	for _, m := range []int{1, 13, 513} {
		for _, k := range []int{1, 5, 16, 63, 127} {
			a, b := samples(m, k)
			p, e := Pack(a, m, k, 2048)
			if e != nil {
				t.Fatal(e)
			}
			w, d := make([]uint32, p.WorkLen4()), make([]int32, m*4)
			if n := testing.AllocsPerRun(5, func() {
				if p.Mul4(d, b, w) != nil {
					panic("shape")
				}
			}); n != 0 {
				t.Fatalf("%v allocations", n)
			}
		}
	}
}
