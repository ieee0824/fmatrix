package blockquant

import (
	"fmatrix/lowbit"
	"math"
	"slices"
)

// Keep the sorted absolute values of each finished child in the
// corresponding subrange of one reusable strip. All zeros are omitted.
// The original row, still in its logical order, is used for the final
// direct residual sums to preserve their evaluation order.
func (p *problem) mergedTree(row, start, width, extra int) (*node, [8]int) {
	n := min(width, p.k-start)
	for width > p.minimum && n <= width/2 {
		width /= 2
	}
	var a, b *node
	var ac, bc, used [8]int
	if width > p.minimum && extra > 0 {
		a, ac = p.mergedTree(row, start, width/2, extra-1)
		b, bc = p.mergedTree(row, start+width/2, width/2, extra-1)
	}
	s := lowbit.Segment{Width: width}
	var loss float64
	for r := range min(8, p.m-row) {
		data := p.x[(row+r)*p.k+start:][:n]
		sorted := p.ordered[r*p.k+start:][:n]
		if a == nil {
			t := 0
			for _, v := range data {
				if v != 0 {
					sorted[t] = max(v, -v)
					t++
				}
			}
			sorted = sorted[:t]
			slices.Sort(sorted)
		} else {
			t := ac[r] + bc[r]
			left, right := sorted[:ac[r]], sorted[width/2:width/2+bc[r]]
			mergeSorted(p.work[:t], left, right)
			sorted = sorted[:t]
			copy(sorted, p.work[:t])
		}
		used[r] = len(sorted)
		if len(sorted) == 0 {
			continue
		}
		peak := max(sorted[len(sorted)-1]/7, math.SmallestNonzeroFloat32)
		best := cost(data, peak, Chord)
		s.Scale[r] = peak
		if best != 0 {
			candidate := chord(sorted, p.sums)
			if e := cost(data, candidate, Chord); e < best {
				s.Scale[r], best = candidate, e
			}
		}
		loss += best
	}
	if a == nil {
		return &node{first: 1, segment: s, err2: []float64{loss}}, used
	}
	return join(a, b, extra, s, loss), used
}

func mergeSorted(dst, a, b []float32) {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i] <= b[j] {
			dst[i+j] = a[i]
			i++
		} else {
			dst[i+j] = b[j]
			j++
		}
	}
	copy(dst[i+j:], a[i:])
	copy(dst[len(a)+j:], b[j:])
}
