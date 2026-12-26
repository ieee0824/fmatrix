//go:build !armprobe || quickprobe

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// Use a small field only to propose a chart. A plan is accepted only
// after exact integer verification for every row. The nonzero minor
// over the field proves a lower bound on the rational rank.
const smallPrime = 8191

type smallChart struct {
	active []byte
	first  [256]bool
	q      int
	free   [32]byte
	basis  [32][256]uint16
}

func smallInverse(x uint16) uint32 {
	// For a nonzero pivot x and prime p, x^(p-2) is its inverse.
	a, b := uint32(x), uint32(1)
	for e := smallPrime - 2; e > 0; e >>= 1 {
		if e&1 != 0 {
			b = b * a % smallPrime
		}
		a = a * a % smallPrime
	}
	return b
}

func (c *smallChart) reduce(dst, src *[256]uint16, col byte) {
	if dst[col] == 0 {
		return
	}
	scale := uint32(smallPrime - dst[col])
	for _, x := range c.active {
		dst[x] = uint16((uint32(dst[x]) + scale*uint32(src[x])) % smallPrime)
	}
}

func (c *smallChart) pivot(i int, x byte) {
	r := &c.basis[i]
	inv := smallInverse(r[x])
	for _, j := range c.active {
		r[j] = uint16(uint32(r[j]) * inv % smallPrime)
	}
	for h := 0; h < c.q; h++ {
		if h != i {
			c.reduce(&c.basis[h], r, x)
		}
	}
	c.free[i] = x
}

func (c *smallChart) extend(cols []byte) bool {
	var row [256]uint16
	for _, x := range c.active {
		if c.first[x] {
			row[x] = smallPrime - 1
		}
	}
	for _, x := range cols {
		if c.first[x] {
			row[x] = 0
		} else {
			row[x] = 1
		}
	}
	for h := 0; h < c.q; h++ {
		c.reduce(&row, &c.basis[h], c.free[h])
	}
	for _, x := range c.active {
		if row[x] != 0 {
			if c.q == 32 {
				return false
			}
			c.basis[c.q] = row
			c.q++
			c.pivot(c.q-1, x)
			break
		}
	}
	return true
}

// Any two reduced candidates |a|<=127, 1<=b<=31 with the same
// residue are equal: the cross difference is at most 7874 < 8191.
func liftSmall(v uint16) (int, int) {
	for d := 1; d <= 31; d++ {
		x := int(v) * d % smallPrime
		if x > smallPrime/2 {
			x -= smallPrime
		}
		if -127 <= x && x <= 127 {
			return x, d
		}
	}
	return 0, 0
}

