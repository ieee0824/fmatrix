package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func verifyScaled(t *testing.T, a, b *Matrix, want []int64) *ScaledSwitchPlan {
	t.Helper()
	p, err := PrepareScaledSwitches(a, b)
	if err != nil {
		t.Fatal(err)
	}
	empty := a.Count() == 0 || b.Count() == 0
	if m, k, n := p.Dims(); m != a.m || k != a.n || n != b.n || empty != (p.Bytes() == 0) || empty != (p.WorkBytes() == 0) {
		t.Fatal("dimensions")
	}
	other, err := prepareScaled(a, b, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range []*ScaledSwitchPlan{p, other} {
		work := make([]ScaledSlot, plan.WorkLen()+2)
		dirty := ScaledSlot{-777, -555, -23, 1, 7, -12}
		for i := range work {
			work[i] = dirty
		}
		dst := make([]int64, len(want)+2)
		for i := range dst {
			dst[i] = -99
		}
		out := dst[1 : 1+len(want)]
		for _, native := range []bool{false, true} {
			err := plan.multiply(out, work[1:1+plan.WorkLen()], native, native)
			if err != nil || !slices.Equal(out, want) || work[0] != dirty || work[len(work)-1] != dirty || dst[0] != -99 || dst[len(dst)-1] != -99 {
				t.Fatalf("scaled %v %v %v have %v want %v", plan.info, err, native, out[:min(12, len(out))], want[:min(12, len(want))])
			}
		}
		if plan.Mul(nil, work) != ErrShape || !empty && plan.Mul(out, work[:plan.WorkLen()-1]) != ErrShape {
			t.Fatal("missing check")
		}
	}
	return p
}

func TestScaledKnown(t *testing.T) {
	// The ordinary word bound fails. Both the owner factors and a
	// common factor in time reduce the determinant to 101*101.
	const k = 1 << 20
	a, _ := New(1, k, []Entry{{0, 0, 101 << 4}})
	b, _ := New(k, 1, []Entry{{0, 0, -101 << 7}})
	if _, err := PrepareWordSwitches(a, b); err != ErrWordRange {
		t.Fatal(err)
	}
	p := verifyScaled(t, a, b, []int64{-101 * 101 * (1 << 11) * k})
	if info := p.Info(); !info.Packed || info.ResidueBits != 16 || info.TimeShift != 20 {
		t.Fatal(info)
	}
	work, dst := make([]ScaledSlot, p.WorkLen()), make([]int64, 1)
	if testing.AllocsPerRun(20, func() {
		if p.Mul(dst, work) != nil {
			panic("mul")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
	v := []int32{10001, 10001, 10001, -10001, -10001, -10001}
	a, _ = Pack(v, 1, 6)
	// The second column adds an odd change at t=3. Without it
	// a factor of two would already make the first moment fit.
	y := []int32{10001, 10001, 10001, 10001, 10001, 10001, -10001, -10000, -10001, -10000, -10001, -10000}
	b, _ = Pack(y, 6, 2)
	p = verifyScaled(t, a, b, []int64{600120006, 600120006 - 30003})
	if c := p.Info(); !c.Packed || c.ResidueBits != 32 || c.Shear != 3 {
		t.Fatal(c)
	}
	// Odd k, no common factor, and a final moment well above 32767.
	// A full payload is available precisely for the zero-level states.
	a, _ = New(1, 257, []Entry{{0, 0, 255}})
	b, _ = New(257, 1, []Entry{{0, 0, 255}})
	p = verifyScaled(t, a, b, []int64{257 * 255 * 255})
	if c := p.Info(); !c.Packed || c.TimeShift != 0 || c.ResidueBits != 32 {
		t.Fatal(c)
	}
	a, _ = New(1, 1, []Entry{{0, 0, 65537}})
	b, _ = New(1, 1, []Entry{{0, 0, 1}})
	if p = verifyScaled(t, a, b, []int64{65537}); p.Info().Packed {
		t.Fatal(p.Info())
	}
	a, _ = New(1, 1, []Entry{{0, 0, 1<<32 + 1}})
	if _, err := PrepareScaledSwitches(a, b); err != ErrWordRange {
		t.Fatal(err)
	}
	a, _ = New(1, 1, []Entry{{0, 0, 1 << 62}})
	verifyScaled(t, a, b, []int64{1 << 62})
	if _, err := PrepareScaledSwitches(nil, b); err != ErrShape {
		t.Fatal(err)
	}
	var nilPlan *ScaledSwitchPlan
	if nilPlan.Mul(nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

func TestScaledExtreme(t *testing.T) {
	const k = math.MaxInt32
	// The moment wraps 16 bits many times. The two-sample dot is small.
	a, _ := New(1, k, []Entry{{0, 0, 16383}, {0, k - 2, -16383}})
	b, _ := New(k, 1, []Entry{{2, 0, -1}, {4, 0, 1}})
	p := verifyScaled(t, a, b, []int64{-32766})
	if p.info.ResidueBits != 16 {
		t.Fatal(p.info)
	}
	// A full-scale negative lift and an odd number of output cells.
	a, _ = New(3, 1, []Entry{{0, 0, 65535}, {1, 0, 131070}, {2, 0, 65535}})
	b, _ = New(1, 1, []Entry{{0, 0, -1}})
	verifyScaled(t, a, b, []int64{-65535, -196605, -262140})
}

func TestScaledMixed(t *testing.T) {
	r := rand.New(rand.NewPCG(9003, 17448))
	var count [4]int
	empty := 0
	for trial := range 4600 {
		m, n, k := 1+r.IntN(8), 1+r.IntN(9), 1+r.IntN(24)
		x, y := make([]int32, m*k), make([]int32, k*n)
		scale := []int32{1, 16, 111, 4001, 35851}[trial%5]
		for _, z := range [][]int32{x, y} {
			for i := range z {
				if r.IntN(4) != 0 {
					z[i] = int32(r.IntN(11)-5) * scale
				}
			}
		}
		a, _ := Pack(x, m, k)
		b, _ := Pack(y, k, n)
		if _, err := PrepareScaledSwitches(a, b); err == ErrWordRange {
			count[3]++
			continue
		}
		p := verifyScaled(t, a, b, direct(x, y, m, k, n))
		if p.info.Changes == 0 {
			empty++
			continue
		}
		if p.info.ResidueBits == 16 {
			count[0]++
		} else if p.info.Packed {
			count[1]++
		} else {
			count[2]++
		}
	}
	t.Log(count, "empty", empty)
	for _, n := range count {
		if n == 0 {
			t.Fatal(count)
		}
	}
}

func TestSignedLiftLimits(t *testing.T) {
	for _, tc := range []struct {
		lo, hi         uint64
		d, left, right uint8
		want           bool
	}{
		{1 << 31, 1<<31 - 1, 0, 0, 0, true},
		{1<<31 + 1, 0, 0, 0, 0, false},
		{0, 1 << 31, 0, 0, 0, false},
		{1, 1, 9, 12, 9, true},
		{1, 1, 9, 12, 10, false},
		{1, 1, 0, 31, 0, false},
		{1, 1, 30, 0, 0, true},
	} {
		if got := canLiftSigned(tc.lo, tc.hi, tc.d, []uint8{0, 0, 0, tc.left, tc.right, 0}, 2); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
