//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func verifySmall(t *testing.T, cols []byte, k, d int, wantQuick bool) {
	t.Helper()
	m := len(cols) / d
	for _, compact := range []bool{false, true} {
		g := 3
		p, quick, err := PackVerifiedProjection(cols, m, k, d, g, compact)
		ref, e := PackProjection(cols, m, k, d, g, compact)
		if err != e || quick != wantQuick {
			t.Fatal(k, d, m, quick, err, e)
		}
		if err != nil {
			continue
		}
		if ref.Dimension() != p.Dimension() || ref.WorkLen4() != p.WorkLen4() {
			t.Fatal("rank")
		}
		w := make([]uint32, p.WorkLen4())
		out := make([]int32, m*4)
		p = p.Paired()
		// Accurately recover the entire binary matrix, four columns at a time.
		for i := 0; i < k; i += 4 {
			b := make([]int8, 4*k)
			for j := i; j < min(k, i+4); j++ {
				b[4*j+j-i] = 1
			}
			if p.Mul4(out, b, w) != nil {
				t.Fatal("shape")
			}
			for j := range m {
				for lane := range 4 {
					value := int32(0)
					if i+lane < k && slices.Contains(cols[j*d:(j+1)*d], byte(i+lane)) {
						value = 1
					}
					if out[4*j+lane] != value {
						t.Fatal("reconstruction", i, j, lane)
					}
				}
			}
		}
	}
}

func TestProjectionBoundedChart(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 939727))
	for _, groups := range []int{1, 2, 4, 8} {
		var cols []byte
		for range 256 {
			for j := 0; j < groups; j++ {
				v := rng.Perm(32 / groups)[:16/groups]
				slices.Sort(v)
				for _, h := range v {
					cols = append(cols, byte(7*(j*32/groups+h)))
				}
			}
		}
		verifySmall(t, cols, 256, 16, true)
	}
	var left []byte
	for i := range 270 {
		for j := 0; j < 4; j++ {
			if j != i%4 {
				left = append(left, byte(j))
			}
		}
		for j := 0; j < 3; j++ {
			if j != i/4%3 {
				left = append(left, byte(10+j))
			}
		}
	}
	// A later row violates two constant counts. The lift at this
	// point uses non-integral coefficients with an odd denominator.
	for i := range 6 {
		for j := range 6 {
			if i != j {
				left = append(left, byte(4+j))
			}
		}
	}
	verifySmall(t, left, 13, 5, true)
	// No 64-bit certificate for these many equal columns. The larger
	// exact implementation must still work.
	full := make([]byte, 256)
	for i := range full {
		full[i] = byte(i)
	}
	verifySmall(t, append(full, full...), 256, 256, false)
	rows := make([]byte, 128)
	for i := range rows {
		rows[i] = byte(i % 33)
	}
	rows[len(rows)-1] = 33
	verifySmall(t, rows, 64, 1, false)
}

func TestProjectionBoundedLift(t *testing.T) {
	for v := 1; v < smallPrime; v++ {
		if int(smallInverse(uint16(v)))*v%smallPrime != 1 {
			t.Fatal(v)
		}
	}
	for d := 1; d <= 31; d++ {
		for a := -127; a <= 127; a++ {
			x := uint16((a + smallPrime) * int(smallInverse(uint16(d))) % smallPrime)
			n, k := liftSmall(x)
			if k <= 0 || n*d != k*a {
				t.Fatal(a, d, n, k)
			}
			if d&1 != 0 && smallCoefficient(a, d)*uint16(d) != uint16(a) {
				t.Fatal(a, d)
			}
		}
	}
	if _, den := liftSmall(128); den != 0 {
		t.Fatal("limit")
	}
	if _, ok := TrySmallProjection([]byte{1, 1}, 1, 64, 2, 3, true); ok {
		t.Fatal("invalid positions")
	}
}

func TestProjectionBoundedRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(378829, 1482))
	for i := range 60 {
		k := 5 + rng.IntN(40)
		d := 1 + rng.IntN(k-1)
		m := 8 + rng.IntN(72)
		var cols []byte
		for range m {
			v := rng.Perm(k)[:d]
			slices.Sort(v)
			for _, x := range v {
				cols = append(cols, byte(x))
			}
		}
		small, ok := TrySmallProjection(cols, m, k, d, 4, true)
		full, err := PackProjection(cols, m, k, d, 4, true)
		if ok {
			if err != nil || small.Dimension() != full.Dimension() {
				t.Fatal(i, k, d, m, err)
			}
			b := make([]int8, 4*k)
			for j := range b {
				b[j] = int8(rng.Uint32())
			}
			a, c := make([]int32, 4*m), make([]int32, 4*m)
			w := make([]uint32, full.WorkLen4())
			if small.Mul4(a, b, w) != nil || full.Mul4(c, b, w) != nil || !slices.Equal(a, c) {
				t.Fatal(i, k, d, m)
			}
		}
	}
}
