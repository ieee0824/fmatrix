//go:build goexperiment.simd

package main

import "simd"

// Only consume the energy of a completely accepted block. For up to
// 128 cells every accepted partial sum fits the binary32 integer range.
// Any scalar tail is handled by the integer decoder for that block.
func geoResult(sum, peak, excess simd.Float32s) (int64, int, bool) {
	var v, p, f [16]float32
	sum.Store(v[:])
	peak.Store(p[:])
	excess.Store(f[:])
	var energy int64
	maximum := 0
	for i := range sum.Len() {
		if f[i] > 0 {
			return 0, 0, false
		}
		energy += int64(v[i])
		maximum = max(maximum, int(p[i]))
	}
	return energy, maximum, true
}

const geoBias = float32(1.5 * (1 << 23))

func geoSquare(d *geoBlock) (int64, int, bool) {
	w, n := simd.Float32s{}.Len(), len(d.src[0])
	if n%w != 0 {
		return 0, 0, false
	}
	bias := simd.BroadcastFloat32s(geoBias)
	inv, inv2 := simd.BroadcastFloat32s(1.0/195), simd.BroadcastFloat32s(1.0/(195*195))
	neg := simd.BroadcastFloat32s(-195)
	limit := simd.BroadcastFloat32s(float32(d.limits[0]))
	var sum, peak, raw simd.Float32s
	for i := 0; i < n; i += w {
		a := simd.LoadFloat32s(d.src[0][i:])
		q, h := a.MulAdd(inv, bias).Sub(bias), a.MulAdd(inv2, bias).Sub(bias)
		x, y := q.MulAdd(neg, a), h.MulAdd(neg, q)
		x.Store(d.dst[0][i:])
		y.Store(d.dst[1][i:])
		h.Store(d.dst[2][i:])
		sum = x.MulAdd(x, y.MulAdd(y, sum))
		peak = peak.Max(x.Abs().Max(y.Abs()))
		raw = raw.Max(a.Abs())
	}
	excess := raw.Sub(limit).Max(peak.Sub(simd.BroadcastFloat32s(97)))
	return geoResult(sum, peak, excess)
}

func geoDiamond(d *geoBlock) (int64, int, bool) {
	w, n := simd.Float32s{}.Len(), len(d.src[0])
	if n%w != 0 {
		return 0, 0, false
	}
	bias, half := simd.BroadcastFloat32s(geoBias), simd.BroadcastFloat32s(.5)
	inv, inv2 := simd.BroadcastFloat32s(1.0/164), simd.BroadcastFloat32s(1.0/(164*231))
	neg, neg2 := simd.BroadcastFloat32s(-164), simd.BroadcastFloat32s(-231)
	var sum, low, mid, rawA, rawB, fraction simd.Float32s
	for i := 0; i < n; i += w {
		a, b := simd.LoadFloat32s(d.src[0][i:]), simd.LoadFloat32s(d.src[1][i:])
		p, q := a.MulAdd(inv, bias).Sub(bias), b.MulAdd(inv, bias).Sub(bias)
		g, h := a.MulAdd(inv2, bias).Sub(bias), b.MulAdd(inv2, bias).Sub(bias)
		x, y := p.MulAdd(neg, a), q.MulAdd(neg, b)
		s, t := g.MulAdd(neg2, p), h.MulAdd(neg2, q)
		u, v := s.Add(t).Mul(half), t.Sub(s).Mul(half)
		x.Store(d.dst[0][i:])
		y.Store(d.dst[1][i:])
		u.Store(d.dst[2][i:])
		v.Store(d.dst[3][i:])
		g.Store(d.dst[4][i:])
		h.Store(d.dst[5][i:])
		// Equal parity of s,t makes BOTH halves integers.
		fraction = fraction.Max(u.Add(bias).Sub(bias).Sub(u).Abs())
		sum = x.MulAdd(x, y.MulAdd(y, u.MulAdd(u, v.MulAdd(v, sum))))
		low, mid = low.Max(x.Abs().Max(y.Abs())), mid.Max(s.Abs().Max(t.Abs()))
		rawA, rawB = rawA.Max(a.Abs()), rawB.Max(b.Abs())
	}
	excess := rawA.Sub(simd.BroadcastFloat32s(float32(d.limits[0]))).Max(rawB.Sub(simd.BroadcastFloat32s(float32(d.limits[1]))))
	excess = excess.Max(fraction).Max(low.Sub(simd.BroadcastFloat32s(81))).Max(mid.Sub(simd.BroadcastFloat32s(115)))
	return geoResult(sum, low.Max(mid), excess)
}

