package lowbit

import "errors"

// ErrPairs indicates that a row-pair search was requested for digits
// other than four bits wide.
var ErrPairs = errors.New("lowbit: row pairing needs four-bit digits")

type permutation [8]uint8

func original() permutation { return permutation{0, 1, 2, 3, 4, 5, 6, 7} }

// RowOrder maps the eight physical rows of a complete strip to the
// corresponding original rows. The product is returned in original order.
func (p *IndexedLeft) RowOrder() [8]uint8 {
	if p.order == nil {
		return original()
	}
	return [8]uint8(p.order)
}

// Pair j uses positions j and j+4. Pick the lowest unused position,
// its partner and the orientation. Permuting the four pairs cannot
// change their pooled histogram, so there are 8!/4! = 1680 leaves.
func eachOrder(f func(permutation)) {
	var visit func(int, uint8)
	var order permutation
	visit = func(depth int, used uint8) {
		if depth == 4 {
			f(order)
			return
		}
		first := uint8(0)
		for used&(1<<first) != 0 {
			first++
		}
		for j := first + 1; j < 8; j++ {
			if used&(1<<j) != 0 {
				continue
			}
			next := used | 1<<first | 1<<j
			order[depth], order[depth+4] = first, j
			visit(depth+1, next)
			order[depth], order[depth+4] = j, first
			visit(depth+1, next)
		}
	}
	visit(0, 0)
}

type histograms [28][256]uint32

func pairID(i, j int) int { return i*(15-i)/2 + j - i - 1 }

// Normalize both digits to 0..15. Only the upper digit has to be
// converted from two's complement to offset binary.
func normalized(x []int8, t int) [8]uint8 {
	var d [8]uint8
	for i := range 4 {
		v := uint8(x[i*16+t])
		d[i], d[i+4] = (v>>4)^8, v&15
	}
	return d
}

func (l *Left) pairs(h *histograms) (fixed byteCounts) {
	size := l.m / 8 * l.pitch * 4
	for _, v := range l.data[size:] {
		fixed[uint8(v)]++
	}
	fixed[0] += l.m / 8 * 4 * (l.pitch - l.k)
	for start := 0; start < size; start += 64 {
		width := min(16, l.k-start/4%l.pitch)
		part := l.data[start : start+64]
		for t := range width {
			d := normalized(part, t)
			pair := 0
			for i := range 7 {
				for j := i + 1; j < 8; j++ {
					h[pair][d[i]<<4|d[j]]++
					pair++
				}
			}
		}
	}
	return
}

func (h *histograms) add(c *byteCounts, order permutation) {
	for g := range 4 {
		a, b := int(order[g]), int(order[g+4])
		if a < b {
			for i, n := range &h[pairID(a, b)] {
				c[i^128] += int(n)
			}
		} else {
			for i, n := range &h[pairID(b, a)] {
				c[((i>>4)|(i&15)<<4)^128] += int(n)
			}
		}
	}
}

// IndexRows exhausts every common order of the eight rows inside complete
// strips, charging eight bytes for a nontrivial order. The last partial
// strip is fixed. Width and dictionary selection are the same as Index(0).
// The optimum concerns resident bytes, not preparation or product time.
func (l *Left) IndexRows() (*IndexedLeft, error) {
	if l.m == 0 {
		return nil, ErrShape
	}
	if l.width != 4 {
		return nil, ErrPairs
	}
	if l.m < 8 {
		return l.Index(0)
	}
	var h histograms
	fixed := l.pairs(&h)
	var best indexPlan
	var symbols [256]int8
	var winning permutation
	minimum := int64(len(l.data)) + 1
	eachOrder(func(order permutation) {
		counts := fixed
		h.add(&counts, order)
		var buf [256]int8
		sorted := counts.ordered(buf[:0])
		plan := counts.choose(len(l.data), sorted, 0)
		size := plan.bytes(len(l.data))
		if order != original() {
			size += 8
		}
		if size < minimum || (size == minimum && order == original()) {
			minimum = size
			best = plan
			copy(symbols[:], sorted)
			winning = order
		}
	})
	if winning == original() {
		return l.buildIndex(best, symbols[:], nil), nil
	}
	return l.buildIndex(best, symbols[:], winning[:]), nil
}

// Remap the packed input a block at a time. This avoids allocating a
// second full matrix in the new order. All padding stays zero.
func (l *Left) permutePacked(order []uint8, consume func(int, []int8)) {
	full := l.m / 8 * l.pitch * 4
	var scratch [128]int8
	for offset := 0; offset < len(l.data); {
		out := scratch[:min(len(l.data)-offset, len(scratch))]
		clear(out)
		for i := 0; i < len(out); i += 64 {
			start := offset + i
			if start >= full {
				copy(out[i:i+64], l.data[start:start+64])
				continue
			}
			width := min(16, l.k-start/4%l.pitch)
			part := l.data[start : start+64]
			for t := range width {
				d := normalized(part, t)
				for j := range 4 {
					out[i+16*j+t] = int8((d[order[j]]^8)<<4 | d[order[j+4]])
				}
			}
		}
		consume(offset, out)
		offset += len(out)
	}
}

// Every column in a complete strip can be permuted in place with
// eight temporary scalars.
func (p *IndexedLeft) restore(c []int32, n int) {
	restoreOrder(c, p.order, n)
}

func restoreOrder[T int32 | float32](c []T, order []uint8, n int) {
	if order == nil {
		return
	}
	for i := 0; i+8 <= len(c)/n; i += 8 {
		for j := range n {
			var work [8]T
			for r, orig := range order {
				work[orig] = c[(i+r)*n+j]
			}
			for r, x := range work {
				c[(i+r)*n+j] = x
			}
		}
	}
}
