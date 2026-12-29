package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestSignShift48Ranks(t *testing.T) {
	for active := range 8 {
		for rank := range 64 {
			for edges := range 256 {
				var x, y uint64
				for j := range 8 {
					r := (edges >> j & 1) * 63
					if active == j {
						r = rank
					}
					x |= uint64(r^(r>>1)) << (6 * j)
					if j%2 == 0 {
						r ^= 63
					}
					y |= uint64(r) << (6 * j)
				}
				if rank48(x|(uint64(0xffff)<<48)) != y {
					t.Fatal(active, rank, edges, y)
				}
			}
		}
	}
}

func TestSignShift48Product(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 57))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 31, 32, 65, 130, 251, 256, 257, 511, 1513, 4096} {
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = 1
			r := i / 128
			if r == 0 || r >= 2 && r < 130 && i%128 == r-2 || r >= 130 && g.Uint32()&1 != 0 {
				a[i] = -1
			}
		}
		p, err := PackSignShift48(a, m, 128)
		if err != nil || p.Bytes() != 16*m || p.WorkLen4() != 1016 {
			t.Fatal(m, err)
		}
		original := slices.Clone(p.data)
		for row := range m {
			d := p.data[12*row:]
			col := row * 128
			for pass := range 3 {
				var x uint64
				widths := []int{6, 6, 6, 6, 6, 6, 6, 6}
				if pass == 2 {
					widths = []int{7, 7, 6, 6, 6}
					x = uint64(binary.LittleEndian.Uint32(p.data[12*m+4*row:]))
				} else {
					x = uint64(bits.RotateLeft32(binary.LittleEndian.Uint32(d[pass*4:]), -3)) | uint64(binary.LittleEndian.Uint16(d[8+2*pass:]))<<32
				}
				for i, width := range widths {
					mask := uint64(1<<width - 1)
					rank := x & mask
					if i%2 == 0 {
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
			for _, misalign := range []uintptr{0, 4} {
				dst := make([]int32, 4*m+2)
				w := make([]uint32, p.WorkLen4()+3)
				base := 1
				if uintptr(unsafe.Pointer(&w[base]))&7 != misalign {
					base++
				}
				limit := base + p.WorkLen4()
				dst[0], dst[len(dst)-1] = -99, -101
				w[base-1], w[limit] = 411, 622
				e := p.Mul4(dst[1:len(dst)-1], b, w[base:limit])
				if e != nil || !slices.Equal(dst[1:len(dst)-1], want) || !slices.Equal(original, p.data) ||
					dst[0] != -99 || dst[len(dst)-1] != -101 || w[base-1] != 411 || w[limit] != 622 {
					t.Fatal("product", m, mode, misalign, e)
				}
			}
		}
	}
}

func TestSignShift48Shape(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = -1
	}
	for j := range a {
		for _, bad := range []int8{0, -128, 127, -2, 2} {
			a[j] = bad
			if _, e := PackSignShift48(a, 1, 128); e != ErrShape {
				t.Fatal(j, bad, e)
			}
		}
		a[j] = -1
	}
	for _, m := range []int{0, 4097} {
		if _, e := PackSignShift48(make([]int8, m*128), m, 128); e != ErrShape {
			t.Fatal(m)
		}
	}
	p, _ := PackSignShift48(a, 1, 128)
	d, b, w := make([]int32, 4), make([]int8, 512), make([]uint32, 1016)
	if (*SignShift48)(nil).Mul4(d, b, w) != ErrShape || p.Mul4(d[:3], b, w) != ErrShape || p.Mul4(d, b[:511], w) != ErrShape || p.Mul4(d, b, w[:1015]) != ErrShape {
		t.Fatal("shape validation")
	}
}

func TestSignShift48PackAlignment(t *testing.T) {
	for _, m := range []int{1, 3, 7, 16, 130, 4096} {
		raw := make([]int8, 128*m+3)
		for off := range 4 {
			a := raw[off : off+128*m]
			for j := range a {
				a[j] = int8((j*197>>3)&1)*2 - 1
			}
			before := slices.Clone(a)
			p, e := PackSignShift48(a, m, 128)
			ref, f := PackSignShift48Go(a, m, 128)
			if e != nil || f != nil || !slices.Equal(a, before) || !slices.Equal(p.data, ref.data) {
				t.Fatal("packing", m, off, e, f)
			}
			a[len(a)-1] = 127
			if _, e := PackSignShift48(a, m, 128); e != ErrShape {
				t.Fatal("invalid tail", m, off)
			}
		}
	}
}
