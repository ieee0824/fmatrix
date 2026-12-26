//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

type smallPlan17 interface {
	row(i int) (int, int)
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func verifySmall17(t *testing.T, label string, p smallPlan17, h *Holes, cols []byte, extra, work int) {
	t.Helper()
	verifySmallWidth(t, label, p, h, cols, 17, extra, work)
}

func verifySmallWidth(t *testing.T, label string, p smallPlan17, h *Holes, cols []byte, width, extra, work int) {
	t.Helper()
	if h.m != 74613 || p.Bytes() != (width*h.m+7)/8+22+2*len(h.recipes)+extra || p.WorkLen4()*4 != work {
		t.Fatal(label, h.m, p.Bytes(), p.WorkLen4())
	}
	var mapTo [256]uint32
	for i, x := range h.active {
		mapTo[x] = 1 << i
	}
	words := make([]bool, 1<<width)
	for i := range h.m {
		enc := 0
		for j := range width {
			bit := i*width + j
			enc |= int(h.data[bit>>3]>>(bit&7)&1) << j
		}
		if words[enc] {
			t.Fatalf("%s: repeated word %d for row %d", label, enc, i)
		}
		words[enc] = true
		s, r := p.row(i)
		missing := uint32(1<<22) - 1
		for _, x := range cols[16*i : 16*i+16] {
			missing &^= mapTo[x]
		}
		if s < 0 || s >= len(h.recipes) || r < 0 || r >= len(h.recipes) || s == r {
			t.Fatal(label, i, s, r)
		}
		union := holeRecipeMask(h.recipes[s]) | holeRecipeMask(h.recipes[r])
		if bits.OnesCount32(union) != 6 || union != missing {
			t.Fatalf("%s row %d word %d s=%d t=%d got %x want %x", label, i, enc, s, r, union, missing)
		}
	}
	rng := rand.New(rand.NewPCG(2281, 885))
	b := make([]int8, 4*h.k+1)[1:]
	w := make([]uint32, p.WorkLen4()+1)[1:]
	out := make([]int32, 4*h.m+1)[1:]
	if p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape || p.Mul4(out, b, w[1:]) != ErrShape {
		t.Fatal(label, "short slice")
	}
	expect := make([]int32, len(out))
	for pass := range 5 {
		for i := range b {
			switch pass {
			case 0:
				b[i] = -128
			case 1:
				b[i] = 127
			case 2:
				b[i] = int8(-128 + 255*((i+i/4)&1))
			default:
				b[i] = int8(rng.Uint32())
			}
		}
		if err := p.Mul4(out, b, w); err != nil {
			t.Fatal(err)
		}
		clear(expect)
		for i, c := range cols {
			for j := range 4 {
				expect[4*(i/16)+j] += int32(b[4*int(c)+j])
			}
		}
		if !slices.Equal(out, expect) {
			t.Fatal(label, pass)
		}
	}
	if testing.AllocsPerRun(2, func() {
		if p.Mul4(out, b, w) != nil {
			panic("shape")
		}
	}) != 0 {
		t.Fatal(label, "allocations")
	}
}

func TestSmallHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	var shapes [2]*SmallHoles
	for i, direct := range []bool{false, true} {
		raw := slices.Clone(cols)
		p, err := PackSmallHoles(raw, m, 256, direct)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		shapes[i] = p
	}
	for i := range m {
		s, t1 := shapes[0].row(i)
		u, t2 := shapes[1].row(i)
		if u != holeWord17(shapes[1].h.data, i)&511 || u >= 484 ||
			holeRecipeMask(shapes[0].h.recipes[s]) != holeRecipeMask(shapes[1].h.recipes[u]) ||
			holeRecipeMask(shapes[0].h.recipes[t1]) != holeRecipeMask(shapes[1].h.recipes[t2]) {
			t.Fatal("split changed", i, s, t1, u, t2)
		}
	}
	q, err := PackTightHoles(cols, m, 256, 17)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range []*SmallHoles{shapes[0], shapes[1], q.OrbitPortable()} {
		label := [3]string{"shape", "direct", "portable"}[i]
		extra := [3]int{114, 72, 918}[i]
		verifySmall17(t, label, p, &p.h, cols, extra, 8*836)
		d := p.Digits()
		verifySmall17(t, label, d, &d.h, cols, extra, 6*836)
	}
}

func TestSmallHolesDecline(t *testing.T) {
	cols := allHoleSupports(21)
	if _, err := PackSmallHoles(cols, len(cols)/16, 256, false); err != ErrShape {
		t.Fatal("live count")
	}
	if _, err := PackSmallHoles(cols, 0, 256, true); err != ErrShape {
		t.Fatal("dimension")
	}
	if (*SmallHoles)(nil).Mul4(nil, nil, nil) != ErrShape || (*TightHoles)(nil).OrbitPortable() != nil || (&TightHoles{width: 18}).OrbitPortable() != nil {
		t.Fatal("nil")
	}
}

func TestLookupHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	raw := slices.Clone(cols)
	p, err := PackLookupHoles(raw, m, 256)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	verifySmall17(t, "lookup", p, &p.h, cols, 15652, 8*836)
	d := p.Digits()
	verifySmall17(t, "lookup6", d, &d.h, cols, 15652, 6*836+4)
	if _, err = PackLookupHoles(cols, 1, 256); err != ErrShape || (*LookupHoles)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("invalid lookup")
	}
}

func TestScaledHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	q, err := PackTightHoles(cols, m, 256, 17)
	if err != nil {
		t.Fatal(err)
	}
	for _, fast := range []bool{false, true} {
		raw := slices.Clone(cols)
		p, err := PackScaledHoles(raw, m, 256, fast)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		extra := 1836
		if fast {
			extra *= 2
		}
		if len(p.h.recipes) != 1006 {
			t.Fatal("stride")
		}
		for i := range m {
			s, t0 := q.row(i)
			u, v := p.row(i)
			if u != 93*(s/76)+s%76 || v != 93*(t0/76)+t0%76 {
				t.Fatalf("different split at %d fast=%v", i, fast)
			}
		}
		verifySmall17(t, "scaled", p, &p.h, cols, extra, 8*1006)
		d := p.Digits()
		verifySmall17(t, "scaled6", d, &d.h, cols, extra, 6*1006+4)
	}
	if _, err := PackScaledHoles(cols, 1, 256, true); err != ErrShape || (*ScaledHoles)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("invalid scaled product")
	}
}

func TestBlockHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	p, err := PackBlockHoles(cols, len(cols)/16, 256)
	if err != nil {
		t.Fatal(err)
	}
	if len(blockSecond) != 1995 {
		t.Fatal("11-bit block selector")
	}
	verifySmall17(t, "block", p, &p.h, cols, len(blockSecond), 8*836)
	d := p.Digits()
	verifySmall17(t, "block6", d, &d.h, cols, len(blockSecond), 6*836+4)
}
