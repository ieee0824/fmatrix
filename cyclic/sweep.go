package cyclic

import "slices"

// Sum the weighted prefix queries
//
//	Q(n) = sum_{0 <= i < n} Y[(a*i + b) mod m]
//	Y[s] = c + sum_{cut t > s} w[t].
//
// The query weights must sum to zero. A dummy Q(0) enforces this
// without changing the requested value. Thus any term independent
// of n cancels at every descent.
func sweep(v, tmp []RunEvent, m, a, b uint32, c int64) int64 {
	v, tmp = initialOrder(v, tmp, m)
	var weight, total int64
	cuts := 0
	for _, e := range v {
		if e.cut() {
			weight += e.weight
			cuts++
		}
	}
	for a != 0 && cuts != 0 {
		if a > m-a {
			// Reflect s -> m-1-s. The prefix [0,t) becomes the complement
			// of [0,m-t). Even and odd keys both map to 2*m-key.
			slices.Reverse(v)
			for i := range v {
				v[i].key = 2*m - v[i].key
				if v[i].cut() {
					v[i].weight = -v[i].weight
				}
			}
			a, b = m-a, m-1-b
			c, weight = c+weight, -weight
		}

		// At a query s=q*a+z the cuts t=f*a+r contribute min(f,q)
		// plus [f<q and r>z]. The first sum is a prefix of f*w and a
		// suffix of q*w; the second is counted by the following merge.
		var pre, nextWeight int64
		n := 0
		cuts = 0
		for _, e := range v {
			q := e.key / (2 * a)
			e.key -= q * (2 * a)
			if e.cut() {
				pre += int64(q) * e.weight
				weight -= e.weight
				if e.key == 0 {
					continue
				}
				nextWeight += e.weight
				cuts++
			} else {
				total += e.weight * (c*int64(e.n) + pre + int64(q)*weight)
				e.n, _ = divmod(uint64(a)*uint64(e.n)+uint64(b), m)
			}
			v[n] = e
			n++
		}
		v, tmp = v[:n], tmp[:n]
		if cuts != 0 {
			var crossings int64
			v, tmp, crossings = orderEvents(v, tmp)
			total += crossings
		}
		m, a, b, c, weight = a, negative(m%a, a), b%a, pre, nextWeight
	}
	if cuts != 0 {
		for _, e := range v {
			if e.cut() && e.key > 2*b {
				c += e.weight
			}
		}
	}
	for _, e := range v {
		if !e.cut() {
			total += int64(e.n) * c * e.weight
		}
	}
	return total
}

func batchRuns(x, y *runSignal, u, v []Run, z runAxes, work []RunEvent) int64 {
	if z.d == 1 {
		return x.total * y.total * int64(z.h)
	}
	cx, cy := floorLevel(x, u, z.d), floorLevel(y, v, z.d)
	base := cx * y.total
	n := 0
	for i, e := range v {
		t := uint32(e.End)
		if t >= z.d {
			t %= z.d
		}
		if t != 0 {
			work[n] = RunEvent{key: 2 * t, weight: jump(y, v, i)}
			n++
		}
	}
	if n == 0 {
		return cy * x.total * int64(z.h)
	}
	first := n
	var weights int64
	for i, e := range u {
		t := uint32(e.End)
		if t >= z.d {
			t %= z.d
		}
		if t == 0 {
			continue
		}
		w := jump(x, u, i)
		_, s := divmod(uint64(z.a)*uint64(t)+uint64(z.b), z.d)
		work[n] = RunEvent{2*s + 1, t, w}
		n++
		weights += w
	}
	if n == first {
		return base * int64(z.h)
	}
	if weights != 0 {
		work[n] = RunEvent{key: 2*z.b + 1, weight: -weights}
		n++
	}
	return (base + sweep(work[:n], work[n:2*n], z.d, z.a, z.b, cy)) * int64(z.h)
}

// WorkLen returns the number of RunEvent records sufficient for either
// batched operation. A constant family on either side needs none.
func (p RunPlan) WorkLen() int {
	if p.a == nil || p.a.maxCuts == 0 || p.b.maxCuts == 0 {
		return 0
	}
	return 2 * (p.a.maxCuts + p.b.maxCuts + 1)
}

func (p RunPlan) sweepRow(dst []int64, i int, work []RunEvent) {
	x := &p.a.items[i]
	u := p.a.cuts[x.lo:x.hi]
	for j := range p.b.items {
		y := &p.b.items[j]
		dst[j] = batchRuns(x, y, u, p.b.cuts[y.lo:y.hi], axes(x, y, p.a.k), work)
	}
}

// MulSweep overwrites the row-major product. Supply at least WorkLen
// records. With u and v stored boundaries and a common period divisor d,
// the batched prefix calculation takes O((1+u+v)*(1+log d)) word
// operations per output, in addition to the period gcd.
func (p RunPlan) MulSweep(dst []int64, work []RunEvent) error {
	m, _, n := p.Dims()
	if n == 0 || len(dst)/n != m || len(dst)%n != 0 || len(work) < p.WorkLen() {
		return ErrShape
	}
	for i := range m {
		p.sweepRow(dst[i*n:(i+1)*n], i, work)
	}
	return nil
}

// VisitSweep uses the same workspace as MulSweep and the same callback
// contract as Visit. The work array may be reused after each call.
func (p RunPlan) VisitSweep(row []int64, work []RunEvent, emit func(int, []int64) error) error {
	m, _, n := p.Dims()
	if n == 0 || len(row) < n || len(work) < p.WorkLen() || emit == nil {
		return ErrShape
	}
	row = row[:n:n]
	for i := range m {
		p.sweepRow(row, i, work)
		if err := emit(i, row); err != nil {
			return err
		}
	}
	return nil
}
