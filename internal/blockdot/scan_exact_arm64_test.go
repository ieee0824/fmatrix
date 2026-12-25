//go:build chainbench && arm64 && !purego

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/scanbound"
)

// Materialize the equality case in docs/SCAN_EXACT.md as a signed matrix.
// Equal coefficients in the same pair of columns share one incidence.
func TestScanExactDistinct(t *testing.T) {
	const m, width = 125, 65282
	const k = 2 * width
	a := make([]int8, m*k)
	set := func(i, u int, x int8) {
		a[i*k+4*(u/2)+u%2] = x
	}
	for bit := 0; bit < 16; bit++ {
		i := 8 * bit
		for u := 0; u < width; u++ {
			set(i, u, 1)
			set(i+4, u, 1)
			// The two members of each pair use complementary signatures.
			if (u>>(bit+1))&1 != u&1 {
				set(i+1, u, 1)
				set(i+3, u, 1)
				if u >= 2 {
					set(i+2, u, 1)
				}
			}
		}
		if bit == 15 {
			break
		}
		for u := 0; u < 254; u++ {
			// 254 common slots. Another 254 use a different value
			// at a slot occupied only in the high intervals.
			set(i+5, u, 1)
			set(i+7, u, 1)
			set(i+5, u+254, 2)
			set(i+7, u+254, 2)
			if u < 126 {
				set(i+6, u, 1)
			}
			if (u>>(bit+1))&1 != u&1 {
				set(i+6, u+254, 2)
			}
		}
	}
	q, err := PackFactors4(a, m, k, RightPaired8)
	if err != nil {
		t.Fatal(err)
	}
	if q.Classes() != 65536 {
		t.Fatal("incidence collision", q.Classes())
	}
	p, err := q.ScanReferences(true)
	if err != nil {
		t.Fatal(err)
	}
	step := make([]scanbound.Step, m)
	for i := range step {
		row := refRow(q, i)
		diff := refChanges(refRow(q, i-1), row)
		step[i].Degree = uint16(len(row))
		if i > 0 {
			step[i].Drop = uint16(diff.minus)
			step[i].Add = uint16(diff.plus)
		}
	}
	e, f := scanbound.Solve(step, true, scanbound.Endpoints), scanbound.Solve(step, true, 0)
	t.Log("classes", q.Classes(), "refs", q.References(), "endpoint words", e.Cost, "free words", f.Cost)
	if e.Cost != 2104577 || f.Cost != 1578480 || int64(p.ReferenceBytes()) != 2*e.Cost {
		t.Fatal("unexpected cost", e.Cost, f.Cost, p.ReferenceBytes())
	}
	b := make([]int8, 4*k)
	rng := rand.New(rand.NewPCG(125, 130564))
	for i := range b {
		b[i] = int8(rng.Uint32())
	}
	want := make([]int32, 4*m)
	for i, x := range a {
		if x == 0 {
			continue
		}
		for j := range 4 {
			want[4*(i/k)+j] += int32(x) * int32(b[4*(i%k)+j])
		}
	}
	work := make([]uint32, p.WorkLen4())
	for _, mul := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
		got := make([]int32, len(want))
		if err := mul(got, b, work); err != nil || !slices.Equal(got, want) {
			t.Fatal("product mismatch", err)
		}
	}
}
