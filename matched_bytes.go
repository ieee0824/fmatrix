package fmatrix

import "math/bits"

// PackMatchedBytes pairs coordinates whose nonzero positions overlap on
// both sides. It accepts the same inputs as PackPairedBytes. The payload
// works on an unmodified pair8 target with depth WireDepth(). Unpack also
// uses the private order table on the host to restore the original order.
func PackMatchedBytes(a, b []float32, m, k, n int, share bool) (*PairedBytes, bool) {
	return packPaired(a, b, m, k, n, share, true)
}

// WireDepth is the request depth. Coordinates that are entirely +0 in both
// operands can be omitted. Keep at least one for the device's positive K.
func (p *PairedBytes) WireDepth() int {
	if p.order != nil {
		return len(p.order)
	}
	return p.k
}

// OrderBytes is the host-only inverse mapping cost in bytes, excluding
// allocator overhead and temporary memory for finding the order.
func (p *PairedBytes) OrderBytes() int { return 2 * len(p.order) }

func (p *PairedBytes) original(l int) int {
	if p.order == nil {
		return l
	}
	return int(p.order[l])
}

type occupancy struct {
	left, right []uint64
	rows, cols  int // 64-bit words per coordinate
	shared      int // number of 32-row stripes
}

func buildOccupancy(a, b []float32, m, k, n, shared int) occupancy {
	rows, cols := (m+63)/64, (n+63)/64
	// The final coordinate is a zero sentinel for an odd depth.
	w := occupancy{make([]uint64, (k+1)*rows), make([]uint64, (k+1)*cols), rows, cols, shared}
	for i := range m {
		for l, x := range a[i*k : (i+1)*k] {
			if x != 0 {
				w.left[l*rows+i/64] |= 1 << uint(i%64)
			}
		}
	}
	for l := range k {
		for j, x := range b[l*n : (l+1)*n] {
			if x != 0 {
				w.right[l*cols+j/64] |= 1 << uint(j%64)
			}
		}
	}
	return w
}

// A cost pair is bounded by 8192^2 updates and 16384 nonempty positions.
// Only two costs are added at once. Full-product totals use uint64.
type pairCost struct{ updates, stored int }

func (v pairCost) plus(u pairCost) pairCost {
	return pairCost{v.updates + u.updates, v.stored + u.stored}
}

func (w occupancy) cost(i, j int) pairCost {
	h, c, prefix, saved := 0, 0, 0, 0
	for q := range w.rows {
		z := w.left[i*w.rows+q] | w.left[j*w.rows+q]
		h += bits.OnesCount64(z)
		if 2*q < w.shared {
			// An earlier shared stripe contributes a mirrored tile.
			u := bits.OnesCount32(uint32(z))
			saved += prefix * u
			prefix += u
			if 2*q+1 < w.shared {
				v := bits.OnesCount32(uint32(z >> 32))
				saved += prefix * v
				prefix += v
			}
		}
	}
	for q := range w.cols {
		c += bits.OnesCount64(w.right[i*w.cols+q] | w.right[j*w.cols+q])
	}
	return pairCost{h*c - saved, h + c - prefix}
}

type coordinatePair struct {
	x, y  int
	score pairCost
}

func (w occupancy) pair(x, y int) coordinatePair {
	return coordinatePair{x, y, w.cost(x, y)}
}

// Bound search by two passes and a window of 32 pairs, with no quadratic
// cost table. Accept only non-increasing stored values AND update counts.
// Choose the biggest reduction in updates, breaking ties by storage.
// The odd sentinel stays in the high byte of the last pair.
func matchedOrder(a, b []float32, m, k, n, shared int) []uint16 {
	w := buildOccupancy(a, b, m, k, n, shared)
	pairs := make([]coordinatePair, (k+1)/2)
	for i := range pairs {
		pairs[i] = w.pair(2*i, 2*i+1)
	}
	for pass := 0; pass < 2; pass++ {
		changes := 0
		for i := range pairs {
			p := pairs[i]
			best, index := pairCost{}, -1
			var first, second coordinatePair
			for j := i + 1; j < min(i+32, len(pairs)); j++ {
				q := pairs[j]
				prev := p.score.plus(q.score)
				for flip := 0; flip < 2; flip++ {
					x, y := q.x, q.y
					if flip == 1 {
						if y == k {
							continue
						}
						x, y = y, x
					}
					s, t := w.pair(p.x, x), w.pair(p.y, y)
					next := s.score.plus(t.score)
					gain := pairCost{prev.updates - next.updates, prev.stored - next.stored}
					if gain.updates < 0 || gain.stored < 0 {
						continue
					}
					if gain.updates > best.updates || gain.updates == best.updates && gain.stored > best.stored {
						first, second, best, index = s, t, gain, j
					}
				}
			}
			if index >= 0 {
				pairs[i], pairs[index] = first, second
				changes++
			}
		}
		if changes == 0 {
			break
		}
	}
	size := 0
	for _, p := range pairs {
		if p.score.stored != 0 {
			size += 2
			if p.y == k {
				size--
			}
		}
	}
	order := make([]uint16, 0, max(1, size))
	identity := true
	for _, p := range pairs {
		if p.score.stored == 0 {
			continue
		}
		identity = identity && p.x == len(order) && p.y == len(order)+1
		order = append(order, uint16(p.x))
		if p.y < k {
			order = append(order, uint16(p.y))
		}
	}
	if len(order) == 0 {
		order = append(order, 0)
	}
	if identity && len(order) == k {
		return nil
	}
	return order
}

// ByteWork counts updates to the integer output for three different
// methods. Dense and CSR use one term per update. Paired may update two
// terms and accounts for the mirrored portion of the output.
type ByteWork struct {
	Dense, CSR, Paired uint64
}

// EstimateByteWork counts updates from supports without constructing the
// product. The Paired count uses the initial order. PackMatchedBytes can
// decrease it further. All calculations use the unquantized inputs.
func EstimateByteWork(a, b []float32, m, k, n int, share bool) (ByteWork, bool) {
	if !unsignedPair(a, b, m, k, n) {
		return ByteWork{}, false
	}
	s := 0
	if share {
		s = matchingPrefix(a, b, m, k, n)
	}
	w := buildOccupancy(a, b, m, k, n, s)
	raw := w
	raw.shared = 0
	budget := ByteWork{Dense: uint64(m) * uint64(k) * uint64(n)}
	for l := range k {
		// The extra coordinate k is always zero.
		budget.CSR += uint64(raw.cost(l, k).updates)
		if l%2 == 0 {
			budget.Paired += uint64(w.cost(l, l+1).updates)
		}
	}
	return budget, true
}
