//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTightHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	if m != 74613 {
		t.Fatal(m)
	}
	rng := rand.New(rand.NewPCG(478, 148))
	base := make([]int, 2*m)
	for _, width := range []int{19, 20, 24, 18, 17} {
		raw := slices.Clone(cols)
		p, err := PackTightHoles(raw, m, 256, width)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		slots, extra, guard := 856, 0, 0
		if width == 18 {
			slots = 848
		}
		if width == 17 {
			slots, extra, guard = 836, 918, 4
		}
		if p.Bytes() != (m*width+7)/8+22+2*slots+extra || p.WorkLen4() != 2*slots || p.Digits().WorkLen4()*4 != 6*slots+guard {
			t.Fatal("size", p.Bytes())
		}
		seen := map[uint32]bool{}
		var remap [256]uint32
		for i, x := range p.h.active {
			remap[x] = 1 << i
		}
		for i := 0; i < m; i++ {
			a, b := p.row(i)
			if a < 0 || a >= slots || b < 0 || b >= slots || a == b || width >= 19 && (a >= 511 || a >= b) || width == 18 && (a >= 512 || b < 339 || b >= 847 || a > b) {
				t.Fatal(width, i, a, b)
			}
			if width == 19 {
				base[2*i], base[2*i+1] = a, b
			} else if width > 19 && (base[2*i] != a || base[2*i+1] != b) {
				t.Fatal("changed right reference stream")
			}
			missing := uint32(1<<22) - 1
			for _, x := range cols[16*i : 16*i+16] {
				missing &^= remap[x]
			}
			value := holeRecipeMask(p.h.recipes[a]) | holeRecipeMask(p.h.recipes[b])
			if value != missing || bits.OnesCount32(value) != 6 || seen[value] {
				t.Fatal("invalid split", width, i)
			}
			seen[value] = true
		}
		for _, q := range []*TightHoles{p, p.Digits()} {
			b := make([]int8, 1024+1)[1:]
			out := make([]int32, 4*m+1)[1:]
			w := make([]uint32, q.WorkLen4()+1)[1:]
			if q.Mul4(out[1:], b, w) != ErrShape || q.Mul4(out, b[1:], w) != ErrShape || q.Mul4(out, b, w[1:]) != ErrShape {
				t.Fatal("short input")
			}
			for pass := 0; pass < 5; pass++ {
				for i := range b {
					b[i] = int8(rng.Uint32())
					if pass == 0 {
						b[i] = -128
					}
					if pass == 1 {
						b[i] = 127
					}
					if pass == 2 {
						b[i] = int8((i/4+i)%2*255 - 128)
					}
				}
				if err = q.Mul4(out, b, w); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < m; i++ {
					var want [4]int32
					for _, x := range cols[16*i : 16*i+16] {
						for j := range 4 {
							want[j] += int32(b[4*int(x)+j])
						}
					}
					if *(*[4]int32)(out[4*i:]) != want {
						t.Fatalf("%d bits six=%v row=%d got %v want %v", width, q.h.six, i, out[4*i:4*i+4], want)
					}
				}
			}
			if testing.AllocsPerRun(2, func() {
				if q.Mul4(out, b, w) != nil {
					panic("shape")
				}
			}) != 0 {
				t.Fatal("allocations")
			}
		}
	}
}

func TestTightHolesDecline(t *testing.T) {
	if (*TightHoles)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	a := allHoleSupports(21)
	for _, w := range []int{16, 18, 19, 20, 21, 24} {
		if _, err := PackTightHoles(a, len(a)/16, 256, w); err != ErrShape {
			t.Fatal("wrong column count or width")
		}
	}
	a = allHoleSupports(22)
	if _, err := PackTightHoles(a, len(a)/16, 256, 16); err != ErrShape {
		t.Fatal("invalid width")
	}
}
