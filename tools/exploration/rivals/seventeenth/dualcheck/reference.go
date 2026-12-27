package main

import "sync"

// referenceColumn minimizes (W+c*E, E) for one column of a binary row-major
// matrix. It requires 2 <= q < m <= 65535 and c in {3,11}. No cost of the
// common table headers belongs to a column. Since E <= 3*m, the single
// integer D*W + C*E encodes the pair including its tie break.
func referenceColumn(x []int8, m, k, j, q, c int) (units, errors int) {
	d := 3*int64(m) + 1
	penalty := int64(c)*d + 1
	var optimum int64
	if q == 2 || (m+q-1)/q == 2 {
		optimum = referenceTwo(x, m, k, j, q, d, penalty)
	} else {
		work := referencePool.Get().(*referenceWork)
		optimum = work.column(x, m, k, j, q, d, penalty)
		referencePool.Put(work)
	}
	return int(optimum / d), int(optimum % d)
}

const referenceInfinity int64 = 1<<63 - 1

func referenceAbs(x int) int64 {
	if x < 0 {
		return -int64(x)
	}
	return int64(x)
}

// A very unbalanced shape need not allocate a graph. Choose the two
// offsets on the short side explicitly. Each position on the other side
// sees one or two binary digits, hence at most six different words. The
// leading marker bit distinguishes the last short word from a zero digit.
func referenceTwo(x []int8, m, k, j, q int, d, penalty int64) int64 {
	step, stride, n := q, 1, (m+q-1)/q
	if n == 2 {
		step, stride, n = 1, q, q
	}
	var counts [8]int64
	for i := range n {
		t := i * step
		word := 2 + int(x[t*k+j])
		if t+stride < m {
			word += 2 + 2*int(x[(t+stride)*k+j])
		}
		counts[word]++
	}
	best := referenceInfinity
	for p := range 2 {
		for a := -1; a <= 1; a++ {
			for b := -1; b <= 1; b++ {
				value := d * (int64(p) + referenceAbs(a) + referenceAbs(b))
				for word, count := range counts {
					if count == 0 {
						continue
					}
					part := referenceInfinity
					for z := -1; z <= 1; z++ {
						e := referenceAbs((word & 1) - p - a - z)
						if word >= 4 {
							e += referenceAbs(((word >> 1) & 1) - p - b - z)
						}
						part = min(part, d*referenceAbs(z)+penalty*e)
					}
					value += count * part
				}
				best = min(best, value)
			}
		}
	}
	return best
}

// The workspace never retains x. A reader can call referenceColumn on
// different inputs concurrently. All four subproblems share these arrays.
var referencePool = sync.Pool{New: func() any { return new(referenceWork) }}

type referenceVertex struct {
	excess int64
	first  int
	next   int // current arc during discharge
	height int
	link   int // next active vertex at the same height
}

type referenceArc struct {
	left int64
	to   int
	next int
}

type referenceWork struct {
	bits    []int8
	ones    []int
	vertex  []referenceVertex
	arc     []referenceArc
	bucket  []int
	queue   []int
	highest int
}

func referenceSpace[T any](v []T, size int) []T {
	if cap(v) < size {
		return make([]T, size)
	}
	return v[:size]
}

func (g *referenceWork) column(x []int8, m, k, j, q int, d, penalty int64) int64 {
	a := (m + q - 1) / q
	g.bits = referenceSpace(g.bits, m)
	g.ones = referenceSpace(g.ones, a)
	total := 0
	for i := range a {
		w := 0
		for t, end := i*q, min((i+1)*q, m); t < end; t++ {
			bit := x[t*k+j]
			g.bits[t] = bit
			w += int(bit)
		}
		g.ones[i] = w
		total += w
	}
	if total == 0 {
		return 0
	}
	if total == m {
		return d
	}
	g.vertex = referenceSpace(g.vertex, a+q)
	g.bucket = referenceSpace(g.bucket, a+q)
	g.queue = referenceSpace(g.queue, a+q)
	g.arc = referenceSpace(g.arc, 2*m)[:0]
	best := referenceInfinity
	for p := range 2 {
		for vmax := range 2 {
			best = min(best, g.reduced(q, p, vmax, d, penalty))
		}
	}
	return best
}

