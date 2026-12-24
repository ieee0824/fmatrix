package worddot

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestPlaneRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(5824, 912))
	for _, w := range []int{1, 2, 4} {
		for k := 1; k <= 137; k++ {
			const m = 9
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8(r.IntN(1<<w) - 1<<(w-1))
			}
			l, err := Pack(a, m, k, w)
			if err != nil || l.Bytes() != m*((k+7)/8)*w {
				t.Fatal(k, w, err)
			}
			for i := range m {
				for j := 0; j < (k+7)/8*8; j++ {
					var v int8
					for b := range w {
						v |= int8(l.data[i*l.stride+j/8*w+b]>>(j%8)&1) << b
					}
					v = v << (8 - w) >> (8 - w)
					if j >= k && v != 0 || j < k && v != a[i*k+j] {
						t.Fatal(i, j, k, w, v)
					}
				}
			}
		}
	}
}

func TestPlaneErrors(t *testing.T) {
	a := []int8{0}
	if _, err := Pack(a, 1, 1, 8); err != ErrWidth {
		t.Fatal(err)
	}
	if _, err := Pack(a, 2, 1, 2); err != ErrShape {
		t.Fatal(err)
	}
	for _, w := range []int{1, 2, 4} {
		for _, v := range []int8{1 << (w - 1), -1<<(w-1) - 1} {
			if _, err := Pack([]int8{v}, 1, 1, w); err != ErrValue {
				t.Fatal(err, w, v)
			}
		}
	}
	x := make([]int8, 1+math.MaxInt32>>10)
	if _, err := Pack(x, 1, len(x), 4); err != ErrRange {
		t.Fatal(err)
	}
}

func TestPairAllSingleTerms(t *testing.T) {
	for x := -128; x <= 127; x++ {
		for y := -128; y <= 127; y++ {
			v := pair(int8(x), int8(y))
			for a := -8; a <= 7; a++ {
				i, j := split(v * uint32(a))
				if int(i) != a*x || int(j) != a*y {
					t.Fatal(x, y, a, i, j)
				}
			}
		}
	}
	if pair(-1, 0) != math.MaxUint32 {
		t.Fatal("missing borrow")
	}
}

func TestPairWidths(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		q := PanelLen(w)
		weight := int32(-1 << (w - 1))
		x, y := split(pair(127, -128) * uint32(weight) * uint32(q))
		if x != -32512 || y != 32768 {
			t.Fatal(w, q, x, y)
		}
		for i := int32(-32512); i <= 32768; i++ {
			for _, j := range []int32{-32512, -1, 0, 32768} {
				a, b := split(uint32(i) + (uint32(j) << 16))
				if a != i || b != j {
					t.Fatal(i, j, a, b)
				}
			}
		}
	}
}

func TestPreflightSums(t *testing.T) {
	// Do not allocate the 1.6 GB bit planes before noticing that
	// the additional row sums would exceed the layout size limit.
	const m = 400_000_000
	if _, err := packedStride(m, m, 1, 4, 8, true, 0); err != ErrShape {
		t.Fatal(err)
	}
	if n, err := packedStride(m, m, 1, 4, 8, false, 0); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	if _, err := packedStride(math.MaxInt32, math.MaxInt32, 1, 4, 8, true, 0); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := packedStride(14, 1, 14, 1, 0, true, 0); err != ErrLayout {
		t.Fatal(err)
	}
}