func gcdSmall(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Exchange a free column when a coefficient has even denominator.
// Every exchange is invertible in our small field. For an exact chart
// it also removes at least one factor of two from its pivot determinant.
// The budget bounds work even if the proposed lift is spurious.
func (c *smallChart) orient() bool {
outer:
	for attempt := 0; attempt <= 64; attempt++ {
		for j := 0; j < c.q; j++ {
			for _, x := range c.active {
				_, d := liftSmall(c.basis[j][x])
				if d == 0 {
					return false
				}
				if d%2 == 0 {
					c.pivot(j, x)
					continue outer
				}
			}
		}
		return true
	}
	return false
}

type smallCheck struct {
	weight [256]uint64
	seed   uint64
	width  int
}

// The two's complement low 16 bits of num / den for odd den.
func smallCoefficient(num, den int) uint16 {
	x := uint16(1)
	for i := 0; i < 4; i++ {
		x *= 2 - uint16(den)*x
	}
	return uint16(num) * x
}

// Accumulate all equations into a single integer. A term that is
// nonzero over the rationals is present even if its residue vanishes.
func (c *smallChart) certificate(m, k, g int) (*Projection, smallCheck) {
	var check smallCheck
	var free [256]bool
	var terms [33][256]uint16
	var nonzero [33][256]bool
	for j := 0; j < c.q; j++ {
		x := c.free[j]
		free[x] = true
		terms[j][x] = 1
		nonzero[j][x] = true
	}
	count := c.q
	for _, x := range c.active {
		if free[x] {
			continue
		}
		var nums, dens [32]int
		common := 1
		for j := 0; j < c.q; j++ {
			a, d := liftSmall(c.basis[j][x])
			if d == 0 || d%2 == 0 {
				return nil, check
			}
			common = common / gcdSmall(common, d) * d
			// Bounds all sums, including the intercept, on 32-bit Go.
			if common > 1<<16 {
				return nil, check
			}
			nums[j], dens[j] = a, d
		}
		offset, bound := 0, uint(common)
		if c.first[x] {
			offset = common
		}
		check.weight[x] += uint64(common) << check.width
		for j := 0; j < c.q; j++ {
			if nums[j] == 0 {
				continue
			}
			h := c.free[j]
			v := nums[j] * (common / dens[j])
			if c.first[h] {
				offset -= v
			}
			check.weight[h] -= uint64(v) << check.width
			bound += uint(max(v, -v))
			terms[j][x] = smallCoefficient(nums[j], dens[j])
			nonzero[j][x] = true
			count++
		}
		if offset != 0 {
			terms[c.q][x] = smallCoefficient(offset, common)
			nonzero[c.q][x] = true
			count++
		}
		check.seed -= uint64(offset) << check.width
		bound += uint(max(offset, -offset))
		check.width += bits.Len(bound)
		if check.width > 64 {
			return nil, check
		}
	}
	p := &Projection{m: m, k: k, rank: c.q, groups: min(g, c.q), offsets: make([]uint16, c.q+2), terms: make([]projectionTerm, 0, count)}
	for j := 0; j <= c.q; j++ {
		for _, x := range c.active {
			if nonzero[j][x] {
				p.terms = append(p.terms, projectionTerm{uint16(x), terms[j][x]})
			}
		}
		p.offsets[j+1] = uint16(len(p.terms))
	}
	return p, check
}

// With <=32 check bits the low word can hold the row mask. Position
// lists are strictly increasing, so adding those bits never carries
// into the verification part of the word.
func (a projectionInput) encodeSmall(p *Projection, c *smallChart, v *smallCheck, compact bool) int {
	var selected [256]uint32
	for i := 0; i < c.q; i++ {
		selected[c.free[i]] = 1 << i
	}
	if c.q != 0 {
		if compact {
			size := projectionBytes(a.m, c.q)
			if size < 0 {
				return -1
			}
			p.bits = make([]byte, size)
		} else {
			p.words = make([]uint32, a.m)
		}
	}
	if v.width <= 32 {
		for _, x := range c.active {
			v.weight[x] = v.weight[x]<<32 | uint64(selected[x])
		}
		v.seed <<= 32
	}
	var acc uint64
	at, shift := 0, 0
	for i := 0; i < a.m; i++ {
		sum := v.seed
		var mask uint32
		if v.width <= 32 {
			for _, x := range a.row(i) {
				sum += v.weight[x]
			}
			mask = uint32(sum)
			sum >>= 32
		} else {
			for _, x := range a.row(i) {
				sum += v.weight[x]
				mask |= selected[x]
			}
		}
		if sum != 0 {
			return i
		}
		if c.q == 0 {
			continue
		}
		if !compact {
			p.words[i] = mask
			continue
		}
		acc |= uint64(mask) << shift
		shift += c.q
		if shift >= 32 {
			binary.LittleEndian.PutUint32(p.bits[at:], uint32(acc))
			acc >>= 32
			shift -= 32
			at += 4
		}
	}
	for ; at < len(p.bits); at++ {
		p.bits[at] = byte(acc)
		acc >>= 8
	}
	return a.m
}

// TrySmallProjection may decline a valid input. In particular it need
// not succeed for a rational pivot determinant divisible by 8191,
// coefficients outside our lift range or more than 64 check bits.
// There is no probabilistic acceptance and no floating-point operation.
func TrySmallProjection(cols []byte, m, k, d, g int, compact bool) (*Projection, bool) {
	if g < 1 || g > 5 || !validColumns(cols, m, k, d) {
		return nil, false
	}
	a := projectionInput{m: m, k: k, d: d, cols: cols}
	var c smallChart
	var used [256]bool
	for _, x := range cols {
		used[x] = true
	}
	for x := 0; x < k; x++ {
		if used[x] {
			c.active = append(c.active, byte(x))
		}
	}
	if len(c.active) > 96 {
		return nil, false
	}
	for _, x := range a.row(0) {
		c.first[x] = true
	}
	end := min(m, 65)
	for i := 1; i < end; i++ {
		if !c.extend(a.row(i)) {
			return nil, false
		}
	}
	// Failed proposals can be repaired with a later rank witness. Only
	// expand the sample a bounded number of times, then use the exact path.
	for attempt := 0; attempt < 4; attempt++ {
		if c.q > 16*g {
			return nil, false
		}
		witness := end
		if c.orient() {
			p, v := c.certificate(m, k, g)
			if p != nil {
				witness = a.encodeSmall(p, &c, &v, compact)
				if witness == m {
					return p, true
				}
				if witness < end {
					return nil, false
				}
			}
		}
		if end == m {
			return nil, false
		}
		old := c.q
		end = min(m, max(witness+1, 2*end-1))
		for i := witness; i < end; i++ {
			if !c.extend(a.row(i)) {
				return nil, false
			}
		}
		if c.q == old {
			return nil, false
		}
	}
	return nil, false
}
