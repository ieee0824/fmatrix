package panel

import (
	"math"
	"unsafe"

	"fmatrix/internal/blockdot"
)

// Select chooses one left format for a signed m×k by k×n product.
// uses is the expected number of products with this left operand.
// Zero requests the many-use limit (ignore setup in the estimate).
// The model targets single-core ARMv6 guest instructions. It is a
// heuristic, not a guarantee about elapsed time or retained space.
// No packing, multiplication, timing or heap allocation takes place.
func Select(src []int8, m, k, n, uses int) (Format, error) {
	if m < 1 || k < 1 || k > MaxInner || n < 1 || uses < 0 ||
		len(src)/k != m || len(src)%k != 0 || m > (math.MaxInt/4)/n || k > math.MaxInt/n ||
		m > math.MaxInt/16 || m > math.MaxInt/((k+15)&^15) {
		return 0, ErrShape
	}
	// A finite horizon is capped so the weighted prices below always
	// fit in int64, even for huge dimensions on a 64-bit host.
	const capPanels = 1 << 20
	panels := min(1+(n-1)/4, capPanels)
	passes := int(min(int64(capPanels), int64(panels)*int64(min(uses, capPanels))))
	if passes == 1 || passes > 0 && passes <= 3 && len(src) < 512 {
		if m <= (math.MaxInt/4-k-1)/(k+32) && uint64(m)*uint64(k) <= math.MaxUint32 && blockdot.Empty4(src) {
			return CSR, nil
		}
		return Dense, nil
	}
	limit := passes
	if uses == 0 {
		limit = capPanels
	}
	samples := min(8, m, 1+min(m, 2048)*min(limit, 256)/256)
	if m >= 64 {
		samples = 8
	} else if m >= 16 {
		samples = max(4, samples)
	}
	withPatch := limit >= 32 && k <= 8192
	var rows costs
	var recent [2]blockdot.Profile4
	var support [8]int
	var indices [8]int
	nz, closeBy := 0, 0
	span, extra := m/samples, m%samples
	start := 0
	seen := false
	state := uint32(0x419b73a1) + uint32(m)*4099 + uint32(k)*7919
	for t := 0; t < samples; t++ {
		width := span
		if t < extra {
			width++
		}
		state = state*1664525 + 1013904223
		i := sampleAt(start, width, samples, t, state)
		start += width
		a := src[i*k : (i+1)*k]
		p := blockdot.Sample4(a, withPatch, &recent)
		indices[t], support[t] = i, p.Nonzero
		nz += p.Nonzero
		closeBy += min(p.Adjacent, p.Pairs)
		seen = seen || p.Nonzero != 0
		rows.add(k, p, uintptr(unsafe.Pointer(&a[0]))&3 != 0, withPatch)
	}
	if !seen && m <= (math.MaxInt/4-k-1)/(k+32) && uint64(m)*uint64(k) <= math.MaxUint32 {
		return CSR, nil
	}
	tryShared := limit >= 64 && k >= 8 && k <= 8192 && samples == 8 && 4*closeBy >= 3*nz &&
		relatedRows(src, k, indices, support)
	return rows.pick(m, k, samples, passes, uintptr(unsafe.Pointer(&src[0]))&3 == 0, withPatch, tryShared), nil
}

// Test two fixed-size supports against the intersection variance under
// a uniform column permutation. This is a pricing heuristic, never a
// condition for correctness. The cap k <= 8192 bounds the left side by
// (k-1)*k^4/16, which fits int64.
func relatedRows(src []int8, k int, indices, support [8]int) bool {
	votes := 0
	width := int64(k)
	for t := 0; t < 8; t += 2 {
		if votes+(8-t)/2 < 3 {
			return false
		}
		a, b := int64(support[t]), int64(support[t+1])
		if a == 0 || b == 0 || a == width || b == width {
			continue
		}
		u := src[indices[t]*k : (indices[t]+1)*k]
		v := src[indices[t+1]*k : (indices[t+1]+1)*k]
		x := 0
		for i, w := range u {
			if w != 0 && v[i] != 0 {
				x++
			}
		}
		d := width*int64(x) - a*b
		if (width-1)*d*d >= 4*a*b*(width-a)*(width-b) {
			votes++
			if votes == 3 {
				return true
			}
		}
	}
	return false
}

// One row per stratum. For 4 or 8 sufficiently wide strata, also
// assign each residue modulo samples exactly once. Restrict the random
// offset to a multiple of samples after selecting the residue.
func sampleAt(start, width, samples, t int, state uint32) int {
	if (samples == 4 || samples == 8) && width >= samples {
		mask := samples - 1
		first := (5*t + 3 - start) & mask
		sh := 2
		if samples == 8 {
			sh++
		}
		count := 1 + ((width - 1 - first) >> sh)
		return start + first + int(uint64(state)*uint64(min(count, math.MaxInt32))>>32)<<sh
	}
	return start + int(uint64(state)*uint64(min(width, math.MaxInt32))>>32)
}

