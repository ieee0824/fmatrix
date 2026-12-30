//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestNineProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(74, 31))
	check := func(build func() *RelayPlan, a []int8, m int, requireShared bool) {
		t.Helper()
		b := make([]int8, 512)
		for i := range b {
			b[i] = []int8{-128, 127, int8(rng.Uint32()), int8(rng.Uint32())}[i&3]
		}
		want := relayDirect(a, b, m, 128)
		origin := build()
		if origin.Groups() != 9 {
			t.Fatal("generator produced", origin.Groups(), "groups")
		}
		for mode := NineOrdinary; mode <= NineZero; mode++ {
			src := *origin
			src.data = slices.Clone(src.data)
			p, err := nineConvert(&src, mode)
			if err != nil {
				t.Fatal(mode, err)
			}
			if (mode == NineMirror || mode == NineSeed) && requireShared {
				for j := 1; j < 8; j += 2 {
					if p.relay.data[relayHeader+j*relayMeta+2] != 1 {
						t.Fatal("missing shared endpoint", j)
					}
				}
			}
			before := slices.Clone(p.relay.data)
			w := make([]uint32, p.WorkLen4()+1)
			dst := make([]int32, 4*m+1)
			for i := range w {
				w[i] = rng.Uint32()
			}
			dst[4*m] = -57
			last := w[len(w)-1]
			for repeat := range 2 {
				if p.Mul4(dst[:4*m], b, w) != nil || !slices.Equal(want, dst[:4*m]) {
					for i, x := range want {
						if dst[i] != x {
							t.Fatalf("mode %d m %d repeat %d lane %d got %d want %d", mode, m, repeat, i, dst[i], x)
						}
					}
					t.Fatal("error")
				}
				if dst[4*m] != -57 || last != w[len(w)-1] || !slices.Equal(before, p.relay.data) {
					t.Fatal("guard")
				}
			}
			if p.Mul4(dst[:4*m], b, w[:p.WorkLen4()-1]) != ErrShape || p.Mul4(dst, b, w) != ErrShape ||
				p.Mul4(dst[:4*m], b[1:], w) != ErrShape {
				t.Fatal("size")
			}
			if m == 257 && testing.AllocsPerRun(4, func() { _ = p.Mul4(dst[:4*m], b, w) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
	// Artificial group boundaries isolate the reader, including the
	// handling of nonzero ID-0 terms and of an omitted tenth group.
	for trial := range 58 {
		m := 257 + trial%9
		if trial > 10 {
			m = 521 + rng.IntN(542)
		}
		if trial == 57 {
			m = 65536
		}
		a := make([]int8, m*128)
		makeSrc := func() *RelayPlan {
			var s relayBuild
			s.drop = -1
			n := 9
			if trial%3 != 0 {
				n, s.drop = 10, 9
			}
			for j := range n {
				q := 256
				if trial >= 10 && trial < 57 {
					q = 1 + rng.IntN(256)
				}
				if j == 9 {
					q = 17
				}
				g := peelTable{terms: make([]peelMask, q), code: make([]byte, m)}
				seed := j*27 + 1
				if j == 9 {
					seed = 0
				}
				for i := range q {
					v := byte(i ^ seed)
					g.terms[i][j/4] = uint32(v) << (8 * (j % 4))
				}
				for i := range m {
					x := rng.IntN(q)
					if i < q {
						x = i
					}
					if j == 9 && i >= q && i%5 != 0 {
						x = 0
					}
					if j == 9 && x != 0 {
						s.events++
					}
					g.code[i] = byte(x)
					for bit := range 8 {
						a[i*128+j*8+bit] = int8((x ^ seed) >> bit & 1)
					}
				}
				s.groups[j] = g
			}
			if n == 10 {
				rows := make([]peelMask, m)
				if trial%3 == 1 {
					s.allocate(n, rows, RelayProfit)
				} else {
					s.bundle(n, rows, BundleBest)
				}
			}
			p, err := s.emit(n, m, 128)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		p := makeSrc()
		check(func() *RelayPlan { return p }, a, m, trial < 10)
	}

	// Real prefix overflow after each of nine bytes. The last group
	// is zero on all but 31 rows and is selected as the donor.
	for m := 257; m <= 265; m++ {
		a := make([]int8, m*128)
		for i := range m {
			for j := range 10 {
				x := i
				if i >= 256 {
					x = j % 2
				}
				if j == 9 {
					x = 0
					if i < 31 {
						x = 1
					}
				}
				for b := range 8 {
					a[i*128+16+8*j+b] = int8((x >> b) & 1)
				}
			}
		}
		// The last host must also split on the next donor bit.
		a[256*128+16+72] = 0
		for _, bundle := range []bool{false, true} {
			p, err := PackNine(a, m, 128, 16, bundle, NineSeed)
			if err != nil {
				t.Fatal("real prefix", m, err)
			}
			b := make([]int8, 512)
			for j := range b {
				b[j] = int8(rng.Uint32())
			}
			dst := make([]int32, 4*m)
			if p.Mul4(dst, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(dst, relayDirect(a, b, m, 128)) {
				t.Fatal(m)
			}
		}
	}
	if _, err := PackNine(make([]int8, 128), 1, 128, 16, false, NineSeed); err != ErrShape {
		t.Fatal("missing nine groups")
	}
	if _, err := PackNine(nil, 0, 128, 16, false, NineZero+1); err != ErrShape {
		t.Fatal("invalid mode")
	}
	if (*NinePlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
