package orbit

import (
	"errors"
	"math/big"
)

// ErrPairs reports a rejected quadratic row workspace in GreedyGroups.
var ErrPairs = errors.New("orbit: row pair limit exceeded")

// GreedyResult bounds the least Arithmetic price over row partitions
// for the given signed tree. Upper is attained by Labels after fitting
// each offset to its group. For one group Labels is nil.
type GreedyResult struct {
	Labels []int
	Groups int
	Lower  int
	Upper  int
}

// GreedyGroups uses the tree and signs of p with the supplied row-major
// matrix. It ignores the original groups and offsets. The group count
// is free. Neither p nor a is modified.
//
// The work is O(m*m*n) time and O(m*m) extra space for m rows and n
// columns. A zero maxPairs allows 1<<22 pairs. Return ErrPairs if m*m
// exceeds maxPairs or the two int32 tables cannot fit in an int byte
// count. A caller raising the limit must provide enough memory.
//
// Upper is at most 2.3371 times the best price for this signed tree.
// CompileGroups with Arithmetic and Exact may choose a different tree.
// Lower need not apply to that new tree. See docs/ORBIT_GREEDY.md.
func (p *Plan) GreedyGroups(a []int64, maxPairs int) (GreedyResult, error) {
	if p == nil || !valid(p.m, p.n) || len(a) != p.m*p.n || len(p.links) != p.n {
		return GreedyResult{}, ErrShape
	}
	if maxPairs == 0 {
		maxPairs = 1 << 22
	}
	m := p.m
	if m > min(maxPairs, int(^uint(0)>>1)/8)/m {
		return GreedyResult{}, ErrPairs
	}
	w := compiler{
		a: a, m: m, n: p.n, opt: Options{Objective: Arithmetic},
		keys: make([]uint64, m+1), tmp: make([]int, m+1), modeIDs: make([]int, m+1),
	}
	dist, fees, updates := w.greedyDistances(p.links)
	sites, lower := w.greedySites(dist, fees)
	labels, groups := greedyAssign(sites, m)

	// Keep the input tree and signs. In particular, using fit here
	// would optimize the signs again and invalidate the comparison.
	w.labels, w.g = labels, groups
	if !w.groupRows() {
		panic("orbit: invalid greedy partition")
	}
	upper := updates
	for _, e := range p.links {
		u, v, sign := greedyEdge(e)
		upper += 2 * w.loss(u, v, sign, nil)
	}
	return GreedyResult{
		Labels: labels, Groups: groups, Lower: updates + lower, Upper: upper,
	}, nil
}

func greedyEdge(e link) (u, v int, sign int64) {
	u, v, sign = int(e.parent), int(e.column)+1, 1
	if u < 0 {
		u, sign = -u, -1
	}
	return
}

// Stream the signed differences one column at a time. A nonzero
// constant still incurs a fee, but adds nothing to the distance table.
func (w *compiler) greedyDistances(links []link) (dist, fees []int32, updates int) {
	m := w.m
	dist = make([]int32, m*m)
	fees = make([]int32, m)
	x := make([]int64, m)
	for _, e := range links {
		u, v, sign := greedyEdge(e)
		if u != 0 {
			updates++
		}
		same := true
		for i := range x {
			base := i * w.n
			x[i] = w.at(base, v) - sign*w.at(base, u)
			if x[i] != 0 {
				fees[i]++
			}
			same = same && x[i] == x[0]
		}
		if same {
			continue
		}
		for i, a := range x {
			row := dist[i*m : i*m+i]
			for j, b := range x[:i] {
				if a != b {
					row[j]++
				}
			}
		}
	}
	for i := 0; i < m; i++ {
		for j := 0; j < i; j++ {
			dist[j*m+i] = dist[i*m+j]
		}
	}
	return
}

// For each site keep a sorted list of clients. Its active prefix
// excludes rows already assigned, even though they stay in order.
// The next client beyond the prefix is strictly more expensive than
// the current average. Zero is the free site and wins site ties.
type greedySite struct {
	dist, order []int32
	fee, label  int
	next, count int
	sum, cutoff int
}

