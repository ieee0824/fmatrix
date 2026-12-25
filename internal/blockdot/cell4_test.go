package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare the one-pass histogram with three independent fixed-group
// preparations. Include partial cells, dense ranges with holes, and
// segments whose first cell is not the matrix's first cell.
func TestCell4Minimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(98362, 311))
	for _, k := range []int{1, 2, 3, 4, 6, 9, 14, 15, 16, 17, 31, 34, 60, 123, 271, 8179, 8191, 8192, 8193, 16387} {
		for test := range 8 {
			m := 1 + rng.IntN(11)
			a := make([]int8, m*k)
			for i := range a {
				density := []int{0, 100, 2, 5, 12, 25, 50, 83}[test]
				if test > 2 && (i%k)/37%4 == 1 {
					density = 94
				}
				if rng.IntN(100) < density {
					a[i] = int8(rng.Uint32()) | 1
				}
			}
			before := slices.Clone(a)
			got, err := PackCell4(a, m, k)
			if err != nil || !slices.Equal(before, a) {
				t.Fatal(err)
			}
			pack := func() *Patch4 {
				p, err := PackChain4(a, m, k, false, false)
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			best := pack()
			var order cellOrder
			for _, shift := range []uint{16, 2, 0} {
				p := pack()
				q := chooseCells(p, shift)
				if p.Bytes()+len(q.codes) < best.Bytes()+len(order.codes) {
					best, order = p, q
				}
			}
			if got.Bytes() != best.Bytes()+len(order.codes) || got.order.shift != order.shift ||
				!slices.Equal(got.order.codes, order.codes) || !slices.Equal(got.p.sparse, best.sparse) ||
				!slices.Equal(got.p.desc, best.desc) || !slices.Equal(got.p.outside, best.outside) || !slices.Equal(got.p.dense, best.dense) {
				t.Fatalf("%d by %d trial %d: got %d B / %d tags, want %d B / %d tags", m, k, test, got.Bytes(), got.OrderBytes(), best.Bytes()+len(order.codes), len(order.codes))
			}
		}
	}
	if p, err := PackCell4(nil, 1, 1); p != nil || err != ErrShape {
		t.Fatal("invalid plan")
	}
	for _, p := range []*Cell4{nil, {}} {
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("nil plan")
		}
	}
}
