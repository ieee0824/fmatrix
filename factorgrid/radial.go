package factorgrid

import "slices"

// Test every candidate orientation. A co-occurrence path can also
// arise at larger distances, so finding a path never suffices.
func identifyRadial(v view) (*layer, []uint64, error) {
	z, ok := v.level()
	if !ok {
		return nil, nil, ErrJohnson
	}
	for _, w := range z.routes() {
		if l, ok := z.tryProfile(w); ok {
			return l, w, nil
		}
	}
	return nil, nil, ErrJohnson
}

func (z leveled) tryProfile(w []uint64) (*layer, bool) {
	p, ok := z.match(w[0])
	if !ok {
		return nil, false
	}
	r := len(w) - 1
	size := len(p.rr)
	radius := make([]int, size)
	degree := 0
	for i, row := range p.rr {
		d := slices.Index(w, z.cell(row, p.cc[0]))
		if d < 0 || (d == 0) != (i == 0) {
			return nil, false
		}
		radius[i] = d
		if d == 1 {
			degree++
		}
	}
	if degree%r != 0 {
		return nil, false
	}
	b, ok := combinations(r+degree/r, r, size)
	if !ok {
		return nil, false
	}
	s := layerReader{radius, func(x, y int) int {
		return slices.Index(w, z.cell(p.rr[x], p.cc[y])) - radius[y]
	}}
	rank, h, _, ok := s.identify(b)
	if !ok {
		return nil, false
	}
	l, err := checkLayer(z.view, p, b, 0, rank, h, w)
	return l, err == nil
}