func (w *compiler) greedySites(dist, fees []int32) ([]greedySite, int) {
	m := w.m
	orders := make([]int32, m*m)
	sites := make([]greedySite, m+1)
	sites[0] = greedySite{dist: fees, order: make([]int32, m)}
	for j, f := range fees {
		sites[j+1] = greedySite{
			dist: dist[j*m : (j+1)*m], order: orders[j*m : (j+1)*m], fee: int(f),
		}
	}
	// Group numerators with a common denominator for the lower bound.
	radii := make([]int64, m+1)
	ids := w.modeIDs[:m]
	for j := range sites {
		s := &sites[j]
		for i, d := range s.dist {
			ids[i], w.keys[i] = i, uint64(d)
		}
		w.sort(ids)
		for h, i := range ids {
			s.order[h] = int32(i)
		}
		if s.fee == 0 {
			continue
		}
		// Twice the opening fee is used ONLY for the lower bound.
		num, den := 2*s.fee, 0
		for _, id := range s.order {
			d := int(s.dist[id])
			if den*d > num {
				break
			}
			num += d
			den++
		}
		radii[den] += int64(num)
	}
	return sites, greedyEvenBound(radii)
}

// Round sum_k numer[k]/k up to an even integer. Each incremental
// factor is word sized. The product of all denominators fits in at
// most m words. Exact arithmetic avoids an extra unit on ties.
func greedyEvenBound(numer []int64) int {
	var a, b, term, factor big.Int
	b.SetInt64(1)
	for k, x := range numer {
		if x == 0 {
			continue
		}
		term.Mul(&b, factor.SetInt64(x))
		factor.SetInt64(int64(k))
		a.Mul(&a, &factor)
		a.Add(&a, &term)
		b.Mul(&b, &factor)
	}
	b.Lsh(&b, 1)
	a.QuoRem(&a, &b, &term)
	if term.Sign() != 0 {
		a.Add(&a, factor.SetInt64(1))
	}
	return 2 * int(a.Int64())
}

// Removing a prefix member cannot lower the average. advance never
// needs to go back. After a site is opened its old prefix is empty
// and the same loop takes all the nearest remaining clients for free
// opening cost. Labels are one-based while assigning.
func (s *greedySite) advance(labels []int) {
	for s.next < len(s.order) {
		i := s.order[s.next]
		if labels[i] == 0 {
			d := int(s.dist[i])
			if s.count*d > s.sum+s.fee {
				break
			}
			s.count++
			s.sum += d
		}
		s.next++
	}
	s.cutoff = (s.sum + s.fee) / s.count
}

// The average numerator is at most (m+1)n, and its denominator
// at most m. The matrix element limit makes int64 sufficient.
func (s *greedySite) cheaper(t *greedySite) bool {
	return int64(s.sum+s.fee)*int64(t.count) < int64(t.sum+t.fee)*int64(s.count)
}

func greedyAssign(sites []greedySite, m int) ([]int, int) {
	labels := make([]int, m)
	taken := make([]int, 0, m)
	groups := 0
	for left := m; left > 0; left -= len(taken) {
		best := &sites[0]
		for j := range sites {
			s := &sites[j]
			s.advance(labels)
			if s.cheaper(best) {
				best = s
			}
		}
		if best.label == 0 {
			groups++
			best.label = groups
		}
		taken = taken[:0]
		for i, d := range best.dist {
			if labels[i] == 0 && int(d) <= best.cutoff {
				labels[i] = best.label
				taken = append(taken, i)
			}
		}
		// Test membership with the frozen cutoff. Recomputing it
		// between deletions could remove a client not yet included.
		for j := range sites {
			s := &sites[j]
			for _, i := range taken {
				if d := int(s.dist[i]); d <= s.cutoff {
					s.sum -= d
					s.count--
				}
			}
		}
		best.fee = 0
	}
	if groups == 1 {
		return nil, groups
	}
	for i := range labels {
		labels[i]--
	}
	return labels, groups
}
