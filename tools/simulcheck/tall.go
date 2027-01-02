package main

import "fmatrix/internal/depthplan"

// A band is completed before the next one. Within the band, divide the
// depth into nearly equal multiples of unit. The partition is a function
// of dimensions alone, so all four right operands use the same plan.
type tallOrder struct {
	name   string
	parts  []depthplan.Band
	unit   int
	retain bool
}

func tallOrders(m, k, n int) []tallOrder {
	if n%5 != 0 {
		panic("strip width")
	}
	s := depthplan.Shape{Rows: m, Cols: 2 * n / 5, Inner: k, Words: int64(m) * int64(n)}
	first := s.Shortest()
	calls := depthplan.Calls(first)
	best := s.FewestBands(calls)
	if len(best) == 0 {
		panic("strip capacity")
	}
	v := []tallOrder{
		{"tall", best, 1, false},
		{"first", first, 1, false},
		{"more", s.FewestBands(calls + 1), 1, false},
		{"roots", s.RootBands(), 1, false},
	}
	for i, u := range []int{16, 32, 64} {
		a := s.ShortestOn(u, u)
		if len(a) == 0 {
			continue
		}
		p := s.FewestOn(depthplan.Calls(a), u, u)
		v = append(v, tallOrder{[3]string{"grid16", "grid32", "grid64"}[i], p, u, false})
	}
	return append(v, tallOrder{"retain", best, 1, true})
}

type tallStats struct {
	roomStats
	bands, adds, left, right, peakWords, external int
}

func (p *wavesPlan) tallPanels(a, b []float32, j, begin, rows, at, d int) {
	if d == p.k {
		readRoomPanel(a, p.left, begin*p.k)
	} else {
		for r := range rows {
			readRoomPanel(a[r*d:][:d], p.left, (begin+r)*p.k+at)
		}
	}
	if b == nil {
		return
	}
	h := p.n / 5
	for l := range d {
		x, y := b[l*p.l:][:h], b[l*p.l+h:][:h]
		for col, id := range p.right[j][(at+l)*h:][:h] {
			z := p.values[id]
			x[col], y[col] = z[0], z[1]
		}
	}
}
