package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSignTrifoldRanks(t *testing.T) {
	for _, w := range []int{7, 6} {
		for active := range 7 {
			size := 6
			if active == 0 {
				size = w
			}
			for rank := range 1 << size {
				for edges := range 128 {
					var x, y uint64
					at := 0
					for j := range 7 {
						width := 6
						if j == 0 {
							width = w
						}
						mask := 1<<width - 1
						r := (edges >> j & 1) * mask
						if active == j {
							r = rank
						}
						x |= uint64(r^(r>>1)) << at
						if j == 0 || j == 2 || j == 4 {
							r ^= mask
						}
						y |= uint64(r) << at
						at += width
					}
					x |= ^uint64(0) << at
					z := rank43(x)
					if w == 6 {
						z = rank42(x)
					}
					if z != y {
						t.Fatal(w, active, rank, edges, z, y)
					}
				}
			}
		}
	}
}

func TestSignTrifoldProduct(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 55))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 31, 32, 65, 130, 251, 256, 257, 511, 1513, 4096} {
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = 1
			r := i / 128
			if r == 0 || r >= 2 && r < 130 && i%128 == r-2 || r >= 130 && g.Uint32()&1 != 0 {
				a[i] = -1
			}
		}
		p, err := PackSignTrifold(a, m, 128)
		if err != nil || p.Bytes() != 16*m || p.WorkLen4() != 1018 {
			t.Fatal(m, err)
		}
		original := slices.Clone(p.data)
		for row := range m {
			d := p.data[16*row:]
			col := row * 128
			for pass := range 3 {
				x := uint64(bits.RotateLeft32(binary.LittleEndian.Uint32(d[pass*4:]), -3)) | uint64(binary.LittleEndian.Uint32(d[12:])>>(11*pass))<<32
				for i := range 7 {
					width := 6
					if i == 0 && pass != 2 {
						width = 7
					}
					mask := uint64(1<<width - 1)
					rank := x & mask
					if i == 0 || i == 2 || i == 4 {
						rank ^= mask
					}
					raw := rank ^ (rank >> 1)
					for j := range width {
						if int8(raw>>j&1)*2-1 != a[col] {
							t.Fatal(pass, i, j, col)
						}
						col++
					}
					x >>= width
				}
			}
			if col != 128*(row+1) {
				t.Fatal("packing")
			}
		}
		for mode := range 3 {
			for i := range b {
				switch mode {
				case 0:
					b[i] = -128
				case 1:
					b[i] = 127
				default:
					b[i] = int8(g.Uint32())
				}
			}
			want := reference(a, b, m, 128)
			dst := make([]int32, 4*m+2)
			w := make([]uint32, p.WorkLen4()+2)
			dst[0], dst[len(dst)-1] = -99, -101
			w[0], w[len(w)-1] = 411, 622
			e := p.Mul4(dst[1:len(dst)-1], b, w[1:len(w)-1])
			if e != nil || !slices.Equal(dst[1:len(dst)-1], want) || !slices.Equal(original, p.data) ||
				dst[0] != -99 || dst[len(dst)-1] != -101 || w[0] != 411 || w[len(w)-1] != 622 {
				t.Fatal("product", m, mode, e)
			}
		}
	}
}

func TestSignTrifoldShape(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = -1
	}
	for j := range a {
		for _, bad := range []int8{0, -128, 127, -2, 2} {
			a[j] = bad
			if _, e := PackSignTrifold(a, 1, 128); e != ErrShape {
				t.Fatal(j, bad, e)
			}
		}
		a[j] = -1
	}
	for _, m := range []int{0, 4097} {
		if _, e := PackSignTrifold(make([]int8, m*128), m, 128); e != ErrShape {
			t.Fatal(m)
		}
	}
	p, _ := PackSignTrifold(a, 1, 128)
	d, b, w := make([]int32, 4), make([]int8, 512), make([]uint32, 1018)
	if (*SignTrifold)(nil).Mul4(d, b, w) != ErrShape || p.Mul4(d[:3], b, w) != ErrShape || p.Mul4(d, b[:511], w) != ErrShape || p.Mul4(d, b, w[:1017]) != ErrShape {
		t.Fatal("shape validation")
	}
}
