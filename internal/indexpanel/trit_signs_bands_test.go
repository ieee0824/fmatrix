//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestTritSignBands(t *testing.T) {
	b := make([]int8, 512)
	for j := range 128 {
		b[j*4] = -128
		b[j*4+1] = 127
		b[j*4+2] = int8(37 * j)
		b[j*4+3] = int8(123 - 59*j)
	}
	originalB := slices.Clone(b)
	for _, m := range []int{1, 2, 3, 17, 63, 128, 257, 511, 513, 1025, 4096} {
		a := make([]int8, m*128)
		want := make([]int32, m*4)
		for i := range m {
			for j := range 128 {
				s := int8((i*7+j*23+i*j*11)>>(j%7)) & 1
				if i%127 < 2 {
					s = int8(i % 127)
				}
				v := 2*s - 1
				a[i*128+j] = v
				for k := range 4 {
					want[i*4+k] += int32(v) * int32(b[j*4+k])
				}
			}
		}
		before := slices.Clone(a)
		for _, mode := range []int{2, 3} {
			for _, height := range []int{1, 3, 64, 127, 256, 384, 1024, 4096} {
				if height <= 3 && m > 257 {
					continue
				}
				for _, planes := range []bool{false, true} {
					p, err := PackTritSignBands(a, m, 128, mode, height, planes)
					if err != nil || p.Bytes() != m*20 || p.BackingBytes() != m*20 || p.WorkLen4() != 512<<(mode&1) {
						t.Fatal(m, mode, height, planes, err)
					}
					for lo := 0; lo < m; lo += height {
						hi := min(m, lo+height)
						row, err := PackTritSigns(a[128*lo:128*hi], hi-lo, 128, mode)
						if err != nil {
							t.Fatal(err)
						}
						for start := 0; start < 20; {
							g := signsLayout(mode, start).groups
							for r := 0; r < hi-lo; r++ {
								idx := start + 20*r
								if planes {
									idx = start*(hi-lo) + g*r
								}
								if !slices.Equal(p.data[20*lo+idx:20*lo+idx+g], row.data[20*r+start:20*r+start+g]) {
									t.Fatal("layout", m, mode, height, planes, lo, start, r)
								}
							}
							start += g
						}
					}
					orig := slices.Clone(p.data)
					for off := 1; off <= 2; off++ {
						res := make([]int32, len(want)+off+1)
						work := make([]uint32, p.WorkLen4()+off+1)
						for i := range res {
							res[i] = 0x12345678
						}
						for i := range work {
							work[i] = 0xfedcba98
						}
						dst := res[off : len(res)-1]
						w := work[off : len(work)-1]
						for range 2 {
							if err := p.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
								t.Fatal("product", m, mode, height, planes, off, err)
							}
						}
						if res[off-1] != 0x12345678 || res[len(res)-1] != 0x12345678 || work[off-1] != 0xfedcba98 || work[len(work)-1] != 0xfedcba98 {
							t.Fatal("guard", m, height, off)
						}
					}
					if !slices.Equal(orig, p.data) || !slices.Equal(before, a) || !slices.Equal(b, originalB) {
						t.Fatal("mutated input")
					}
				}
			}
		}
	}
}

func TestTritSignBandsReject(t *testing.T) {
	a := make([]int8, 256)
	for i := range a {
		a[i] = -1
	}
	for _, planes := range []bool{false, true} {
		for _, v := range []int8{0, 2, -2, 127, -128} {
			a[255] = v
			if _, e := PackTritSignBands(a, 2, 128, 3, 1, planes); e != ErrShape {
				t.Fatal(v, e)
			}
		}
		a[255] = 1
		for _, z := range [][4]int{{0, 128, 3, 1}, {2, 127, 3, 2}, {2, 128, 1, 2}, {2, 128, 4, 1}, {2, 128, 3, 0}, {2, 128, 3, 4097}, {4097, 128, 3, 4}} {
			if _, e := PackTritSignBands(a, z[0], z[1], z[2], z[3], planes); e != ErrShape {
				t.Fatal(z, e)
			}
		}
		p, e := PackTritSignBands(a, 2, 128, 3, 1, planes)
		if e != nil {
			t.Fatal(e)
		}
		dst, b, w := make([]int32, 8), make([]int8, 512), make([]uint32, 1024)
		if p.Mul4(dst[:7], b, w) != ErrShape || p.Mul4(dst, b[:511], w) != ErrShape || p.Mul4(dst, b, w[:1023]) != ErrShape || (*TritSignBands)(nil).Mul4(dst, b, w) != ErrShape {
			t.Fatal("wrong lengths")
		}
		if got := testing.AllocsPerRun(10, func() {
			if p.Mul4(dst, b, w) != nil {
				panic("failed product")
			}
		}); got != 0 {
			t.Fatal("allocations", got)
		}
	}
}
