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
	for _, kernel := range []wordKernel{wordSubtract, wordAccumulate} {
		if err := p.multiply(out, work, kernel); err != nil || !slices.Equal(out, want) {
			t.Fatal("word loop", kernel, err, out, want)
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

func TestSparseWordCertificate(t *testing.T) {
	// The first moment is around 2^48. Only four samples are
	// nonzero, so the mixed product is tiny for either orientation.
	const k = math.MaxInt32
	for _, sign := range []int64{1, -1} {
		a, _ := New(1, k, []Entry{{0, 2, sign * 131071}, {0, 6, -sign * 131071}})
		b, _ := New(k, 1, []Entry{{0, 0, 7}, {4, 0, -16}})
		want := []int64{sign * 131071 * (2*7 - 2*9)}
		verifyWord(t, a, b, want)
		a, _ = New(1, k, []Entry{{0, 0, 7}, {0, 4, -16}})
		b, _ = New(k, 1, []Entry{{2, 0, sign * 131071}, {6, 0, -sign * 131071}})
		verifyWord(t, a, b, want)
	}
}

func TestSignedWordBounds(t *testing.T) {
	// Large sparse changes with both signs and cancellation. If the
	// sufficient bound passes, compare all cells to the ordinary dot.
	var accepted, rejected int
	for _, size := range []int64{2345, 17017, 35000, 53333, 65536} {
		for _, duration := range []int32{1, 2, 3, 7, 19} {
			e := []Entry{{0, 0, size}, {0, duration, -size}, {1, 1, -size}, {1, 2, size}}
			f := []Entry{{0, 0, size}, {0, 1, -size}, {1, 1, size}, {duration, 0, -size}}
			a, _ := New(2, 32, e)
			b, _ := New(32, 2, f)
			if _, err := PrepareWordSwitches(a, b); err == ErrWordRange {
				rejected++
				continue
			}
			accepted++
			verifyWord(t, a, b, direct(dense(2, 32, e), dense(32, 2, f), 2, 32, 2))
		}
	}
	if accepted == 0 || rejected == 0 {
		t.Fatal("weak coverage")
	}
}

func TestFoldOwnerRuns(t *testing.T) {
	// Opposite updates occur only after the entire first block.
	// A level returns to zero and leaves a nonzero area. It only
	// needs the live list if the same owner is queried again later.
	for _, reopen := range []bool{false, true} {
		e := []Entry{{0, 0, 7}, {0, 1, -4}, {0, 2, -3}, {1, 0, 1}, {1, 3, 5}}
		f := []Entry{{4, 0, 1}, {5, 1, 4}, {6, 0, -2}, {7, 1, -3}}
		if reopen {
			e = append(e, Entry{0, 8, 1})
		}
		a, _ := New(2, 10, e)
		b, _ := New(10, 2, f)
		verifyWord(t, a, b, direct(dense(2, 10, e), dense(10, 2, f), 2, 10, 2))
		p, _ := PrepareWordSwitches(a, b)
		if p.Changes() >= len(e)+len(f) || (p.lists == 2) != reopen {
			t.Fatal("fold", p.Changes(), p.lists)
		}
	}
}
