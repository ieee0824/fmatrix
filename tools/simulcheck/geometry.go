package main

import (
	"fmatrix/internal/benchpair"
	"math/bits"
)

type geoPlan struct {
	channels, q, k, n int
	left, product     []float32
	limits            []int
	hot               []bool
	fallback          bool
}

type geoStats struct {
	energy, initial, expected                          int64
	failed, wide, nearest, full, ties, probes, changed int
	fallback                                           bool
}

func (r *rowData) geometry(channels int) *geoPlan {
	if r.m < 1 || r.m > 3072 || r.n < 1 || r.n > 3072 || r.k < 1 || r.k > 2047 {
		panic("geometry shape")
	}
	if channels != 1 && channels != 2 && channels != 4 {
		panic("geometry channels")
	}
	if r.m%(3*channels) != 0 {
		return &geoPlan{fallback: true}
	}
	h, k := r.m/3, r.k
	q := h / channels
	p := &geoPlan{channels: channels, q: q, k: k, n: r.n, left: make([]float32, h*k),
		product: make([]float32, h*r.n), limits: make([]int, h), hot: make([]bool, q*((r.n+geoSpan-1)/geoSpan))}
	p.pack(r)
	return p
}

func (p *geoPlan) pack(r *rowData) {
	if p.q == 0 {
		p.fallback = true
		return
	}
	q, k, c := p.q, p.k, p.channels
	p.fallback = false
	for i := range q {
		var mass geoQuad
		for l := range k {
			var x, y, h geoQuad
			for j := range c {
				at := (i+j*q)*k + l
				x[j] = int(r.a[at])
				y[j] = int(r.a[at+q*c*k])
				h[j] = int(r.a[at+2*q*c*k])
			}
			z := geoPack(c, x, y, h)
			for j := range c {
				p.left[(i+j*q)*k+l] = float32(z[j])
				mass[j] += oddAbs(z[j])
			}
		}
		for j := range c {
			idx := i + j*q
			p.limits[idx] = min((1<<24)-512, (1<<25)-mass[j])
			p.fallback = p.fallback || p.limits[idx] < 0
		}
	}
}

// Interleaved nonzero and negative masks. A probe gives the exact
// signed dot, even on inputs for which the packed sum was rounded.
type geoMask struct{ nonzero, negative uint64 }
type geoInputs struct {
	words     int
	a         []geoMask
	b         [benchpair.Changes][]geoMask
	gramLeft  []int32
	gramRight [benchpair.Changes][]int32
}

func (r *rowData) geoInputs() *geoInputs {
	words := (r.k + 63) / 64
	g := r.k * (r.k + 1) / 2
	p := &geoInputs{words: words, a: make([]geoMask, r.m*words), gramLeft: make([]int32, g)}
	for j := range r.b {
		p.b[j] = make([]geoMask, r.n*words)
		p.gramRight[j] = make([]int32, g)
	}
	return p
}

func geoMaskLine(dst []geoMask, x []int8, k, stride int) {
	for i := range dst {
		var m geoMask
		for j := 64 * i; j < min(k, 64*i+64); j++ {
			v := int(x[j*stride])
			m.nonzero |= uint64(v&1) << (j & 63)
			m.negative |= uint64((v>>1)&1) << (j & 63)
		}
		dst[i] = m
	}
}

func (in *geoInputs) dot(j, row, col int) int {
	w := in.words
	a, b := in.a[row*w:][:w], in.b[j][col*w:][:w]
	return geoDot(a, b)
}

func geoDot(a, b []geoMask) int {
	v := 0
	for i, x := range a {
		z := x.nonzero & b[i].nonzero
		v += bits.OnesCount64(z) - 2*bits.OnesCount64(z&(x.negative^b[i].negative))
	}
	return v
}

func (in *geoInputs) direct(j, i, q, c, col int) (v geoAnswer) {
	for l := range 3 * c {
		v[l] = in.dot(j, i+l*q, col)
	}
	return
}

type geoBlock struct {
	src    [4][]float32
	dst    [12][]float32
	limits geoQuad
}

func (p *geoPlan) block(i, lo, hi int, dst []float32) (d geoBlock) {
	for j := range 3 * p.channels {
		row := i + j*p.q
		start := row * p.n
		d.dst[j] = dst[start+lo : start+hi]
		if j < p.channels {
			d.src[j] = p.product[start+lo : start+hi]
			d.limits[j] = p.limits[row]
		}
	}
	return
}
func (d *geoBlock) store(col, c int, v geoAnswer) {
	for j, x := range v[:3*c] {
		d.dst[j][col] = float32(x)
	}
}
func (d *geoBlock) read(col, c int) (v geoAnswer) {
	for j := range 3 * c {
		v[j] = int(d.dst[j][col])
	}
	return
}

// Rebuild every score of a questionable block using integer arithmetic.
// The provisional sum of an unsafe block is never used for acceptance.
func (p *geoPlan) rescan(d *geoBlock, in *geoInputs, j, i, col int, st *geoStats) (sum int64, maximum int) {
	st.failed++
	c := p.channels
	for l := range d.src[0] {
		var z geoQuad
		unsafe := false
		for a := range c {
			z[a] = int(d.src[a][l])
			if oddAbs(z[a]) > d.limits[a] {
				unsafe = true
			}
		}
		var v geoAnswer
		var tie bool
		switch {
		case unsafe:
			v = in.direct(j, i, p.q, c, col+l)
			st.wide++
		case c == diamondGeometry:
			var slow bool
			v, slow, tie = diamondNearest(z[0], z[1])
			if slow {
				st.nearest++
			}
		case c == octetGeometry:
			var passes int
			v, passes, tie = octetNearest(z)
			if passes > 1 {
				st.nearest++
			}
			if passes > 2 {
				st.full++
			}
		default:
			v = squareNearest(z[0])
		}
		if tie {
			st.ties++
			v = in.direct(j, i, p.q, c, col+l)
		}
		sum += int64(v.energy(c))
		maximum = max(maximum, v.peak(c))
		d.store(l, c, v)
	}
	return
}

// Hot positions are a speed heuristic only. Failure to eliminate the
// whole deficit leads to a certified pair product.
func (p *geoPlan) probe(in *geoInputs, j int, dst []float32, threshold int, st *geoStats) {
	stride := (p.n + geoSpan - 1) / geoSpan
	for index, hot := range p.hot {
		if !hot {
			continue
		}
		i, col := index/stride, (index%stride)*geoSpan
		d := p.block(i, col, min(col+geoSpan, p.n), dst)
		for l := range d.dst[0] {
			v := d.read(l, p.channels)
			if v.peak(p.channels) < threshold {
				continue
			}
			st.probes++
			got := in.direct(j, i, p.q, p.channels, col+l)
			if got == v {
				continue
			}
			delta := int64(got.energy(p.channels) - v.energy(p.channels))
			if delta <= 0 || delta > st.expected-st.energy {
				panic("geo local deficit")
			}
			st.changed++
			st.energy += delta
			d.store(l, p.channels, got)
			if st.energy == st.expected {
				return
			}
		}
	}
}
