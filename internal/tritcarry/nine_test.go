package tritcarry

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestNineAlphabet(t *testing.T) {
	var seen [65536]bool
	var maxAbs [9]int
	for h := 0; h < 19683; h++ {
		var x [9]int8
		id := h
		for j := range x {
			x[j] = int8(id%3) - 1
			id /= 3
		}
		p, q := encodeNine(x)
		key := int(uint8(p))<<8 | int(uint8(q))
		if seen[key] {
			t.Fatalf("non-injective code %v: %d %d", x, p, q)
		}
		seen[key] = true
		z := projectNine(p, q)
		if int(z[2])-int(z[8]) != 128*int(x[8]) {
			t.Fatalf("shared trit %v: %v", x, z)
		}
		for j, u := range z {
			maxAbs[j] = max(maxAbs[j], int(u), -int(u))
		}
		for _, right := range []int32{-128, -1, 1, 127} {
			for _, k := range []int32{1, 128, MaxInner} {
				var sums [9]int32
				for j, a := range z {
					sums[j] = int32(a) * right * k
				}
				got := recoverNine(sums)
				for j, v := range x {
					if got[j] != int32(v)*right*k {
						t.Fatalf("k=%d right=%d code=%d,%d got %v for %v", k, right, p, q, got, x)
					}
				}
			}
		}
	}
	if maxAbs != [9]int{95, 127, 124, 124, 124, 125, 127, 125, 108} {
		t.Fatal(maxAbs)
	}
}
func TestNinePlans(t *testing.T) {
	rng := rand.New(rand.NewPCG(29, 902))
	for _, mk := range [][2]int{{1, 128}, {5, 256}, {16, 384}, {17, 1024}, {18, 128}, {19, 128}, {35, 256}, {36, 384}, {37, 1024}, {53, 128}, {54, 128}, {55, 256}, {72, 512}, {90, 128}, {720, 128}, {38, MaxInner}} {
		m, k := mk[0], mk[1]
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(rng.Uint32N(3)) - 1
		}
		copyA := slices.Clone(a)
		p, err := PackNine(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		size := (m/18)*4*k + (m%18)*k/4
		if p.Bytes() != size || p.BackingBytes() != size {
			t.Fatalf("m=%d k=%d: got %d / %d want %d", m, k, p.Bytes(), p.BackingBytes(), size)
		}
		if !slices.Equal(a, copyA) {
			t.Fatal("left changed during packing")
		}
		clear(a)
		for _, n := range []int{1, 2, 4} {
			nwork := 0
			if n == 4 && m >= 18 {
				nwork = n * k
			}
			if p.WorkLen(n) != nwork {
				t.Fatal("work size")
			}
			b := make([]int8, k*n)
			for i := range b {
				b[i] = int8(rng.Uint32())
			}
			b[0], b[len(b)-1] = -128, 127
			copyB := slices.Clone(b)
			want := make([]int32, m*n)
			for i := range m {
				for h := range k {
					for j := range n {
						want[i*n+j] += int32(copyA[i*k+h]) * int32(b[h*n+j])
					}
				}
			}
			dst, w := make([]int32, len(want)+2), make([]int8, nwork+2)
			for _, rows := range []int{18, 36} {
				if rows == 36 && n == 4 {
					continue
				}
				for i := range dst {
					dst[i] = math.MinInt32
				}
				w[0], w[nwork+1] = 59, -7
				if err := p.Mul(dst[1:len(want)+1], b, n, rows, w[1:nwork+1]); err != nil {
					t.Fatal(err)
				}
				for j, v := range want {
					if dst[j+1] != v {
						t.Fatalf("m=%d k=%d n=%d rows=%d i=%d got %d want %d", m, k, n, rows, j, dst[j+1], v)
					}
				}
				if !slices.Equal(b, copyB) || dst[0] != math.MinInt32 || dst[len(want)+1] != math.MinInt32 || w[0] != 59 || w[nwork+1] != -7 {
					t.Fatal("overrun or right changed")
				}
			}
		}
	}
}

func TestNineContracts(t *testing.T) {
	const m, k = 35, 128
	a := make([]int8, m*k)
	for _, s := range [][2]int{{0, k}, {m, 0}, {m, 127}, {m, 129}, {m, 65536}, {m - 1, k}, {math.MaxInt, k}} {
		if p, err := PackNine(a, s[0], s[1]); p != nil || err != ErrShape {
			t.Fatal(s, p, err)
		}
	}
	for _, i := range []int{0, k * 15, k*17 + 127, k * 18, k*m - 1} {
		for _, v := range []int8{-128, -2, 2, 127} {
			a[i] = v
			if p, err := PackNine(a, m, k); p != nil || err != ErrTrit {
				t.Fatal(i, v, err)
			}
		}
		a[i] = 0
	}
	p, err := PackNine(a, m, k)
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]int32, 4*m)
	b, w := make([]int8, 4*k), make([]int8, 4*k)
	for _, e := range []error{
		(*NinePlan)(nil).Mul(dst, b, 4, 18, w),
		new(NinePlan).Mul(dst, b, 4, 18, w),
		p.Mul(dst, b, 4, 36, w),
		p.Mul(dst, b, 4, 18, w[:len(w)-1]),
		p.Mul(dst[1:], b, 4, 18, w),
		p.Mul(dst, b[1:], 4, 18, w),
		p.Mul(dst[:3*m], b[:3*k], 3, 18, nil),
		p.Mul(dst[:2*m], b[:2*k], 2, 17, nil),
		p.Mul(dst[:m], b[:k], 1, 0, nil),
	} {
		if e != ErrShape {
			t.Fatal(e)
		}
	}
	for _, n := range []int{1, 2, 4} {
		if alloc := testing.AllocsPerRun(50, func() {
			if p.Mul(dst[:n*m], b[:n*k], n, 18, w) != nil {
				panic("valid call rejected")
			}
		}); alloc != 0 {
			t.Fatalf("n=%d allocated %g", n, alloc)
		}
	}
}
