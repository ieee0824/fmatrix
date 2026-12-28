package tritbudget

import (
	"errors"
	"math"
	"math/bits"
)

// ErrSecantRange means Secant's representation is too narrow. It makes no
// assertion about feasibility. Choose handles larger menus and has different
// range checks.
var ErrSecantRange = errors.New("tritbudget: secant needs <=32 options per tile and int64 sums of maxima")

// Secant runs a low-memory depth-first search. maxNodes limits the number
// of live branching nodes priced after root reductions. Zero returns the
// root solution and certificate. Use math.MaxInt for a practically unlimited
// search. A cutoff still returns a feasible plan and a valid lower bound.
// Check Exact before claiming optimality. See SecantFunc for input limits.
func Secant(tiles [][]Option, budget int64, maxNodes int) (Plan, error) {
	return SecantFunc(len(tiles),
		func(i int) int { return len(tiles[i]) },
		func(i, j int) Option { return tiles[i][j] }, budget, maxNodes)
}

// SecantFunc reads the candidates directly from the caller's own menus.
// Both callbacks must return stable results throughout the call. count(i)
// is in 1..32 and get(i,j) uses zero-based original indices. Costs and
// sizes must be nonnegative, and both sums of per-tile maxima must fit
// int64. The solver neither copies the menus nor retains the callbacks.
//
// Its main storage, including the result, is 17 bytes/tile on 32-bit Go
// and 25 on 64-bit Go, independent of budget and maxNodes. Time can be
// exponential. The node limit does not count the initial reductions or
// individual slope evaluations at a node.
func SecantFunc(n int, count func(int) int, get func(int, int) Option, budget int64, maxNodes int) (Plan, error) {
	if n < 0 || budget < 0 || maxNodes < 0 || count == nil || get == nil {
		return Plan{}, ErrInvalid
	}
	if n > math.MaxInt/25 {
		return Plan{}, ErrSecantRange
	}
	s := secant{
		get: get, budget: uint64(budget),
		order:  make([]int, n),
		live:   make([]uint32, n),
		todo:   make([]uint32, n),
		pick:   make([]uint8, n),
		answer: make([]int, n),
		best:   point{cost: infinity},
	}
	var total point
	for i := range n {
		r := count(i)
		if r < 0 {
			return Plan{}, ErrInvalid
		}
		if r == 0 {
			return Plan{}, ErrInfeasible
		}
		if r > 32 {
			return Plan{}, ErrSecantRange
		}
		s.order[i] = i
		var high point
		for j := range r {
			x := get(i, j)
			if x.Bytes < 0 || x.Cost < 0 {
				return Plan{}, ErrInvalid
			}
			p := point{uint64(x.Bytes), uint64(x.Cost)}
			high.size = max(high.size, p.size)
			high.cost = max(high.cost, p.cost)
			s.insert(i, j, p)
		}
		total.size += high.size
		total.cost += high.cost
		if total.size >= infinity || total.cost >= infinity {
			return Plan{}, ErrSecantRange
		}
	}
	exact := s.search(maxNodes)
	if s.best.cost == infinity {
		return Plan{}, ErrInfeasible
	}
	if exact {
		s.bound = s.best.cost
	}
	return Plan{Choice: s.answer, Bytes: int64(s.best.size), Cost: int64(s.best.cost), LowerBound: int64(s.bound), Exact: exact}, nil
}

type secant struct {
	get           func(int, int) Option
	budget, bound uint64
	order         []int
	live, todo    []uint32
	pick          []uint8
	answer        []int
	best          point
}

func (s *secant) at(i, j int) point {
	a := s.get(s.order[i], j)
	return point{uint64(a.Bytes), uint64(a.Cost)}
}

// Maintain the entire Pareto frontier, including options above the hull.
func (s *secant) insert(i, j int, p point) {
	for q := s.live[i]; q != 0; q &= q - 1 {
		k := bits.TrailingZeros32(q)
		a := s.at(i, k)
		if a.size <= p.size && a.cost <= p.cost {
			return
		}
		if p.size <= a.size && p.cost <= a.cost {
			s.live[i] &^= 1 << k
		}
	}
	s.live[i] |= 1 << j
}

func (s *secant) save(p point) {
	if p.better(s.best) {
		s.best = p
		for i, v := range s.pick {
			s.answer[s.order[i]] = int(v)
		}
	}
}

// Exact sums of two products of nonnegative int64 values.
type wide struct{ hi, lo uint64 }

