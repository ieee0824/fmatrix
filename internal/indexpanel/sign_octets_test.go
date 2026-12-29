package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOctetRanks(t *testing.T) {
	for j := range 4 {
		for b := range 256 {
			for _, fill := range []uint32{0, 0xffffffff, 0x0101ff80} {
				x := fill&^(255<<uint(8*j)) | uint32(b)<<uint(8*j)
				rank := octetRanks(x)
				if rank^(rank>>1&0x7f7f7f7f) != x {
					t.Fatalf("%x %x", x, rank)
				}
			}
		}
	}
}

func TestOctetLayout(t *testing.T) {
	// Compare compact and expanded address intervals, including the
	// alignment hole of four bytes and all four loop entry offsets.
	var seen int
	for m := 512; m <= 4096; m++ {
		for _, d := range []int{0, 4} {
			h := m - 512 - d/4
			if h < 0 {
				continue
			}
			base := d + 8*h
			table := base + 8*m + d
			end := d + 16*m
			if base < d || table%8 != 0 || table+4096 > end || d+16*h != base+8*h ||
				((d+7)&^7)+4096 > d+8*m {
				t.Fatal(m, d, h)
			}
			// Prefix writes end before the next unread compact row. Suffix
			// writers move backward and never clobber an earlier source.
			for i := range m {
				src, out := base+8*i, d+16*i
				if i < h && out+16 > src+8 || i >= h && out < src {
					t.Fatal(m, d, i)
				}
			}
			seen++
		}
	}
	if seen != 7169 {
		t.Fatal(seen)
	}
}

func TestOctetProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 45))
	for _, m := range []int{1, 2, 3, 4, 5, 127, 511, 512, 513, 514, 515, 516, 517, 769, 1024, 2049, 4096} {
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			r := j / 128
			a[j] = 1
			if r == 0 || (r >= 2 && r < 130 && j%128 == r-2) || (r >= 130 && rng.Uint32()&1 != 0) {
				a[j] = -1
			}
		}
		for j := range b {
			b[j] = int8(rng.Uint32())
			if j%4 == 0 {
				b[j] = -128
			}
			if j%4 == 1 {
				b[j] = 127
			}
		}
		want := reference(a, b, m, 128)
		var common []byte
		for mode := range octetModes {
			p, e := PackSignOctets(a, m, 128, mode)
			if m < 512 && mode != OctetPairs && mode != OctetFull {
				if e != ErrShape || p != nil {
					t.Fatal(m, mode)
				}
				continue
			}
			if e != nil {
				t.Fatal(m, mode, e)
			}
			size := 1024
			if mode == OctetFull {
				size *= 2
				common = p.data
			}
			if p.Bytes() != 16*m || cap(p.data) != 16*m || p.WorkLen4() != size {
				t.Fatal(m, mode)
			}
			cut := 16 * m
			if mode == OctetJoin {
				cut = 12 * m
			}
			if !bytes.Equal(common[:cut], p.data[:cut]) {
				t.Fatal("changed layout", m, mode)
			}
			check(t, p, b, want)
			before := slices.Clone(p.data)
			for off := range 2 {
				dst, w := make([]int32, 4*m+3), make([]uint32, size+3)
				dst[off], dst[off+1+4*m] = 42, -77
				w[off], w[off+1+size] = 61, 87
				out := dst[off+1:][:4*m]
				work := w[off+1:][:size]
				if testing.AllocsPerRun(2, func() {
					if p.Mul4(out, b, work) != nil {
						panic("product")
					}
				}) != 0 {
					t.Fatal("allocated", m, mode)
				}
				if !slices.Equal(out, want) || !bytes.Equal(before, p.data) || dst[off] != 42 || dst[off+1+4*m] != -77 || w[off] != 61 || w[off+1+size] != 87 {
					t.Fatal("reuse", m, mode, off)
				}
			}
		}
	}
}

func TestOctetErrors(t *testing.T) {
	a := make([]int8, 128*512)
	for i := range a {
		a[i] = 1
	}
	for mode := range octetModes {
		for _, j := range []int{0, 7, 31, 32, 96, 127, len(a) - 1} {
			for _, v := range []int8{0, -2, 2, -128, 127} {
				a[j] = v
				if p, e := PackSignOctets(a, 512, 128, mode); p != nil || e != ErrShape {
					t.Fatal(j, v, mode)
				}
			}
			a[j] = 1
		}
		p, e := PackSignOctets(a, 512, 128, mode)
		if e != nil {
			t.Fatal(e)
		}
		dst, w, b := make([]int32, 4*512), make([]uint32, p.WorkLen4()), make([]int8, 512)
		if p.Mul4(dst[:len(dst)-1], b, w) != ErrShape || p.Mul4(dst, b[:511], w) != ErrShape ||
			p.Mul4(dst, b, w[:len(w)-1]) != ErrShape || (*SignOctets)(nil).Mul4(dst, b, w) != ErrShape {
			t.Fatal("shapes", mode)
		}
	}
	for _, q := range [][3]int{{512, 128, -1}, {512, 128, octetModes}, {511, 128, 0}, {512, 127, 0}, {0, 128, 0}, {4097, 128, 0}} {
		if p, e := PackSignOctets(a, q[0], q[1], q[2]); e != ErrShape || p != nil {
			t.Fatal(q)
		}
	}
}
