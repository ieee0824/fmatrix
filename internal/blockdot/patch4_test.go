package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func scoreSegments(desc, extra []uint32) int {
	n := 0
	for _, d := range desc {
		r := int(uint16(d))
		if d&denseFlag != 0 {
			n += 54 * (r / 8)
			if d&mixedFlag == 0 {
				continue
			}
			n += 12
			r = int(extra[0])
			extra = extra[1:]
			if r == 0 {
				panic("empty exception")
			}
		}
		n += 38*(r/4) + 11*(r%4)
	}
	if len(extra) > 0 {
		panic("excess count")
	}
	return n
}

func TestPatch4(t *testing.T) {
	rng := rand.New(rand.NewPCG(700548, 207))
	const m = 7
	for _, k := range []int{1, 2, 3, 5, 6, 7, 13, 16, 17, 18, 19, 31, 32, 45, 63, 95, 96, 257, 511, 1024, 8190, 8191, 8192, 8193, 8194, 8203, 16386, 65537, 131071} {
		a := make([]int8, k*m+1)[1:]
		for i := range m {
			row := a[k*i : k*(i+1)]
			for j := range row {
				p := j % 8192
				present := false
				switch i {
				case 0:
					present = true
				case 1:
					present = p < 96 || p == 512 || p == 7373
				case 2:
					present = p >= 33 && p <= 211 || p == 0 || p%512 == 3
				case 3:
					present = p < 3 || p > 8000
				case 4:
					present = rng.IntN(4) == 0
				case 5:
					present = j >= k-40 || j == 1
				}
				if present {
					row[j] = int8(rng.Uint32()) | 1
				}
				if i == 0 {
					row[j] = -128
				}
			}
		}
		b := make([]int8, 4*k+2)[2:]
		for i := range b {
			b[i] = int8(rng.Uint32())
			if i%4 == 0 {
				b[i] = -128
			}
		}
		want := oracle4(a, b, m, k)
		for _, refine := range []bool{false, true} {
			for _, space := range []bool{false, true} {
				p, err := PackPatch4(a, m, k, refine, space)
				if err != nil {
					t.Fatal(k, err)
				}
				old, err := PackSlice4(a, m, k, refine, space)
				if err != nil || p.WorkLen4() != old.WorkLen4() {
					t.Fatal(k, err)
				}
				if space {
					if p.Bytes() > old.Bytes() {
						t.Fatal("payload", k, refine, p.Bytes(), old.Bytes())
					}
				} else if scoreSegments(p.desc, p.outside) > scoreSegments(old.desc, nil) {
					t.Fatal("cost", k, refine)
				}
				if !refine && k >= 1024 && p.MixedSegments() == 0 {
					t.Fatal("expected exceptions")
				}
				w := p.WorkLen4()
				buf := make([]uint32, w+1)
				for i := range buf {
					buf[i] = 0x4e4e4e4e
				}
				dst := make([]int32, 4*m+1)
				dst[4*m] = -53
				if p.Right4(b, buf) != nil || p.Mul4(dst[:4*m], buf) != nil || !slices.Equal(dst[:4*m], want) || dst[4*m] != -53 || buf[w] != 0x4e4e4e4e {
					t.Fatal(k, refine, space, dst, want)
				}
				if p.Mul4(dst, buf) != ErrShape || p.Mul4(dst[:4*m], buf[2:]) != ErrShape {
					t.Fatal("invalid shape")
				}
				if k == 1024 && testing.AllocsPerRun(10, func() { p.Mul4(dst[:4*m], buf) }) != 0 {
					t.Fatal("heap")
				}
			}
		}
	}
}
func TestPatch4Zero(t *testing.T) {
	for _, refine := range []bool{false, true} {
		p, err := PackPatch4(make([]int8, 16386), 2, 8193, refine, true)
		if err != nil || p.WorkLen4() != 0 || p.MixedSegments() != 0 {
			t.Fatal(err)
		}
		dst := make([]int32, 8)
		dst[7] = 95
		if p.Right4(make([]int8, 4*8193), nil) != nil || p.Mul4(dst, nil) != nil || dst[7] != 0 {
			t.Fatal("zero")
		}
	}
	if _, err := PackPatch4(nil, -1, 3, true, false); err != ErrShape {
		t.Fatal("shape")
	}
}

// A full range sets descriptor bit 12. Make that row adjacent to an
// empty row, the last possible start and a mixed tail, so that neither
// a leaked address bit nor an advancing wrong cursor can go unnoticed.
func TestFullStreamDescriptor(t *testing.T) {
	const m, k = 5, 2 * sliceSlots
	a := make([]int8, m*k)
	for i := range k {
		a[i] = -128
	}
	for i := 3*k - 16; i < 3*k; i++ {
		a[i] = 63
	}
	a[3*k+17] = 3
	for i := 5*k - 128; i < 5*k; i++ {
		a[i] = -93
	}
	a[4*k] = 37
	b := make([]int8, 4*k)
	for i := range b {
		b[i] = int8(i*103 + 71)
	}
	want := oracle4(a, b, m, k)
	for _, space := range []bool{false, true} {
		p, err := PackPatch4(a, m, k, false, space)
		if err != nil || p.desc[0] != denseFlag|sliceSlots || p.desc[1] != 0 ||
			p.desc[2] != denseFlag|(sliceSlots-8)<<16|8 || p.desc[3] != 1 ||
			p.desc[4]&mixedFlag == 0 || !slices.Equal(p.outside, []uint32{1}) {
			t.Fatal(p, err)
		}
		tab := make([]uint32, p.WorkLen4())
		out := make([]int32, m*4)
		if p.Right4(b, tab) != nil || p.Mul4(out, tab) != nil || !slices.Equal(out, want) {
			t.Fatal(out, want)
		}
	}
}