func (a wide) less(b wide) bool { return a.hi < b.hi || a.hi == b.hi && a.lo < b.lo }
func (a wide) minus(b wide) wide {
	lo, borrow := bits.Sub64(a.lo, b.lo, 0)
	hi, _ := bits.Sub64(a.hi, b.hi, borrow)
	return wide{hi, lo}
}

type rate struct{ g, w uint64 }

func (r rate) value(p point) wide {
	h, l := bits.Mul64(r.g, p.size)
	u, v := bits.Mul64(r.w, p.cost)
	lo, carry := bits.Add64(l, v, 0)
	return wide{h + u + carry, lo}
}

type chord struct {
	rate
	pivot   int
	surplus wide
}

// Both endpoints of a supporting line are needed when there is a tie.
func (s *secant) endpoints(i int, r rate) (int, int) {
	q := s.live[i]
	a := bits.TrailingZeros32(q)
	b := a
	v := s.at(i, a)
	low, high, z := v.size, v.size, r.value(v)
	for q &= q - 1; q != 0; q &= q - 1 {
		j := bits.TrailingZeros32(q)
		v = s.at(i, j)
		if u := r.value(v); u.less(z) {
			a, b, low, high, z = j, j, v.size, v.size, u
		} else if u == z {
			if v.size < low {
				a, low = j, v.size
			}
			if v.size > high {
				b, high = j, v.size
			}
		}
	}
	return a, b
}