// Normalize to z=x XOR p and offsets U,V multiplied by 1-2p. Returning
// V=-1 to zero strictly helps unless strictly more than half its partners
// have U=+1. Returning V=+1 to zero strictly helps unless strictly fewer
// than half have U=+1. Every low position sees the same complete rows and
// possibly the same last row. These two strict majorities cannot coexist.
// Thus some optimum has V in {vmax-1,vmax}, for vmax either 0 or 1.
//
// For V in {0,1}, U=+1 requires a strict majority of (z,V)=(1,0), and
// U=-1 requires a strict majority of (0,1). A tie saves a term by using
// zero. For V in {-1,0}, U=-1 is dominated. In both cases each high row
// needs only {lo,lo+1}. Write u=U-lo, v=vmax-V. Then
//
//	|z-U-V| = |K-u+v|,  K=z-lo-vmax.
//
// K=0 gives a symmetric edge. For K=+1 or -1 the expression is the
// affine function 1-K*u+K*v. Store minus each unary slope as excess.
func (g *referenceWork) reduced(q, p, vmax int, d, penalty int64) int64 {
	a := len(g.ones)
	g.arc = g.arc[:0]
	base := int64(p+vmax*q) * d
	for j := range q {
		g.vertex[a+j] = referenceVertex{first: -1, excess: int64(2*vmax-1) * d}
	}
	for i, w := range g.ones {
		start := i * q
		n := min(q, len(g.bits)-start)
		if p != 0 {
			w = n - w
		}
		lo := 0
		if vmax == 1 && 2*w <= n {
			lo = -1
			base += d
		}
		g.vertex[i] = referenceVertex{first: -1, excess: -int64(2*lo+1) * d}
		for j, bit := range g.bits[start : start+n] {
			constant := (int(bit) ^ p) - lo - vmax
			if constant == 0 {
				g.connect(i, a+j, penalty)
			} else {
				base += penalty
				slope := int64(constant) * penalty
				g.vertex[i].excess += slope
				g.vertex[a+j].excess -= slope
			}
		}
	}
	return g.minimum(base)
}

// Each pair of consecutive arcs describes a single symmetric edge.
// Its net signed flow may range from -capacity to +capacity.
func (g *referenceWork) connect(i, j int, capacity int64) {
	n := len(g.arc)
	g.arc = append(g.arc,
		referenceArc{capacity, j, g.vertex[i].first},
		referenceArc{capacity, i, g.vertex[j].first},
	)
	g.vertex[i].first = n
	g.vertex[j].first = n + 1
}

func (g *referenceWork) activate(i int) {
	v := &g.vertex[i]
	v.link = g.bucket[v.height]
	g.bucket[v.height] = i
	g.highest = max(g.highest, v.height)
}

// Reverse BFS from all deficits. A vertex with height n cannot send any
// more excess to a deficit. New pushes respect the distance inequalities.
func (g *referenceWork) distances() {
	n := len(g.vertex)
	tail := 0
	g.highest = -1
	for i := range g.vertex {
		v := &g.vertex[i]
		g.bucket[i] = -1
		v.next = v.first
		v.height = n
		if v.excess < 0 {
			v.height = 0
			g.queue[tail] = i
			tail++
		}
	}
	for head := 0; head < tail; head++ {
		i := g.queue[head]
		v := &g.vertex[i]
		for e := v.first; e >= 0; e = g.arc[e].next {
			w := &g.vertex[g.arc[e].to]
			if w.height == n && g.arc[e^1].left > 0 {
				w.height = v.height + 1
				g.queue[tail] = g.arc[e].to
				tail++
			}
		}
		if v.excess > 0 {
			g.activate(i)
		}
	}
}

// Highest-label push/relabel with implicit terminals. Push only positive
// excess, so a deficit can disappear but can never be created. For each
// positive residual arc i->j, height[i] <= height[j]+1 is invariant.
//
// Initially the objective is base - sum excess[i]*u[i] + sum C|u[i]-u[j]|.
// After any pushes, the objective is at least base - sum max(excess[i],0)
// because every net edge flow f obeys C|u[i]-u[j]| >= f*(u[i]-u[j]).
// At termination set u=1 on the vertices unable to reach a deficit. They
// contain all positive excess (an augmenting path would have length < n)
// and no deficit. Every outgoing edge is saturated, making both bounds
// equalities. Thus no source, sink or flow recovery pass is required.
func (g *referenceWork) minimum(base int64) int64 {
	n := len(g.vertex)
	period := 2*n + 4*len(g.arc)
	budget := period
	g.distances()
	for g.highest >= 0 {
		i := g.bucket[g.highest]
		if i < 0 {
			g.highest--
			continue
		}
		v := &g.vertex[i]
		g.bucket[g.highest] = v.link
		for v.excess > 0 && v.height < n {
			if v.next < 0 {
				h := n
				for e := v.first; e >= 0; e = g.arc[e].next {
					budget--
					if g.arc[e].left > 0 {
						h = min(h, g.vertex[g.arc[e].to].height+1)
					}
				}
				v.next, v.height = v.first, h
				if budget <= 0 {
					g.distances()
					budget = period
					break
				}
				continue
			}
			e := v.next
			a := &g.arc[e]
			budget--
			w := &g.vertex[a.to]
			if a.left == 0 || v.height != w.height+1 {
				v.next = a.next
				continue
			}
			sent := min(v.excess, a.left)
			a.left -= sent
			g.arc[e^1].left += sent
			v.excess -= sent
			w.excess += sent
			if w.excess > 0 && w.excess <= sent {
				g.activate(a.to)
			}
		}
	}
	for i := range g.vertex {
		base -= max(g.vertex[i].excess, 0)
	}
	return base
}
