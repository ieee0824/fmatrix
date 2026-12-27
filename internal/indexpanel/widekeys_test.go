//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/coindex"
)

func verifyWide(t *testing.T, p *WidePlan, a []int8, limit int) {
	t.Helper()
	m, k := p.m, p.k
	save := slices.Clone(p.data)
	var active, seen uint16
	for j, v := range a {
		if v != 0 {
			active |= 1 << ((j % k) / 8)
		}
	}
	keys, total, large := 0, 0, 0
	for j := range p.Groups() {
		pos := stripHeader + 4*j
		mask := binary.LittleEndian.Uint16(p.data[pos:])
		width := bits.OnesCount16(mask)
		if width < 1 || width > limit || mask&seen != 0 {
			t.Fatal("parts")
		}
		seen |= mask
		large = max(width, large)
		q := 1 + int(p.data[pos+3])
		if q+int(p.data[pos+2]) > 256 {
			t.Fatal("offset")
		}
		keys += q
		total += q * width
	}
	if seen != max(active, 1) || large != p.MaxWidth() ||
		p.Bytes() != 5+4*p.Groups()+m*p.Groups()+total || p.WorkLen4() < 64*large+2*keys {
		t.Fatal("metadata")
	}
	b := make([]int8, 4*k)
	dst := make([]int32, 4*m+1)
	arena := make([]uint32, p.WorkLen4()+1)
	for mode := range 3 {
		for i := range b {
			b[i] = [3]int8{-128, 127, int8(i*97 - i/3)}[mode]
		}
		original := slices.Clone(b)
		for i := range arena {
			arena[i] = 0xbae1f27a
		}
		for i := range dst {
			dst[i] = 0x112233
		}
		out, w := dst[:4*m], arena[:p.WorkLen4()]
		if testing.AllocsPerRun(2, func() {
			if p.Mul4(out, b, w) != nil {
				panic("shape")
			}
		}) != 0 {
			t.Fatal("allocated in product")
		}
		if dst[4*m] != 0x112233 || arena[len(w)] != 0xbae1f27a || !slices.Equal(original, b) || !slices.Equal(save, p.data) {
			t.Fatal("modified input or guard")
		}
		for i := range m {
			for d := range 4 {
				var want int32
				for j, x := range a[i*k : i*k+k] {
					want += int32(x) * int32(b[j*4+d])
				}
				if want != out[4*i+d] {
					t.Fatal("bad product", m, k, i, d, want, out[i*4+d])
				}
			}
		}
		if p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape || p.Mul4(out, b, w[1:]) != ErrShape {
			t.Fatal("shape")
		}
	}
}

func TestWideProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 23))
	for n := 1; n <= 16; n++ {
		k, m := 8*n, 259
		a := make([]int8, k*m)
		for i := range m {
			for j := range n {
				x := rng.IntN(256)
				if j%4 == 0 {
					x = 0
				}
				if j%4 == 1 {
					x = (i*3 + j) % 7
				}
				for b := range 8 {
					a[i*k+8*j+b] = int8((x >> b) & 1)
				}
			}
		}
		old := slices.Clone(a)
		for _, limit := range []int{3, 4, 16} {
			for _, mode := range []coindex.Objective{coindex.Operations, coindex.Storage} {
				p, err := PackWide(a, m, k, limit, mode)
				if err != nil || !slices.Equal(old, a) {
					t.Fatal("pack", err)
				}
				verifyWide(t, p, a, limit)
				alt, e := PackWideInherited(a, m, k, limit, mode)
				if e != nil || !slices.Equal(p.data, alt.data) || !slices.Equal(a, old) {
					t.Fatal("label-dependent plan")
				}
				if mode == coindex.Operations && limit == 3 {
					alt, e := PackActiveTrios(a, m, k, 3)
					if e != nil || alt.Bytes() != p.Bytes() || alt.Groups() != p.Groups() || p.WorkLen4() != alt.WorkLen4() {
						t.Fatal("changed control")
					}
				}
			}
		}
	}
}

func TestWideExtremes(t *testing.T) {
	// Force every width and every byte code including 255 in a single
	// dictionary. Check emission independently of its economic cost.
	const m = 256
	for n := 1; n <= 16; n++ {
		k := 8 * n
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				a[i*k+j] = int8(i >> (j % 8) & 1)
			}
		}
		x, err := PackBinaryLUT(a, m, k, 8)
		if err != nil {
			t.Fatal(err)
		}
		_, ids := compactActive(x)
		plan := coindex.WidePlan{Count: 1}
		plan.Parts[0] = coindex.WidePart{Mask: uint16((1 << n) - 1), Q: 256}
		p, e := emitWide(x.rows, m, k, ids[:n], plan)
		if e != nil {
			t.Fatal(e)
		}
		verifyWide(t, p, a, n)
		plan.Parts[0].Q = 255
		if _, e := emitWide(x.rows, m, k, ids[:n], plan); e != ErrShape {
			t.Fatal("silent saturation")
		}
	}
	for _, n := range []int{8, 16} {
		a := make([]int8, 8*n)
		for i := range a {
			a[i] = 1
		}
		for _, cap := range []int{1, 16} {
			p, e := PackWide(a, 1, len(a), cap, coindex.Operations)
			if e != nil || p.MaxWidth() != min(cap, n) {
				t.Fatal("header")
			}
			verifyWide(t, p, a, cap)
		}
	}
}

func TestWideBadShape(t *testing.T) {
	if (*WidePlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	a := make([]int8, 8)
	for _, arg := range [][3]int{{0, 8, 1}, {1, 0, 1}, {1, 7, 1}, {1, 128, 4}, {1, 8, 0}, {1, 8, 17}} {
		if _, err := PackWide(a, arg[0], arg[1], arg[2], coindex.Operations); err != ErrShape {
			t.Fatal(arg)
		}
	}
	if _, err := PackWide(a, 1, 8, 1, coindex.Lookups); err != ErrShape {
		t.Fatal("mode")
	}
	a[5] = 2
	if _, err := PackWide(a, 1, 8, 1, coindex.Operations); err != ErrShape {
		t.Fatal("nonbinary")
	}
}
