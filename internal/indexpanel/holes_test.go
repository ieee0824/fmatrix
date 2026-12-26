//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Visit every choice of 16 active columns in increasing mask order.
func allHoleSupports(n int) []byte {
	var cols []byte
	for v := uint32(65535); v < 1<<n; {
		for x := v; x != 0; x &= x - 1 {
			cols = append(cols, byte(bits.TrailingZeros32(x)*(255/(n-1))))
		}
		low := v & -v
		hi := v + low
		v = hi | (((hi ^ v) >> 2) / low)
	}
	return cols
}

func holeRecipeMask(key uint16) uint32 {
	x, y, z := (key>>10)&31, (key>>5)&31, key&31
	v := uint32(1)<<x | uint32(1)<<y
	if z != noPoint {
		v |= 1 << z
	}
	return v
}

func checkHoleProducts(t *testing.T, p *Holes, cols []byte) {
	t.Helper()
	rng := rand.New(rand.NewPCG(5346570, 467874))
	b := make([]int8, 4*p.k+1)[1:]
	w := make([]uint32, p.WorkLen4()+1)[1:]
	out := make([]int32, 4*p.m+1)[1:]
	ref := make([]int32, len(out))
	if p.Mul4(out, b, w[1:]) != ErrShape || p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape {
		t.Fatal("shape")
	}
	for trial := range 7 {
		for i := range b {
			b[i] = int8(rng.Uint32())
			if trial < 2 {
				b[i] = []int8{-128, 127}[trial]
			}
			if trial == 2 {
				b[i] = []int8{-128, 127}[(i/4+i)%2]
			}
			if trial == 3 {
				b[i] = 0
			}
		}
		clear(ref)
		for i, x := range cols {
			for c := range 4 {
				ref[4*(i/16)+c] += int32(b[4*int(x)+c])
			}
		}
		for i := range w {
			w[i] = rng.Uint32()
		}
		for i := range out {
			out[i] = ^ref[i]
		}
		if err := p.Mul4(out, b, w); err != nil || !slices.Equal(out, ref) {
			t.Fatal("output", len(p.active), p.stride, len(p.recipes), trial, p.six, err)
		}
	}
	if testing.AllocsPerRun(2, func() {
		if p.Mul4(out, b, w) != nil {
			panic("shape")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}

func TestHolesEverySupport(t *testing.T) {
	for n := 20; n <= 22; n++ {
		cols := allHoleSupports(n)
		m := len(cols) / 16
		if m != []int{4845, 20349, 74613}[n-20] {
			t.Fatal(n, m)
		}
		for _, plain := range []bool{false, true} {
			p, err := PackHoles(cols, m, 256, plain)
			if err != nil {
				t.Fatal(err)
			}
			entries, r := []int{170, 410, 856}[n-20], 2
			if plain {
				entries = []int{190, 1330, 1540}[n-20]
			}
			if n == 22 || n == 21 && plain {
				r = 3
			}
			if p.Bytes() != r*m+n+2*entries || p.WorkLen4() != entries*2 || p.Digits().WorkLen4()*4 != 6*entries || len(p.recipes) != cap(p.recipes) {
				t.Fatal(n, plain, p.Bytes(), p.WorkLen4())
			}
			if n == 21 && !plain {
				if p.second != 163 {
					t.Fatal(p.second)
				}
				for i, key := range p.recipes {
					want := 3
					if i < 163 {
						want = 1
					} else if i >= 247 {
						want = 2
					}
					if window21(int(key>>10), int(key>>5&31), int(key&31)) != want {
						t.Fatal("window", i, key)
					}
				}
			}
			for i := range m {
				a, b := p.row(i)
				if a < 0 || a >= b || b >= entries || n == 21 && !plain && (a >= 247 || b < 163) {
					t.Fatal("pair", n, a, b)
				}
				x, y := holeRecipeMask(p.recipes[a]), holeRecipeMask(p.recipes[b])
				v := uint32(1)<<n - 1
				for _, z := range cols[16*i : 16*i+16] {
					v &^= 1 << (int(z) / (255 / (n - 1)))
				}
				if n == 21 {
					v &^= 1 << 20
				}
				if x&y != 0 || x|y != v {
					t.Fatal(n, plain, i, a, b, x, y, v)
				}
			}
			checkHoleProducts(t, p, cols)
			checkHoleProducts(t, p.Digits(), cols)
		}
	}
}

func TestHolesErrors(t *testing.T) {
	for _, n := range []int{19, 23} {
		var cols []byte
		for j := range n {
			for i := range n {
				if (i+n-j)%n < 16 {
					cols = append(cols, byte(i))
				}
			}
		}
		if _, err := PackHoles(cols, n, n, false); err != ErrShape {
			t.Fatal(n)
		}
	}
	if (*Holes)(nil).Mul4(nil, nil, nil) != ErrShape || (&Holes{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	if _, err := PackHoles(make([]byte, 16), 1, 20, false); err != ErrShape {
		t.Fatal("invalid positions")
	}
}
