package tritspan

import (
	"math"
	"slices"
	"testing"
)

func TestPrefixes(t *testing.T) {
	for n := range 81 {
		var a [4]int32
		x := int32(0)
		z := n
		for j := range 4 {
			a[j] = int32(z%3 - 1)
			z /= 3
			x = 4*x + a[j]
		}
		for i := range 4 {
			shift := 6 - 2*i
			var want int32
			for j := 0; j <= i; j++ {
				want = want*4 + a[j]
			}
			got := (x + (1 << shift / 2)) >> shift
			if got != want {
				t.Fatalf("%v prefix %d: got %d, want %d", a, i, got, want)
			}
		}
	}
}

func checkProduct(t *testing.T, m, k int) {
	t.Helper()
	seed := uint32(m*10001 + k)
	random := func() uint32 {
		seed = seed*1664525 + 1013904223
		return seed
	}
	a := make([]int8, m*k+1)[1:]
	for i := range a {
		a[i] = int8(random()%3) - 1
	}
	p, err := Pack(a, m, k)
	if err != nil || p.Bytes() != m*k/4 || p.BackingBytes() != p.Bytes() || p.WorkLen4() != 4*k {
		t.Fatalf("m=%d k=%d: pack or storage %v", m, k, err)
	}
	packed := make([]int8, m*k/4)
	if !packGo(packed, a, m, k) || !slices.Equal(packed, p.data) {
		t.Fatalf("m=%d k=%d: incompatible packing", m, k)
	}
	original := slices.Clone(a)
	clear(a)
	b := make([]int8, 4*k+3)[3:]
	w := make([]int8, p.WorkLen4()+6)
	d := make([]int32, 4*m+2)
	const guard = 777777777
	goResult := make([]int32, 4*m)
	goWork := make([]int8, 4*k)
	for trial := range 2 {
		for i := range b {
			b[i] = int8(random() >> 24)
		}
		b[0], b[len(b)-1] = -128, 127
		for i := range d {
			d[i] = guard
		}
		for i := range w {
			w[i] = -117
		}
		if err := p.Mul4(d[1:1+4*m], b, w[5:]); err != nil {
			t.Fatal(err)
		}
		if d[0] != guard || d[len(d)-1] != guard || w[4] != -117 || w[len(w)-1] != -117 {
			t.Fatal("overwrote guard")
		}
		mulGo(goResult, packed, b, goWork, m, k)
		if !slices.Equal(w[5:5+4*k], goWork) {
			t.Fatal("right layout mismatch")
		}
		paired := make([]int32, m*4)
		if err := p.Mul4Pair(paired, b, w[5:]); err != nil || !slices.Equal(paired, goResult) || w[len(w)-1] != -117 {
			t.Fatalf("m=%d k=%d trial=%d paired reader or guard", m, k, trial)
		}
		for i := range m {
			for j := range 4 {
				var sum int64
				for s := range k {
					sum += int64(original[i*k+s]) * int64(b[4*s+j])
				}
				if int64(d[1+4*i+j]) != sum || int64(goResult[4*i+j]) != sum {
					t.Fatalf("m=%d k=%d trial=%d out[%d,%d] native=%d Go=%d want=%d",
						m, k, trial, i, j, d[1+4*i+j], goResult[4*i+j], sum)
				}
			}
		}
	}
}

func TestProduct(t *testing.T) {
	for m := 1; m <= 33; m++ {
		for _, k := range []int{32, 64, 96, 128, 256, 320, 1024} {
			checkProduct(t, m, k)
		}
	}
	checkProduct(t, 509, 1024)
}

func TestWrappedPrefix(t *testing.T) {
	const m, k = 16, 262144
	a, b := make([]int8, m*k), make([]int8, k*4)
	for i := range a {
		a[i] = -1
	}
	for i := range b {
		b[i] = [4]int8{-128, 127, 1, 0}[i%4]
	}
	// Both 85*128*k and -85*127*k lie outside signed int32.
	p, err := Pack(a, m, k)
	if err != nil {
		t.Fatal(err)
	}
	d := make([]int32, m*4)
	if err := p.Mul4(d, b, make([]int8, p.WorkLen4())); err != nil {
		t.Fatal(err)
	}
	d2 := make([]int32, m*4)
	if err := p.Mul4Pair(d2, b, make([]int8, p.WorkLen4())); err != nil || !slices.Equal(d, d2) {
		t.Fatal("paired wrapped result")
	}
	for i, x := range d {
		if x != -int32(b[i%4])*k {
			t.Fatalf("wrapped prefix at %d: %d", i, x)
		}
	}
}

func TestContracts(t *testing.T) {
	for _, mk := range [][2]int{{1, 0}, {0, 32}, {1, 31}, {1, 34}, {-1, 32}, {math.MaxInt, 32}, {1, 1 << 24}, {1, 32}} {
		if _, err := Pack(nil, mk[0], mk[1]); err != ErrShape {
			t.Fatalf("shape %v", mk)
		}
	}
	const m, k = 27, 64
	a := make([]int8, m*k)
	for _, invalid := range []int8{-128, -2, 2, 3, 127} {
		for r := range m {
			pos := r*k + (r*39)%k
			a[pos] = invalid
			if _, err := Pack(a, m, k); err != ErrTrit {
				t.Fatalf("invalid coefficient %d at %d", invalid, pos)
			}
			a[pos] = 0
		}
	}
	p, err := Pack(a, m, k)
	if err != nil {
		t.Fatal(err)
	}
	b, w := make([]int8, 4*k), make([]int8, 4*k)
	d := make([]int32, 4*m)
	if p.Mul4(d, b[:len(b)-1], w) != ErrShape || p.Mul4(d, b, w[:len(w)-1]) != ErrShape ||
		p.Mul4(d[:len(d)-1], b, w) != ErrShape || (*Plan)(nil).Mul4(nil, nil, nil) != ErrShape ||
		(&Plan{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("bad input accepted")
	}
	if n := testing.AllocsPerRun(5, func() {
		if p.Mul4(d, b, w) != nil {
			panic("unexpected shape")
		}
	}); n != 0 {
		t.Fatalf("allocations per multiply: %v", n)
	}
}