type rowCost struct{ setup, run int }
type costs [LocalPatch + 1]rowCost

func (v *rowCost) add(left, fresh int) {
	v.setup += left
	v.run += fresh
}

// Incremental per-row charges. Run costs come from the single-segment
// ARM loops. Preparation uses a coarse estimate per word and record.
func (c *costs) add(k int, p blockdot.Profile4, skew, patch bool) {
	z := p.Nonzero
	padded := (k + 15) &^ 15
	c[Dense].add(80+padded, 12+54*(padded/16))
	csr := 124 + 6*k + z/2
	if z == 0 {
		c[CSR].add(csr, 17)
		c[Indexed].add(csr, 17)
		for _, f := range [...]Format{Direct, Near1, Near2} {
			c[f].add(140+5*(k/4), 17)
		}
		c[Shared].add(260+7*k, 17)
		for _, f := range [...]Format{LocalOps, LocalBytes, LocalPatch} {
			c[f].add(154+6*(k/4), 16)
		}
		return
	}
	c[CSR].add(csr, 21+35*(z/4)+11*(z%4))
	if k > 16384 {
		return
	}
	a := p.Adjacent
	left := 190 + 5*(k/2) + 15*z + 19*min(a, k/4)
	c[Direct].add(left+34, 21+62*(a/4)+17*(a%4))
	if k > 8192 {
		return
	}
	c[Indexed].add(csr, 21+27*(z/4)+9*(z%4))
	// A lower bound is ceil(z/2). Allow a small fraction of unmatched
	// positions and charge the entire possible right table.
	r := (z+1)/2 + z/24
	c[Shared].add(260+7*k+80*z, 21+38*(r/4)+11*(r%4))
	c[Near1].add(left, 21+38*(a/4)+11*(a%4))
	b := p.NearTwo
	c[Near2].add(left, 21+38*(b/4)+11*(b%4))
	scan := 6 * ((k + 3) / 4)
	if skew {
		scan += 7 * (k / 4)
	}
	active := min(k/4, max((z+3)/4, 2*p.Pairs-z))
	for j, price := range [...]blockdot.RowPrice{p.Ops, p.Small} {
		pack := 240 + scan + 7*active
		if price.Dense > 0 {
			pack += price.Dense
		} else {
			pack += scan + 12*active
		}
		c[LocalOps+Format(j)].add(pack, 27+price.Score)
	}
	if patch {
		isolated := max(2*a-z, 2*p.Pairs-z)
		c[LocalPatch].add(2400+12*k+min(110*k, 850*isolated), 27+p.Patch.Score)
	}
}

func (c *costs) pick(m, k, samples, passes int, aligned, patch, shared bool) Format {
	// Scale both the sampled row sum and the fixed per-panel cost.
	// Saturation limits only the influence of the O(1) overhead.
	scale := int64(min(m, 65536))
	best := int64(math.MaxInt64)
	selected := Dense
	trial := func(f Format, fixed, start int) {
		work := int64(c[f].run)*scale + int64(samples*fixed)
		if passes != 0 {
			work = int64(c[f].setup)*scale + int64(samples*start) + int64(passes)*work
		}
		if work < best {
			best, selected = work, f
		}
	}
	if aligned && k%16 == 0 {
		c[Dense].setup = 0
	}
	right := 21*(k/4) + 63*(k%4)
	if k%16 != 0 {
		right += 48
	}
	trial(Dense, 330+right, 410)
	// The other layouts have stricter allocation bounds than Dense.
	if m > (math.MaxInt/4-k-1)/(k+32) || uint64(m)*uint64(k) > math.MaxUint32 {
		return selected
	}
	trial(CSR, 226, 730)
	if k >= 2 && k <= 16384 {
		trial(Direct, 235, 1140)
	}
	if k <= 8192 {
		trial(Indexed, 344+18*(k/4)+37*(k%4), 980)
		trial(LocalOps, 351+right, 1000)
		trial(LocalBytes, 351+right, 1000)
		if patch {
			trial(LocalPatch, 353+right, 1200)
		}
		if shared {
			trial(Shared, 440+12*((k+1)/2), 2800)
		}
	}
	if k >= 2 && k <= 4096 {
		trial(Near1, 499+11*(k-1), 1140)
	}
	if k >= 3 && k <= 2048 {
		trial(Near2, 683+11*(2*k-3), 1140)
	}
	return selected
}
