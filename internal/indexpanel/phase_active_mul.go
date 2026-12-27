//go:build !armprobe || phaseprobe

package indexpanel

func (g *phaseList) buildD(w []uint32, b []int8, i, rot int) {
	base := phaseCenter(i, true)
	lo, hi, _ := g.clipped(i)
	x := 128*i/14 + rot + lo
	total := phaseInput(b, x)
	for j := 1; j < hi-lo; j++ {
		total += phaseInput(b, x+j)
	}
	phaseGroup(w, b, base, total, x, hi-lo-1, 0, 0, true)
}

func (p *ActivePhases) stage(w []uint32, b []int8, dst []int32, g *phaseList, i, rot int) {
	layout := phaseAt(i, true)
	k := 24 - layout.size
	x := layout.x + rot
	total := phaseGet(w, layout.d0) + phaseGet(w, layout.d1)
	seed := (total+1)>>1 + phaseBias
	if lo, _, fixed := g.clipped(i); fixed {
		seed += phaseInput(b, x+lo-1)
	}
	s := g[i]
	at := layout.outer
	split := s.split(k)
	if s >= 128 && !split {
		at += phaseGroup(w, b, at, seed, 0, 0, x+layout.size, k+s.last(), false)
	}
	for h := 1; h <= 7; h++ {
		if !s.has(h) {
			continue
		}
		v := seed + phaseInput(b, x-h)
		at += phaseGroup(w, b, at, v, x-h+1, h-1, x+layout.size, max(0, k-h), false)
	}
	p.rows.output(dst, w, uint32(i), layout, nil)
	if split {
		// The same two center tables are still live. Reuse only P.
		phaseGroup(w, b, layout.outer, seed, 0, 0, x+layout.size, k+s.last(), false)
		p.rows.output(dst, w, uint32(14+i/7), layout, nil)
	}
}

func (p *ActivePhases) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.rows.data) == 0 || len(b) != 512 || len(w) < p.WorkLen4() || len(dst) != 4*len(p.rows.data) {
		return ErrShape
	}
	g := p.list(p.config)
	first := 0
	for j, s := range g {
		if s == 0 {
			first = (j + 1) % 14
			break
		}
	}
	rot := int(p.config & 63)
	for step := range 14 {
		i := (first + step) % 14
		if g[i] == 0 {
			continue
		}
		if step == 0 || g[(i+13)%14] == 0 {
			g.buildD(w, b, i, rot)
		}
		g.buildD(w, b, (i+1)%14, rot)
		p.stage(w, b, dst, &g, i, rot)
	}
	return nil
}
