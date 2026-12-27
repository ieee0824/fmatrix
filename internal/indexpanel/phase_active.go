//go:build !armprobe || phaseprobe

package indexpanel

import "math/bits"

// ActivePhases keeps just the 128-bit set of anchors and an orientation.
// The low six config bits rotate the 64-periodic partition. The top two
// bits move the boundaries before sections 5 and 12 by one position.
type ActivePhases struct {
	rows   Phases
	starts [16]byte
	config byte
}

func (p *ActivePhases) Bytes() int    { return 17 + p.rows.Bytes() }
func (p *ActivePhases) WorkLen4() int { return 1536 }

// Bit 7+t is set for a requested anchor t positions from the start
// of the first middle section. Negative t means a left end is mandatory.
type phaseSet uint16
type phaseList [14]phaseSet

func (s phaseSet) first() int     { return bits.TrailingZeros16(uint16(s)) - 7 }
func (s phaseSet) last() int      { return 8 - bits.LeadingZeros16(uint16(s)) }
func (s phaseSet) has(h int) bool { return s&(1<<(7-h)) != 0 }

func phaseSlack(i int, config byte) int {
	if i%7 == 5 {
		return 6 + int(config>>(6+i/7)&1)
	}
	if i%7 == 6 {
		return 6
	}
	return 7
}

func (p *ActivePhases) list(config byte) (groups phaseList) {
	for i := range 14 {
		x := (128*i/14 + int(config&63) - 7) & 127
		j := x >> 3
		v := uint32(p.starts[j]) | uint32(p.starts[(j+1)&15])<<8 | uint32(p.starts[(j+2)&15])<<16
		low, high := 7-phaseSlack(i, config), 7+rank5Width(i)-phaseSlack((i+1)%14, config)
		groups[i] = phaseSet((v >> (x & 7)) & ((1 << high) - (1 << low)))
	}
	return
}

func (g *phaseList) clipped(i int) (lo, hi int, fixed bool) {
	hi = rank5Width(i)
	prev, s := g[(i+13)%14], g[i]
	if prev == 0 && s != 0 && s.first() >= 0 {
		lo = s.first()
		if s&(s-1) == 0 {
			lo++
			fixed = true
		}
	} else if prev != 0 && s == 0 {
		hi += min(0, 24-hi-rank5Width((i+13)%14)+prev.last())
	}
	return
}

func (s phaseSet) sizes(k int) (right, left int) {
	if s >= 128 {
		right = 1 << (k + s.last())
	}
	for h := 1; h <= 7; h++ {
		if s.has(h) {
			left += 1 << max(k-1, h-1)
		}
	}
	return
}

func (s phaseSet) split(k int) bool {
	if k != 5 {
		return false
	}
	r, l := s.sizes(k)
	return r+l > 256
}

// The estimate counts arithmetic on one scalar column. Break ties by
// stage count, then central and outer entries, then configuration number.
type phaseCost struct{ ops, stages, d, p int }

func (c phaseCost) less(other phaseCost) bool {
	if c.ops != other.ops {
		return c.ops < other.ops
	}
	if c.stages != other.stages {
		return c.stages < other.stages
	}
	if c.d != other.d {
		return c.d < other.d
	}
	return c.p < other.p
}

func (g *phaseList) estimate() (c phaseCost) {
	all := true
	for i, s := range g {
		if s == 0 {
			all = false
		}
		if g[(i+13)%14] == 0 && s == 0 {
			continue
		}
		lo, hi, fixed := g.clipped(i)
		n := 1 << (hi - lo - 1)
		c.d += n
		c.ops += n - 1 + hi - lo - 1
		if fixed {
			c.ops++
		}
		if s == 0 {
			continue
		}
		k := 24 - rank5Width(i) - rank5Width((i+1)%14)
		r, l := s.sizes(k)
		c.stages++
		if k == 5 && r+l > 256 {
			c.stages++
		}
		c.p += r + l
		c.ops += r + l
		if r == 0 {
			c.ops++
		}
	}
	if all {
		c.d += 256
		c.ops += 263 // recreate D0 to close the cycle
	}
	return
}

// Choose at packing time. For the full circle all rotations of the
// same flag pair are equivalent, so the first rotation is sufficient.
func (p *ActivePhases) choose() phaseList {
	n := 64
	full := true
	for _, s := range p.starts {
		full = full && s == 255
	}
	if full {
		n = 1
	}
	var best phaseCost
	var result phaseList
	for flags := range 4 {
		for x := range n {
			cfg := byte(64*flags + x)
			g := p.list(cfg)
			c := g.estimate()
			if cfg == 0 || c.less(best) {
				p.config, best, result = cfg, c, g
			}
		}
	}
	return result
}

func phaseSigned(mask uint32, lo, hi int) (uint32, uint32) {
	sign := (mask >> (hi - 1)) & 1
	return (mask>>lo ^ -sign) & ((1 << (hi - lo - 1)) - 1), sign
}

func (g *phaseList) code(x int, mask uint32, cfg byte) uint32 {
	x = (x - int(cfg&63)) & 127
	at := (x + 7) & 127
	i := (14*(at+1) - 1) / 128
	if at == 128*i/14 && phaseSlack(i, cfg) == 6 {
		i--
	}
	j := (i + 1) % 14
	w := rank5Width(i)
	k := 24 - w - rank5Width(j)
	t := ((x - 128*i/14 + 7) & 127) - 7
	s := g[i]
	tag, e := i, 0
	// If the anchor is to the left, the next h-1 bits come from
	// that end. The remaining outside bits start beyond both centers.
	left := max(0, -t)
	center := mask >> left
	if t > 0 {
		center <<= t
	}
	right := int(center >> (24 - k))
	if left == 0 {
		if s.split(k) {
			tag = 14 + i/7
		}
		e = right
	} else {
		if s >= 128 && !s.split(k) {
			e = 1 << (k + s.last())
		}
		for h := 1; h < left; h++ {
			if s.has(h) {
				e += 1 << max(k-1, h-1)
			}
		}
		e += int(mask>>1)&((1<<(left-1))-1) + right<<(left-1)
	}
	lo, hi, _ := g.clipped(i)
	a, sa := phaseSigned(center, lo, hi)
	lo, hi, _ = g.clipped(j)
	b, sb := phaseSigned(center>>w, lo, hi)
	if w == 10 {
		a, b, sa, sb = b, a, sb, sa
	}
	return a | b<<8 | uint32(e)<<17 | sa<<26 | sb<<27 | uint32(tag)<<28
}

// PackActivePhases selects which right tables will be required using
// only the possible first positions. Column values of B are never used.
func PackActivePhases(cols []byte, m, k, d int) (*ActivePhases, error) {
	if k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &ActivePhases{rows: Phases{data: make([]uint32, m), mode: Plane6}}
	for i := range m {
		x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
		if !ok {
			return nil, ErrShape
		}
		p.starts[x>>3] |= 1 << (x & 7)
		p.rows.data[i] = uint32(x)<<24 | mask
	}
	g := p.choose()
	for i, word := range p.rows.data {
		p.rows.data[i] = g.code(int(word>>24), word&0xffffff, p.config)
	}
	for i := 0; i+32 <= m; i += 32 {
		phaseTranspose((*[32]uint32)(p.rows.data[i:]))
	}
	return p, nil
}