func gcd64(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Largest nonnegative x <= v congruent to base modulo d>0.
func alignedBelow(v, base, d uint64) (uint64, bool) {
	k := base % d
	if k > v {
		return 0, false
	}
	return v - (v-k)%d, true
}

// Price a suffix without storing a list of upgrades. Intersect the lines
// for the two bracketing optima and solve independent per-tile minima at
// that price. Each non-final round removes at least one hull vertex.
func (s *secant) relax(i int, paid point) (chord, bool) {
	small, fast := paid, paid
	var db, dc uint64
	for t := i; t < len(s.live); t++ {
		// Size-only and cost-only minima are unique after Pareto filtering.
		j, _ := s.endpoints(t, rate{1, 0})
		k, _ := s.endpoints(t, rate{0, 1})
		a, b := s.at(t, j), s.at(t, k)
		small.size += a.size
		small.cost += a.cost
		fast.size += b.size
		fast.cost += b.cost
		s.pick[t] = uint8(k)
		if db != 1 || dc != 1 {
			for q := s.live[t]; q != 0; q &= q - 1 {
				v := s.at(t, bits.TrailingZeros32(q))
				db = gcd64(db, v.size-a.size)
				dc = gcd64(dc, a.cost-v.cost)
			}
		}
	}
	if small.size > s.budget {
		return chord{}, false
	}
	if fast.size <= s.budget {
		s.save(fast)
		return chord{}, false
	}
	// A genuine tradeoff remains, so both lattice spacings are positive.
	cap, _ := alignedBelow(s.budget, small.size, db)
	var r rate
	var lo point
	for {
		r = rate{small.cost - fast.cost, fast.size - small.size}
		lo = paid
		hi := paid
		for t := i; t < len(s.live); t++ {
			j, k := s.endpoints(t, r)
			a, b := s.at(t, j), s.at(t, k)
			lo.size += a.size
			lo.cost += a.cost
			hi.size += b.size
			hi.cost += b.cost
			s.pick[t] = uint8(j)
		}
		if lo.size > cap {
			fast = lo
		} else if hi.size < cap {
			small = hi
		} else {
			break
		}
	}
	if i == 0 {
		// The fractional discount is <= lo.cost-hi.cost. Round down
		// again to a multiple of the common price step.
		discount := scaled(cap-lo.size, r.g, r.w, false)
		lower := lo.cost - discount/dc*dc
		s.bound = max(s.bound, min(lower, s.best.cost))
	}
	pivot := s.complete(i, lo, r, cap)
	if pivot < 0 {
		return chord{}, false
	}
	z := r.value(lo)
	// Strict improvement: cheaper at any allowed size, or same cost
	// and fewer bytes. Both coordinates obey their own suffix lattice.
	var limit wide
	if s.best.cost > 0 {
		if c, ok := alignedBelow(s.best.cost-1, small.cost, dc); ok {
			limit = r.value(point{cap, c})
		}
	}
	if s.best.size > 0 && s.best.cost%dc == small.cost%dc {
		if b, ok := alignedBelow(min(cap, s.best.size-1), small.size, db); ok {
			if v := r.value(point{b, s.best.cost}); limit.less(v) {
				limit = v
			}
		}
	}
	if limit.less(z) {
		return chord{}, false
	}
	return chord{r, pivot, limit.minus(z)}, true
}

func (s *secant) complete(i int, current point, r rate, cap uint64) int {
	pivot := -1
	for pass := 0; pass < 2 && current.size < cap; pass++ {
		for t := i; t < len(s.live); t++ {
			a := s.at(t, int(s.pick[t]))
			best := a
			for q := s.live[t]; q != 0; q &= q - 1 {
				j := bits.TrailingZeros32(q)
				v := s.at(t, j)
				if pass == 0 && r.value(v) != r.value(a) {
					continue
				}
				if v.size > cap-current.size+a.size {
					if pass == 0 && pivot < 0 {
						pivot = t
					}
				} else if v.cost < best.cost {
					best = v
					s.pick[t] = uint8(j)
				}
			}
			current.size += best.size - a.size
			current.cost -= a.cost - best.cost
		}
	}
	s.save(current)
	return pivot
}

func (s *secant) possible(i int, q chord) uint32 {
	j, _ := s.endpoints(i, q.rate)
	z := q.value(s.at(i, j))
	var out uint32
	for m := s.live[i]; m != 0; m &= m - 1 {
		k := bits.TrailingZeros32(m)
		penalty := q.value(s.at(i, k)).minus(z)
		if !q.surplus.less(penalty) {
			out |= 1 << k
		}
	}
	return out
}

func (s *secant) binary(i int) (int, int, point) {
	a, b := bits.TrailingZeros32(s.live[i]), bits.Len32(s.live[i])-1
	x, y := s.at(i, a), s.at(i, b)
	if x.size > y.size {
		x, y, a, b = y, x, b, a
	}
	return a, b, point{y.size - x.size, x.cost - y.cost}
}

// Two binary upgrades at different tiles are exchangeable. A canonical
// optimum never takes a larger, less profitable upgrade in preference to
// a smaller, more profitable one. Break exact ties by original tile ID.
func (s *secant) canonical(i int, options uint32) uint32 {
	if bits.OnesCount32(s.live[i]) != 2 {
		return options
	}
	lo, hi, v := s.binary(i)
	for t := 0; t < i; t++ {
		if bits.OnesCount32(s.live[t]) != 2 {
			continue
		}
		a, b, p := s.binary(t)
		if int(s.pick[t]) == a && p.size <= v.size && p.cost >= v.cost && (p != v || s.order[t] < s.order[i]) {
			options &^= 1 << hi
		}
		if int(s.pick[t]) == b && v.size <= p.size && v.cost >= p.cost && (p != v || s.order[i] < s.order[t]) {
			options &^= 1 << lo
		}
	}
	return options
}

func (s *secant) search(maxNodes int) bool {
	var root chord
	for {
		q, ok := s.relax(0, point{})
		if !ok {
			return true
		}
		changed := false
		for t, m := range s.live {
			if v := s.possible(t, q); v != m {
				s.live[t] = v
				changed = true
			}
		}
		if !changed {
			root = q
			break
		}
	}
	// No stack of frontiers: one remaining-choice mask per level.
	// Restore both totals by subtracting the chosen option on return.
	i := 0
	var paid point
	for {
		for i < len(s.live) && bits.OnesCount32(s.live[i]) == 1 {
			k := bits.TrailingZeros32(s.live[i])
			s.pick[i] = uint8(k)
			a := s.at(i, k)
			paid.size += a.size
			paid.cost += a.cost
			i++
		}
		if paid.size <= s.budget {
			if i == len(s.live) {
				s.save(paid)
			} else {
				if maxNodes == 0 {
					return false
				}
				maxNodes--
				q, ok := root, true
				if root.w != 0 {
					root = chord{}
				} else {
					q, ok = s.relax(i, paid)
				}
				if ok {
					j := q.pivot
					s.live[i], s.live[j] = s.live[j], s.live[i]
					s.order[i], s.order[j] = s.order[j], s.order[i]
					s.todo[i] = s.canonical(i, s.possible(i, q))
				}
			}
		}
		for i == len(s.live) || s.todo[i] == 0 {
			if i == 0 {
				return true
			}
			i--
			a := s.at(i, int(s.pick[i]))
			paid.size -= a.size
			paid.cost -= a.cost
		}
		k := bits.TrailingZeros32(s.todo[i])
		s.todo[i] &= s.todo[i] - 1
		s.pick[i] = uint8(k)
		a := s.at(i, k)
		paid.size += a.size
		paid.cost += a.cost
		i++
	}
}
