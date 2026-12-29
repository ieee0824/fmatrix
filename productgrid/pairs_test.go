package productgrid

import "testing"

func TestBinaryCost(t *testing.T) {
	for _, z := range []struct {
		axes         []Axis
		saved, extra int
	}{
		{[]Axis{{2, 1}, {2, 1}, {2, 1}}, 12, 24},
		{[]Axis{{2, 2}, {3, 1}, {2, 1}}, 12, 12},
		{[]Axis{{4, 1}, {3, 2}}, 0, 0},
	} {
		a, n := generate(z.axes, 681)
		p, e := CompilePeaks(a, n)
		if e != nil {
			t.Fatal(e)
		}
		prev := p.Stats()
		q := p.DirectPairs()
		got := q.Stats()
		if prev.Additions-got.Additions != z.saved || got.Multiplies-prev.Multiplies != z.extra || p.Stats() != prev {
			t.Fatal(prev, got, z)
		}
		checkProducts(t, a, n, q)
	}
}
