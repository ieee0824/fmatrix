package factorgrid

// left/right: nonzero inputs to structural binary expressions.
// result: nonzero sums. cancel: twice the cancellations inside
// the sweep, actual cancellations after the DP reads each cell.
// static: binary expressions, counted once across all examples.
type trainCell struct{ left, right, result, cancel, static, unseen int64 }

func (q *trainCell) add(v trainCell) {
	q.left += v.left
	q.right += v.right
	q.result += v.result
	q.cancel += v.cancel
	q.static += v.static
	q.unseen += v.unseen
}
func (q *trainCell) sub(v trainCell) {
	q.left -= v.left
	q.right -= v.right
	q.result -= v.result
	q.cancel -= v.cancel
	q.static -= v.static
	q.unseen -= v.unseen
}

// At a fixed right boundary, add to an inclusive rectangle of (l,t).
// Differences are suffixes in l and prefixes in t so that the DP
// can read complete rows in decreasing order of the left endpoint.
func (z *trainSweep) box(l0, l1, t0, t1 int, v trainCell) {
	t0 = max(t0, 1)
	t1 = min(t1, z.d-1)
	if l0 > l1 || t0 > t1 || l0 >= t1 {
		return
	}
	row := l1 * (z.d + 1)
	z.delta[row+t0].add(v)
	z.delta[row+t1+1].sub(v)
	if l0 > 0 {
		row = (l0 - 1) * (z.d + 1)
		z.delta[row+t0].sub(v)
		z.delta[row+t1+1].add(v)
	}
}

// Anchor at the last nonzero coefficient. For the entire right site
// k the representative covers l<=f. Walk only the gaps between runs
// equal to its numerical prefix, not individual grid coordinates.
func (z *trainSweep) last(k int, weight int64) {
	q := z.sites[k]
	if q.f < 0 {
		return
	}
	z.box(0, q.f, 1, q.lo-1, trainCell{static: weight})
	n := len(z.sites)
	for lane := range z.width {
		v := z.prefix[lane*n : (lane+1)*n]
		cut := z.sites[z.inside(v[k])].lo
		slot := z.bits.start(q.row, lane, min(q.f, cut-1))
		if z.exact && z.outlier {
			z.cross(v, k, q.f, weight)
		}
		earliest := v[k].first
		if z.runs {
			// Needed only to cover the unvisited tail of a cancellation.
			for v[earliest].prev >= 0 {
				earliest = v[v[earliest].prev].first
			}
		}
		for u := v[k].first; ; {
			// [a,b] is the preceding gap P_t != P_r.
			b := z.sites[u].lo - 1
			prev := v[u].prev
			a := 0
			if prev >= 0 {
				a = z.sites[prev].hi + 1
			}
			if a <= b {
				// Right nonzero. The left-only alias has t >= q.lo and
				// contributes neither a left transfer nor a result.
				z.box(0, q.f, a, b, trainCell{right: weight})
				z.box(a, min(b, q.f), 1, q.lo-1, trainCell{result: weight})
				z.box(a, min(b, q.f), q.lo, z.d-1, trainCell{left: -weight})
				if z.exact || z.runs {
					// On the inner suffix, twice the cancellations equal
					// L+R-C less the three-distinct case. The raw unary
					// contributions cancel in this expression.
					z.box(cut, q.f, a, b, trainCell{cancel: weight})
					z.box(max(cut, a), min(b, q.f), 1, z.d-1, trainCell{cancel: -weight})
				}
				outer := min(prev, z.outside(v[k]))
				if slot >= 0 {
					z.bits.gap(slot, a, b)
				} else if z.exact {
					// P_l=P_r and P_t!=P_r. A later l cannot precede t;
					// every earlier equal run contributes one rectangle.
					for j := outer; j >= 0; j = v[v[j].first].prev {
						z.box(z.sites[v[j].first].lo, min(z.sites[j].hi, q.f), a, b, trainCell{cancel: 2 * weight})
					}
				} else if z.runs && outer >= 0 {
					// One exact term per gap. The remaining possible L values
					// fit in one interval. If it is one run it is exact too.
					start := v[outer].first
					z.box(z.sites[start].lo, min(q.f, z.sites[outer].hi), a, b, trainCell{cancel: 2 * weight})
					if tail := v[start].prev; tail >= 0 {
						cost := trainCell{unseen: weight}
						if v[tail].first == earliest {
							cost = trainCell{cancel: 2 * weight}
						}
						z.box(z.sites[earliest].lo, min(q.f, z.sites[tail].hi), a, b, cost)
					}
				}
			}
			if prev < 0 {
				break
			}
			u = v[prev].first
		}
	}
}

func (z *trainSweep) rightAlias(i int, weight int64) {
	q := z.sites[i]
	// The first coefficient is on the right and the whole sum is
	// nonzero. Neither this transfer nor the result belongs to a gate.
	z.box(q.lo, q.hi, 1, q.hi, trainCell{right: -weight, result: -weight})
}

// Turn on a first-coefficient representative once. It remains live
// for all larger right endpoints. A whole run in a zero stretch of
// the example costs one step here, even if it spans many sites.
func (z *trainSweep) first(i int) {
	q := z.sites[i]
	z.box(q.lo, q.hi, 1, q.hi, trainCell{static: -1})
	n := len(z.sites)
	for lane := range z.width {
		v := z.prefix[lane*n : (lane+1)*n]
		price := trainCell{left: 1}
		if (z.runs || z.exact) && int32(i) >= z.inside(v[z.current[q.row]]) {
			price.cancel = 1
		}
		z.left(i, v, price)
		if v[i].value != v[z.current[q.row]].value {
			z.rightAlias(i, 1)
		}
	}
}

// Advance exactly one structural nonzero of one output row. Only
// live first-coefficient representatives matching one of the two
// changed prefix values can acquire or lose a right-only alias.
func (z *trainSweep) move(k, r int) {
	z.last(k-1, -1)
	z.last(k, 1)
	z.current[z.sites[k].row] = k
	n := len(z.sites)
	for lane := range z.width {
		v := z.prefix[lane*n : (lane+1)*n]
		if v[k-1].value == v[k].value {
			continue
		}
		if z.exact || z.runs {
			for i := z.inside(v[k-1]); i < z.inside(v[k]); i++ {
				if z.sites[i].g < r {
					z.left(int(i), v, trainCell{cancel: -1})
				}
			}
		}
		for j := int32(k - 1); j >= 0; j = v[j].prev {
			if z.sites[j].g < r {
				z.rightAlias(int(j), 1)
			}
		}
		for j := v[k].prev; j >= 0; j = v[j].prev {
			if z.sites[j].g < r {
				z.rightAlias(int(j), -1)
			}
		}
	}
}

func (z *trainSweep) advance(r int) {
	for j := z.step[r]; j > 0; j = z.sites[j-1].nextStep {
		z.move(j-1, r)
	}
	for j := z.enter[r]; j > 0; j = z.sites[j-1].nextEnter {
		z.first(j - 1)
	}
}
