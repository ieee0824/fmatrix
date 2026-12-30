package factorgrid

import "slices"

// budgetSmall finds a minimum-split hierarchy of exactly active leaves
// with reverse cover at most w. The caller has already clipped the degree
// to active and the local table limit, and excluded the free binary case.
// The supported regimes are degree 3 or w <= 4. See MERGE_SMALL_COVER.md.
func budgetSmall(active, degree, w int) (MergeHierarchy, bool) {
	if active < 2 || active > linearMax || degree < 2 || degree > active ||
		uint64(degree)*uint64(degree) > uint64(linearMax) ||
		w < 1 || w > 4 && degree != 3 ||
		w < degreeCoverRatio(active, degree) || w >= degreeCoverRatio(active, 2) {
		return nil, false
	}

	var take func(int, int) int
	if w <= 4 {
		mix := smallCoverLayout(active, degree, w)
		take = mix.take
	} else {
		take = smallCoverTernary(active, w)
	}

	// Each (a,b) bounds the proper suffix and prefix covers. Above
	// the diagonal use free binary joins. On or below it the selected
	// number of middle children determines the whole group. Keep just
	// the first active leaves, contracting any unary groups on the way.
	h := make(MergeHierarchy, 0, 2*active-1)
	left := active
	var visit func(int, int)
	visit = func(a, b int) {
		if a == 0 || b == 0 || left == 1 {
			h = append(h, 0)
			left--
			return
		}
		if a+b > w+1 {
			k := (w - b + a) / 2
			visit(k, b)
			if left > 0 {
				visit(a, w-k)
				h = append(h, 2)
			}
			return
		}
		t := take(a, b)
		count := 1
		visit(a-1, b)
		for count <= t && left > 0 {
			visit(a-1, b-1)
			count++
		}
		if left > 0 {
			visit(a, b-1)
			count++
		}
		if count > 1 {
			h = append(h, count)
		}
	}
	visit(w, w)
	return h, true
}

// A batch of groups with the same gain from a middle child. Distributing
// extra middle children as evenly as possible minimizes total excess.
// Charging the larger shares first fixes a deterministic witness.
type smallCoverBatch struct {
	count, extra int
}

func (q *smallCoverBatch) take() int {
	v := (q.extra + q.count - 1) / q.count
	q.count--
	q.extra -= v
	return v
}

func (q smallCoverBatch) expense() uint64 {
	if q.count == 0 {
		return 0
	}
	t, r := uint64(q.extra/q.count), uint64(q.extra%q.count)
	// g(t)=t(t+1)(t+5)/6. Each of the r larger shares pays the
	// additional g(t+1)-g(t). All products fit at degree <= 2^14.
	return uint64(q.count)*t*(t+1)*(t+5)/6 + r*(t+1)*(t+4)/2
}

type smallCoverMix struct {
	unit, pair, triple smallCoverBatch
}

func (v *smallCoverMix) take(a, b int) int {
	switch {
	case a == 1 || b == 1:
		return v.unit.take()
	case a == 2 && b == 2:
		return v.pair.take()
	default:
		return v.triple.take()
	}
}

// The only gains for w <= 4 are 1, 2 and 3. Adding a child worth
// two leaves creates one more unit group. A child worth three creates
// two. At fixed counts q,r of triples and pairs the unit demand is
// forced. Its minimum expense is convex in r and supermodular in q,r,
// so the smallest minimizing r never increases as q grows.
func smallCoverLayout(d, degree, w int) smallCoverMix {
	base := [...]struct{ unit, pair, triple int }{
		{}, {1, 0, 0}, {4, 0, 0}, {10, 1, 0}, {22, 2, 2},
	}[w]
	limit := degree - 2
	need := d - (1<<(w+1) - 2)
	const inf = ^uint64(0)
	price := func(q, r int) (smallCoverMix, uint64) {
		v := smallCoverMix{
			unit:   smallCoverBatch{base.unit + 2*q + r, max(0, need-3*q-2*r)},
			pair:   smallCoverBatch{base.pair, r},
			triple: smallCoverBatch{base.triple, q},
		}
		if v.unit.extra > v.unit.count*limit {
			return v, inf
		}
		return v, v.unit.expense() + v.pair.expense() + v.triple.expense()
	}

	var best smallCoverMix
	bestCost := inf
	r := base.pair * limit
	for q := 0; q <= base.triple*limit; q++ {
		v, cost := price(q, r)
		if cost == inf {
			continue
		}
		for r > 0 {
			u, lower := price(q, r-1)
			if lower > cost {
				break
			}
			r--
			v, cost = u, lower
		}
		if cost < bestCost {
			best, bestCost = v, cost
		}
	}
	return best
}

// In the ternary case every added middle child costs two. Its free
// binary descendants yield binomial(a+b-2,a-1) leaves. Every optional
// child it unlocks has strictly smaller gain, so a largest-gains prefix
// is realizable. Aggregate equal types without expanding the full tree.
func smallCoverTernary(d, w int) func(int, int) int {
	type item struct{ gain, count int }
	side := w + 2
	gain := make([]int, side*side)
	count := make([]int, side*side)
	items := make([]item, 0, w*(w+1)/2)
	// 2^(w+1)-2 < d <= linearMax. All gains and three capped
	// occurrence counts fit in int even on a 32-bit host.
	for a := 1; a <= w; a++ {
		for b := 1; a+b <= w+1; b++ {
			i := a*side + b
			gain[i] = max(1, gain[i-side]+gain[i-1])
		}
	}
	for n := w + 1; n >= 2; n-- {
		for a := 1; a < n; a++ {
			i := a*side + n - a
			count[i] = 1
			if n < w+1 {
				count[i] = min(d, count[i+side]+count[i+1]+count[i+side+1])
			}
			items = append(items, item{gain[i], count[i]})
		}
	}
	slices.SortFunc(items, func(x, y item) int { return y.gain - x.gain })
	need := d - (1<<(w+1) - 2)
	cut, ties := 0, 0
	for _, x := range items {
		if cut != x.gain {
			cut, ties = x.gain, 0
		}
		n := 1 + (need-1)/cut
		if n <= x.count {
			ties += n
			break
		}
		ties += x.count
		need -= x.count * cut // strictly smaller than need
	}
	return func(a, b int) int {
		x := gain[a*side+b]
		if x > cut {
			return 1
		}
		if x == cut && ties > 0 {
			ties--
			return 1
		}
		return 0
	}
}
