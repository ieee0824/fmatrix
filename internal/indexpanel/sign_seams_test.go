package indexpanel

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func decodeSeams(t *testing.T, p *SignSeams, a []int8) {
	t.Helper()
	for pass := range 4 {
		for row := range p.m {
			x := binary.LittleEndian.Uint32(p.data[4*(p.m*pass+row):])
			col := row*128 + 32*pass
			for i, w := range [...]int{7, 7, 6, 6, 6} {
				mask := uint32(1<<w) - 1
				rank := x & mask
				if i%2 == 0 {
					rank = mask - rank
				}
				raw := rank ^ (rank >> 1)
				for j := range w {
					if int8(raw>>j&1)*2-1 != a[col+j] {
						t.Fatal("decode", row, pass, i, j)
					}
				}
				x >>= w
				col += w
			}
		}
	}
}

// Hit both boundaries with every combination of extreme ranks. Vary
// one group over its complete alphabet while the others remain fixed.
func TestSignSeamsRanks(t *testing.T) {
	for at, w := range [...]int{7, 7, 6, 6, 6} {
		for q := range 1 << w {
			for bits := range 32 {
				var x, y uint32
				pos := 0
				for i, width := range [...]int{7, 7, 6, 6, 6} {
					mask := (1 << width) - 1
					j := ((bits >> i) & 1) * mask
					if i == at {
						j = q
					}
					x |= uint32(j^(j>>1)) << pos
					if i%2 == 0 {
						j = mask - j
					}
					y |= uint32(j) << pos
					pos += width
				}
				if seamRanks(x) != y {
					t.Fatal("rank", at, q, bits)
				}
			}
		}
	}
}

func TestSignSeamsProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(20261229, 37))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 17, 65, 129, 257, 1024, 4096} {
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			a[j] = 1
			// Constant -1, constant +1, every single sign flip, then random.
			row := j / 128
			switch {
			case row == 0:
				a[j] = -1
			case row < 130:
				if j%128 == row-2 {
					a[j] = -1
				}
			case r.Uint32()&1 != 0:
				a[j] = -1
			}
		}
		for j := range b {
			switch j % 4 {
			case 0:
				b[j] = -128
			case 1:
				b[j] = 127
			default:
				b[j] = int8(r.Uint32())
			}
		}
		want := reference(a, b, m, 128)
		var previous []byte
		for mode := range seamModes {
			p, e := PackSignSeams(a, m, 128, mode)
			if e != nil {
				t.Fatal(e)
			}
			size := 896
			if mode >= seamShared {
				size = 892
			}
			if p.Bytes() != 16*m || cap(p.data) != 16*m || p.WorkLen4() != size {
				t.Fatal(m, mode, "space")
			}
			decodeSeams(t, p, a)
			if mode != 0 && !bytes.Equal(previous, p.data) {
				t.Fatal("schedules changed the packed left")
			}
			previous = p.data
			check(t, p, b, want)
			dst, work := make([]int32, 4*m), make([]uint32, p.WorkLen4())
			before := slices.Clone(p.data)
			if testing.AllocsPerRun(3, func() {
				if p.Mul4(dst, b, work) != nil {
					panic("unexpected failure")
				}
			}) != 0 {
				t.Fatal("allocation")
			}
			if !slices.Equal(dst, want) || !bytes.Equal(before, p.data) {
				t.Fatal("changed on reuse")
			}
		}
	}
}

func TestSignSeamsInputs(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = 1
	}
	for mode := range seamModes {
		for _, v := range []int8{0, -2, 2, 127, -128} {
			for i := range a {
				a[i] = v
				if _, e := PackSignSeams(a, 1, 128, mode); e != ErrShape {
					t.Fatal(i, v, mode)
				}
				a[i] = 1
			}
		}
	}
	for _, s := range [][3]int{{0, 128, 1}, {4097, 128, 1}, {1, 127, 1}, {2, 128, 2}, {1, 128, seamModes}, {1, 128, -1}} {
		if _, e := PackSignSeams(a, s[0], s[1], s[2]); e != ErrShape {
			t.Fatal(s)
		}
	}
	if (*SignSeams)(nil).Mul4(nil, nil, nil) == nil {
		t.Fatal("nil")
	}
}
