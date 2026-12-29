//go:build exhaustive

package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math"
	"slices"
	"testing"
)

func signedCheck(t *testing.T, p *Matrix, a []int64, expected [2][3]uint64) {
	t.Helper()
	n := p.n
	for f, width := range []int{1, 4, 1} {
		x, y := make([]int64, n*width), make([]int64, n*width)
		for j := range x {
			k := int64(j)
			x[j] = (17*k*k+12*k+5)%123 - 61
			if f == 1 && j%4 == 0 {
				x[j] *= 0x6d2b79f5f49cb57a
			}
			if f == 2 {
				x[j] = -128 + 255*int64(j%2)
			}
		}
		for rev, op := range []func([]int64, []int64, int, []int64) error{p.Mul, p.MulTranspose} {
			want := reference(a, x, n, width, rev != 0)
			if err := op(y, x, width, make([]int64, p.WorkLen())); err != nil || !slices.Equal(y, want) {
				t.Fatal(n, rev, f, err)
			}
			var sum uint64
			for j, z := range y {
				sum += uint64(j+1) * uint64(z)
			}
			if sum != expected[rev][f] {
				t.Fatalf("independent reference n=%d direction=%d input=%d got=%016x", n, rev, f, sum)
			}
		}
	}
}

func TestSignedDeep(t *testing.T) {
	for _, tc := range []struct {
		d, n, neg, ops, bad        int
		row, col                   int64
		first, second, below, last int64
		expected                   [2][3]uint64
	}{
		{0, 64, 2048, 1248, 63*64 + 62, 241235163, 238190833, 1025098, -62516, -1161418, 11085128, [2][3]uint64{{0x0000000be21eb766, 0x7c570ec6aebaf051, 0xfffffe7eda885c0a}, {0x00000029f43bb69b, 0xb1710ca869cde19f, 0x000000a6d26bdef2}}},
		{6, 1296, 840614, 44784, 1291*1296 + 1295, 160128119149443, 125825078927963, -8626276, -6296948, 23368839064, 83634410744, [2][3]uint64{{0x5c7c7261b2e149d8, 0x980e1f59868ebde9, 0x1a5a284fbb37f88e}, {0x24a0011747e2b708, 0x4a81d1a28b030618, 0x07fa5584e6aa65c1}}},
		{8, 4096, 8390804, 175872, 4095*4096 + 4092, 8102672501969155, 6129124279541551, -26038632, 205414698768, -50409665708, 1896828690236, [2][3]uint64{{0x2eee17acb6215c53, 0x4751a04bc5273065, 0x4fd3135cc0f01073}, {0x1bd9a7b3a2626fc1, 0xa68c8404e9a32e9d, 0x96a1c84ef5eda06b}}},
	} {
		n := tc.n
		var a []int64
		if tc.d == 0 {
			a = sumcases.SignedBranch()
		} else {
			a = sumcases.SignedHierarchy(tc.d)
			for j, x := range sumcases.HiddenHierarchy(tc.d) {
				if magnitude(a[j]) != x {
					t.Fatal("magnitude", n, j)
				}
			}
		}
		if len(a) != n*n || a[0] != tc.first || a[1] != tc.second || a[n] != tc.below || a[len(a)-1] != tc.last {
			t.Fatal(n, "fixture order")
		}
		nneg, rmax := 0, int64(0)
		cols := make([]int64, n)
		for i := range n {
			var sum int64
			for j, x := range a[i*n:][:n] {
				if x < 0 {
					nneg++
				}
				z := magnitude(x)
				if z <= 0 || sum > math.MaxInt64-z || cols[j] > math.MaxInt64-z {
					t.Fatal("range")
				}
				sum += z
				cols[j] += z
			}
			rmax = max(rmax, sum)
		}
		if nneg != tc.neg || rmax != tc.row || slices.Max(cols) != tc.col || max(tc.row, tc.col) > math.MaxInt64/128 {
			t.Fatal("bounds", n, nneg, rmax, slices.Max(cols))
		}
		p, err := CompileWith(a, n, Options{Search: Minors})
		s := p.Stats()
		if err != nil || s.Multiplies != tc.ops || s.Additions != tc.ops-n {
			t.Fatal(n, s, err)
		}
		signedCheck(t, p, a, tc.expected)
		t.Log("order", n, "negative", nneg, "multiplies", s.Multiplies, "outputs", n*12)

		// Every edit below preserves magnitude and parity. First break one
		// rectangle, then leave its rank one but break clean sign consistency.
		requireLeaf := func() {
			if _, err := p.Refit(a); err != ErrStructure {
				t.Fatal("fixed layout should reject", n)
			}
			r, err := CompileWith(a, n, Options{Search: Minors})
			if err != nil || r.Stats().Levels != 0 {
				t.Fatal("unexpected split", n, err, r.Stats())
			}
			check(t, a, r, 1, false)
		}
		a[tc.bad] *= -1
		requireLeaf()
		a[tc.bad] *= -1
		z := p.split
		b := z.b
		rows, columns := z.maps(0, 0)
		h := z.lines[0][0].transforms[0]
		clean := 0
		for _, c := range h.corrections {
			if c.i == 0 && c.j == 0 {
				clean = 1
			}
		}
		flipColumn := func() {
			for _, r := range rows[:b] {
				a[r*n+columns[clean*b]] *= -1
			}
		}
		flipColumn()
		requireLeaf()
		flipColumn()
		if tc.d > 0 {
			// The complete first inner input slice of one child now changes
			// sign in one output position. The root is still valid. That one
			// child's own rectangles cannot absorb a single entry sign flip.
			for j := range b / 2 {
				a[rows[0]*n+columns[j*b]] *= -1
			}
			r, err := CompileWith(a, n, Options{Search: Minors})
			if err != nil || r.Stats().Internal != s.Internal-1 || r.Stats().Multiplies != tc.ops+b*b-(2*tc.d*b+4*b-4*tc.d) {
				t.Fatal("partial", n, r.Stats(), err)
			}
			check(t, a, r, 1, false)
			check(t, a, r, 4, false)
		}
	}
}
