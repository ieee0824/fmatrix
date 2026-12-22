package fmatrix

import (
	"cmp"
	"encoding/binary"
	"math"
	"slices"
)

// A breakpoint changes the nearest unsigned magnitude code by one.
// extra is +1 or -1 only for the asymmetric endpoint: it says which
// sign of the stored scale lets this value use the most negative code.
type scaleBreak struct {
	at, magnitude float64
	delta         int32
	extra         int8
}

// fitScales visits every nearest-code region for both scale orientations
// at once. Given nonnegative a and magnitude codes q, the best scale is
// s=(a.q)/(q.q). Minimize ||a||²-(a.q)²/(q.q). Outside its region the
// candidate q is still a feasible assignment and cannot beat a global
// minimum. The minimizing assignment itself occurs along this path.
// At a simultaneous transition the tied assignments give the same error
// at the boundary, so a fixed order within ties is sufficient.
func fitScales(block []float32, bits int, asymmetric bool, buf []scaleBreak) [2]float32 {
	limit := 1<<(bits-1) - 1
	last := limit
	if asymmetric {
		last++
	}
	e := buf[:0]
	for _, v := range block {
		if v == 0 {
			continue
		}
		a := math.Abs(float64(v))
		for code := 0; code < last; code++ {
			d := int32(2*code + 1)
			var orientation int8
			if code == limit {
				orientation = 1
				if v > 0 {
					orientation = -1
				}
			}
			e = append(e, scaleBreak{2 * a / float64(d), a, d, orientation})
		}
	}
	slices.SortFunc(e, func(x, y scaleBreak) int {
		if c := cmp.Compare(y.at, x.at); c != 0 {
			return c
		}
		if c := cmp.Compare(x.delta, y.delta); c != 0 {
			return c
		}
		return cmp.Compare(x.extra, y.extra)
	})
	var dot, best [2]float64
	var norm [2]int
	var scales [2]float32
	for _, p := range e {
		for side := range 2 {
			if side == 1 && !asymmetric || p.extra != 0 && int(p.extra) != 1-2*side {
				continue
			}
			dot[side] += p.magnitude
			norm[side] += int(p.delta)
			score := dot[side] * dot[side] / float64(norm[side])
			if score > best[side] {
				best[side] = score
				scales[side] = float32(float64(1-2*side) * dot[side] / float64(norm[side]))
			}
		}
	}
	return scales
}

// PackProjectionL2 minimizes per-block reconstruction error before the
// integer data are shipped. The layout and inference kernels are unchanged.
// With bothSigns, [-8,7] or [-128,127] also admits the reversed codebook
// through a negative scale. Without it, use the symmetric range. Falls back
// to the usual peak scale if FP32 reconstruction would have greater L2 error.
func PackProjectionL2(w []float32, m, k int, layout ProjectionLayout, bothSigns bool) (*Projection, bool) {
	p, ok := PackProjection(w, m, k, layout)
	if !ok || p.bits == 32 {
		return nil, false
	}
	limit := int(1)<<(p.bits-1) - 1
	lo := -limit
	if bothSigns {
		lo--
	}
	raw := m * k * p.bits / 8
	events := make([]scaleBreak, 0, p.group*(limit+1))
	tmp := make([]int8, p.group)
	for i := 0; i < len(w); i += p.group {
		s := p.scale(i)
		if s == 0 {
			continue
		}
		block := w[i : i+p.group]
		var best float64
		for j, v := range block {
			z := float32(p.q(i/k, i%k+j)) * s
			d := float64(z) - float64(v)
			best += d * d
		}
		if best == 0 {
			continue
		}
		for _, candidate := range fitScales(block, p.bits, bothSigns, events) {
			if candidate == 0 || !projectionValue(candidate) {
				continue
			}
			// Include the two adjacent representable scales, since the decoded
			// product is itself rounded to FP32.
			for _, scale := range [3]float32{candidate, math.Nextafter32(candidate, 0), math.Nextafter32(candidate, float32(math.Copysign(math.Inf(1), float64(candidate))))} {
				if scale == 0 || !projectionValue(scale) {
					continue
				}
				var cost float64
				for j, v := range block {
					q := int8(min(float64(limit), max(float64(lo), math.RoundToEven(float64(v)/float64(scale)))))
					tmp[j] = q
					z := float32(q) * scale
					d := float64(z) - float64(v)
					cost += d * d
				}
				if !(cost < best) {
					continue
				}
				best = cost
				binary.LittleEndian.PutUint32(p.data[raw+4*(i/p.group):], math.Float32bits(scale))
				for j, q := range tmp {
					pos := p.intIndex(i/k, i%k+j)
					if p.bits == 8 {
						p.data[pos] = byte(q)
					} else {
						shift := uint(4 * (pos & 1))
						p.data[pos/2] = (p.data[pos/2] &^ (15 << shift)) | (byte(q+8) << shift)
					}
				}
			}
		}
	}
	return p, true
}
