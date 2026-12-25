package blockdot

import (
	"slices"
	"testing"
)

// Besides the first header, the high bit of the gap can be set even
// though the row is not mixed. Decode length and continuation independently.
func TestChainFormat(t *testing.T) {
	for _, k := range []int{8192, 8193, 16384} {
		const m = 5
		a := make([]int8, m*k)
		for i := range k {
			j := i % 8192
			if j%32 < 16 {
				a[i] = -128
			}
			if j < 16 || j >= 32 && j < 48 || j >= 8176 {
				a[k+i] = 127
				a[2*k+i] = -31
			}
			if j == 3000 {
				a[2*k+i] = 1
			}
			if j == 0 {
				a[3*k+i] = -128
			}
		}
		b := make([]int8, 4*k)
		for i := range b {
			b[i] = int8(i*17 - 128)
		}
		want := oracle4(a, b, m, k)
		for _, obj := range []bool{true, false} {
			p, err := PackChain4(a, m, k, false, obj)
			if err != nil {
				t.Fatal(err)
			}
			if k == 8192 {
				if !slices.Equal(p.desc, []uint32{0x80000007, 0x80000007, 0xc0000007, 1, 0}) ||
					p.SecondSegments() != 3 || p.MixedSegments() != 1 || p.ExtraRanges() != 259 {
					t.Fatalf("descriptors %x, %d %d %d", p.desc, p.SecondSegments(), p.MixedSegments(), p.ExtraRanges())
				}
				for _, d := range p.outside[:254] {
					if d != 0x00800007 {
						t.Fatalf("bad continuation %x", d)
					}
				}
				if !slices.Equal(p.outside[254:], []uint32{0x00800008, 0x00800007, 0xfe000008, 1, 0x00800007, 0xfe000008}) {
					t.Fatalf("bad tail %x", p.outside[254:])
				}
			}
			if cap(p.outside) != len(p.outside) || cap(p.sparse) != len(p.sparse) || cap(p.dense) != len(p.dense) {
				t.Fatal("slack capacity")
			}
			buf := make([]uint32, p.WorkLen4())
			dst := make([]int32, m*4)
			if p.Right4(b, buf) != nil || p.Mul4(dst, buf) != nil || !slices.Equal(dst, want) {
				t.Fatal("wrong result", k, obj)
			}
		}
	}
	if _, err := PackChain4(nil, 0, 1, false, false); err != ErrShape {
		t.Fatal("bad input")
	}
}
