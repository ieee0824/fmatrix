package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"

	"fmatrix/internal/arbor"
)

// Decode the full Quads stream, use the original greedy planner with
// artificial block ends, then let Ribbon's independent encoder join it.
func reedReference(t testing.TB, a []int8, m int, r *arbor.Recipe) (*Ribbon, int, int) {
	t.Helper()
	q, err := PackQuads(a, m, 128, QuadsJump, r)
	if err != nil {
		t.Fatal(err)
	}
	terms := q.Bytes() - q.start - m
	rows, ok := ribRead(q, false)
	if !ok {
		return &Ribbon{*q, false}, terms, 0
	}
	plan := make([]ribStep, m)
	for lo := 0; lo < m; lo += 32 {
		hi := min(m, lo+32)
		part := ribRows{rows.at[lo : hi+1], rows.ids}
		part.greedy(plan[lo:hi])
	}
	scan := 0
	for i := 0; i < m; {
		s := plan[i]
		n, w := int(s.n), int(s.w)
		switch s.k {
		case ribCopy:
			scan += 14 + ribUnits(w) + 3*n
		case ribAcross:
			scan += 8 + 6*n + 17*(n*w/4)
		case ribLine:
			scan += 8 + n*(6+ribUnits(w))
		default:
			scan += normalCost(w)
		}
		i += n
	}
	q.data = rows.encode(q, plan, r)
	return &Ribbon{*q, true}, terms, scan
}

func reedCompare(t testing.TB, a []int8, r *arbor.Recipe) {
	t.Helper()
	m := len(a) / 128
	old, matrix := *r, slices.Clone(a)
	want, terms, _ := reedReference(t, a, m, r)
	var b [512]int8
	for j := range b {
		b[j] = int8(j*7 - 128)
	}
	dst := make([]int32, 4*m)
	expected := make([]int32, 4*m)
	for i := range m {
		for j, value := range a[i*128 : (i+1)*128] {
			for u := range 4 {
				expected[4*i+u] += int32(value) * int32(b[4*j+u])
			}
		}
	}
	w := make([]uint32, want.WorkLen4())
	for _, hint := range [...]int{-1, 0, terms - 1, terms, terms + 1, 128 * m, 128*m + 1, int(^uint(0) >> 1)} {
		for _, fn := range [...]func([]int8, int, int, *arbor.Recipe, int) (*Ribbon, error){PackReed, PackReedGo} {
			p, err := fn(a, m, 128, r, hint)
			if err != nil || p.signed != want.signed || p.start != want.start || p.m != m ||
				p.mode != QuadsJump || p.WorkLen4() != len(w) || !bytes.Equal(p.data, want.data) {
				t.Fatalf("plan m=%d d=%d hint=%d terms=%d err=%v", m, r.Count(), hint, terms, err)
			}
			if cap(p.data) > p.start+m+terms {
				t.Fatalf("retained oversize reservation, hint=%d terms=%d", hint, terms)
			}
			if err := p.Mul4(dst, b[:], w); err != nil || !slices.Equal(dst, expected) {
				t.Fatalf("product m=%d hint=%d err=%v", m, hint, err)
			}
		}
	}
	if old != *r || !slices.Equal(matrix, a) {
		t.Fatal("input modified")
	}
}

func TestReed(t *testing.T) {
	rng := rand.New(rand.NewPCG(32, 128))
	for _, m := range []int{1, 2, 3, 4, 7, 31, 32, 33, 63, 64, 65, 128, 255, 256, 513} {
		a := make([]int8, m*128+m%4)[m%4:]
		reedCompare(t, a, &arbor.Recipe{})
		for i := range m {
			if i > 0 && (i == 32 || rng.IntN(3) == 0) {
				copy(a[128*i:], a[128*(i-1):128*i])
				continue
			}
			for j := range min(127, (i%11)+1) {
				a[128*i+j] = int8(rng.IntN(2))
			}
		}
		reedCompare(t, a, &arbor.Recipe{})
		r := arbor.Recipe{3, 0, 2: 3, 18: 0, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129}
		reedCompare(t, a, &r)
		for j := range 128 {
			a[128*(m-1)+j] = 1
		}
		// With no pair, even a late width 128 requires an unsigned
		// restart. The same all-ones row fits after the first merge.
		reedCompare(t, a, &arbor.Recipe{})
		reedCompare(t, a, &arbor.Recipe{1, 0, 19: 1})
	}
}

func TestReedGreedyBoundary(t *testing.T) {
	const m = 33
	var r arbor.Recipe
	for w := 0; w <= 8; w++ {
		a := make([]int8, 128*m)
		for i := range m {
			for j := range w {
				a[128*i+j] = 1
			}
		}
		p, e := PackReed(a, m, 128, &r, m*w)
		q, f := PackRibbon(a, m, 128, RibbonGreedy, &r, m*w)
		if e != nil || f != nil || p.Bytes() != q.Bytes()+1+w {
			t.Fatal(w, e, f)
		}
	}
}

func TestReedGuard(t *testing.T) {
	var b sproutBlock
	if unsafe.Sizeof(b) != 5248 || unsafe.Offsetof(b.row) != 1152 || unsafe.Offsetof(b.cursor) != 1024 {
		t.Fatal("native offsets")
	}
	for w := 0; w <= 127; w++ {
		for i := range b.cursor {
			b.cursor[i] = uint32(w)
			for j := range b.row[i] {
				b.row[i][j] = byte(j + i)
			}
		}
		for _, first := range [...]int{0, 1, 17, 29, 30, 31} {
			n := 32 - first
			want := make([]byte, 32*129)
			h0, t0, raw := b.reedEmitRangeGo(want, first, n)
			mark := b.mask[255]
			if raw != n*w || h0 < 0 || h0&3 != 0 {
				t.Fatal("bad counts", w, first)
			}
			for _, size := range [...]int{0, h0 + t0 - 1, h0 + t0, h0 + t0 + 1} {
				buf := bytes.Repeat([]byte{0xa5}, size+8)
				h, tail, r := b.reedEmitRange(buf[4:4+size], first, n)
				if size < h0+t0 {
					if h != reedShort {
						t.Fatal("short", w, first, size)
					}
				} else if h != h0 || tail != t0 || r != raw || mark != b.mask[255] ||
					!bytes.Equal(buf[4:4+h], want[:h]) || !bytes.Equal(buf[4+size-tail:4+size], want[len(want)-tail:]) {
					t.Fatal("range", w, first, size)
				}
				for i := range 4 {
					if buf[i] != 0xa5 || buf[4+size+i] != 0xa5 {
						t.Fatal("guard", w, first, size)
					}
				}
			}
		}
	}
}

func TestReedReject(t *testing.T) {
	var r arbor.Recipe
	a := make([]int8, 33*128)
	for _, v := range []struct {
		m, k int
		r    *arbor.Recipe
	}{{0, 128, &r}, {32, 128, &r}, {33, 129, &r}, {33, 128, nil}, {33, 128, &arbor.Recipe{1}}, {33, 128, &arbor.Recipe{1, 1, 19: 1}}} {
		if _, err := PackReed(a, v.m, v.k, v.r, 0); err != ErrShape {
			t.Fatal(v, err)
		}
	}
	for _, pos := range [...]int{0, 3, 4, 127, 128, 4095, 4096, len(a) - 1} {
		for _, v := range [...]int8{-128, -1, 2, 64, 127} {
			a[pos] = v
			if _, err := PackReed(a, 33, 128, &r, 0); err != ErrShape {
				t.Fatal(pos, v, err)
			}
			a[pos] = 0
		}
	}
}
