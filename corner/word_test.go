package corner

import (
	"math"
	"slices"
	"testing"
)

func verifyWord(t *testing.T, a, b *Matrix, want []int64) {
	t.Helper()
	p, err := PrepareWordSwitches(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if m, k, n := p.Dims(); m != a.m || k != a.n || n != b.n {
		t.Fatal("word shape")
	}
	empty := a.Count() == 0 || b.Count() == 0
	if (p.Bytes() == 0) != empty || (p.WorkBytes() == 0) != empty {
		t.Fatal("word capacity")
	}
	guard := make([]int64, len(want)+2)
	for i := range guard {
		guard[i] = -17
	}
	out := guard[1 : 1+len(want)]
	work := make([]WordSlot, p.WorkLen()+2)
	dirty := WordSlot{at: -2, offset: -11}
	for i := range work {
		work[i] = dirty
	}
	for range 2 {
		if p.Mul(out, work[1:len(work)-1]) != nil || !slices.Equal(out, want) || guard[0] != -17 || guard[len(guard)-1] != -17 ||
			work[0] != dirty || work[len(work)-1] != dirty {
			t.Fatal("bad word product", out, want)
		}
	}
	if p.Mul(nil, work) != ErrShape || !empty && p.Mul(out, work[:p.WorkLen()-1]) != ErrShape {
		t.Fatal("word shape check")
	}
}

func TestOneWordLimits(t *testing.T) {
	const u = math.MaxUint32
	b, _ := New(1, 1, []Entry{{0, 0, 1}})
	for _, v := range []int64{-u, -(1 << 31) - 1, 1 << 31, u} {
		a, _ := New(1, 1, []Entry{{0, 0, v}})
		verifyWord(t, a, b, []int64{v})
	}
	for _, v := range []int64{-1 << 32, 1 << 32, math.MaxInt64} {
		a, _ := New(1, 1, []Entry{{0, 0, v}})
		if _, err := PrepareWordSwitches(a, b); err != ErrWordRange {
			t.Fatal("width", v, err)
		}
	}
	a, _ := New(2, 1, []Entry{{0, 0, math.MaxInt32}, {1, 0, math.MinInt32}})
	verifyWord(t, a, b, []int64{math.MaxInt32, -1})
	a, _ = New(2, 1, []Entry{{0, 0, 1 << 31}, {1, 0, math.MinInt32}})
	if _, err := PrepareWordSwitches(a, b); err != ErrWordRange {
		t.Fatal("ambiguous endpoints", err)
	}
	if _, err := PrepareWordSwitches(nil, b); err != ErrShape {
		t.Fatal(err)
	}
	a, _ = New(1, 1, []Entry{{0, 0, math.MaxInt64}})
	b, _ = New(1, 1, []Entry{{0, 0, 2}})
	if _, err := PrepareWordSwitches(a, b); err != ErrRange {
		t.Fatal(err)
	}
}

func TestOneWordLargeOutput(t *testing.T) {
	const k = math.MaxInt32
	e := []Entry{{0, 0, 1}, {1, 0, 1}, {2, 0, 1}}
	a, _ := New(3, k, e)
	b, _ := New(k, 3, []Entry{{0, 0, 2}, {0, 1, 2}, {0, 2, 2}})
	want := make([]int64, 9)
	for i := range 3 {
		for j := range 3 {
			want[3*i+j] = int64(i+1) * int64(j+1) * 2 * k
		}
	}
	verifyWord(t, a, b, want)
	p, _ := PrepareWordSwitches(a, b)
	out := make([]int64, len(want))
	work := make([]WordSlot, p.WorkLen())
	if testing.AllocsPerRun(20, func() {
		if p.Mul(out, work) != nil {
			panic("Mul")
		}
	}) != 0 {
		t.Fatal("heap")
	}
}

func TestLiftOverlappingViews(t *testing.T) {
	for m := 1; m <= 13; m++ {
		for n := 1; n <= 17; n++ {
			for _, bias := range []uint32{0, 914, 1 << 31, math.MaxUint32} {
				dst := make([]int64, m*n)
				z := upperWords(dst)
				want := make([]int64, m*n)
				for i := range z {
					z[i] = uint32(i)*277803737 + 0x80000001
					want[i] = int64(uint32(z[i]+bias)) - int64(bias)
				}
				restore(want, n)
				lift(dst, z, n, bias)
				if !slices.Equal(dst, want) {
					t.Fatal(m, n, bias)
				}
			}
		}
	}
}