func geoOctet(d *geoBlock) (int64, int, bool) {
	w, n := simd.Float32s{}.Len(), len(d.src[0])
	if n%w != 0 {
		return 0, 0, false
	}
	bias, half := simd.BroadcastFloat32s(geoBias), simd.BroadcastFloat32s(.5)
	inv, inv2 := simd.BroadcastFloat32s(1.0/138), simd.BroadcastFloat32s(1.0/275)
	neg, neg2 := simd.BroadcastFloat32s(-138), simd.BroadcastFloat32s(-275)
	// The inverse mixes three integers. Reserve room for a separately
	// rounded product when subtracting the first quotient.
	bound := min(((1<<24)-512)/3, d.limits[0], d.limits[1], d.limits[2], d.limits[3])
	var sum, maximum, raw, fraction, zero simd.Float32s
	for i := 0; i < n; i += w {
		a, b := simd.LoadFloat32s(d.src[0][i:]), simd.LoadFloat32s(d.src[1][i:])
		c, e := simd.LoadFloat32s(d.src[2][i:]), simd.LoadFloat32s(d.src[3][i:])
		raw = raw.Max(a.Abs().Max(b.Abs())).Max(c.Abs().Max(e.Abs()))
		// T^-1 z and rounded quotients. The exact identities do not
		// depend on hitting the nearest quotient on this path.
		j, k := a.Sub(b), c.Sub(e)
		u0, u1 := k.Sub(b), a.Sub(k)
		u2, u3 := zero.Sub(j).Sub(e), j.Add(c)
		p0, p1 := u0.MulAdd(inv, bias).Sub(bias), u1.MulAdd(inv, bias).Sub(bias)
		p2, p3 := u2.MulAdd(inv, bias).Sub(bias), u3.MulAdd(inv, bias).Sub(bias)
		r0, r1 := p0.MulAdd(neg, u0), p1.MulAdd(neg, u1)
		r2, r3 := p2.MulAdd(neg, u2), p3.MulAdd(neg, u3)
		r0.Store(d.dst[0][i:])
		r1.Store(d.dst[1][i:])
		r2.Store(d.dst[2][i:])
		r3.Store(d.dst[3][i:])
		energy := r0.MulAdd(r0, r1.MulAdd(r1, r2.MulAdd(r2, r3.Mul(r3))))
		// q = T p, h = round(q/275), y = (q-275h)/2.
		left, right := p0.Add(p1), p2.Add(p3)
		q0, q1 := p1.Add(right), right.Sub(p0)
		q2, q3 := p3.Sub(left), zero.Sub(left).Sub(p2)
		h0, h1 := q0.MulAdd(inv2, bias).Sub(bias), q1.MulAdd(inv2, bias).Sub(bias)
		h2, h3 := q2.MulAdd(inv2, bias).Sub(bias), q3.MulAdd(inv2, bias).Sub(bias)
		h0.Store(d.dst[8][i:])
		h1.Store(d.dst[9][i:])
		h2.Store(d.dst[10][i:])
		h3.Store(d.dst[11][i:])
		y0, y1 := h0.MulAdd(neg2, q0).Mul(half), h1.MulAdd(neg2, q1).Mul(half)
		y2, y3 := h2.MulAdd(neg2, q2).Mul(half), h3.MulAdd(neg2, q3).Mul(half)
		y0.Store(d.dst[4][i:])
		y1.Store(d.dst[5][i:])
		y2.Store(d.dst[6][i:])
		y3.Store(d.dst[7][i:])
		fraction = fraction.Max(y0.Add(bias).Sub(bias).Sub(y0).Abs()).Max(y1.Add(bias).Sub(bias).Sub(y1).Abs())
		fraction = fraction.Max(y2.Add(bias).Sub(bias).Sub(y2).Abs()).Max(y3.Add(bias).Sub(bias).Sub(y3).Abs())
		energy = y0.MulAdd(y0, y1.MulAdd(y1, y2.MulAdd(y2, y3.MulAdd(y3, energy))))
		sum = sum.Add(energy)
		maximum = maximum.Max(energy)
	}
	excess := raw.Sub(simd.BroadcastFloat32s(float32(bound))).Max(fraction).Max(maximum.Sub(simd.BroadcastFloat32s(18837)))
	// An energy bound also bounds every individual digit. A high
	// returned peak only requests a scan if the global score fails.
	return geoResult(sum, maximum, excess)
}
