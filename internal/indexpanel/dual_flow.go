//go:build !armprobe || dualprobe

package indexpanel

// One exact s-t cut for both choices of the base and all ternary
// row and column signs. Node 0 is the source, 1 the sink and 2 the
// base bit. Represent R = base + H by three threshold bits R0,R1,R2
// and S = -L by two S0,S1. Put the third bit on the shorter side.
type dualArc struct {
	capacity int64
	to, next int32
}

type dualFlow struct {
	head, level, cur, queue []int32
	arcs                    []dualArc
	ones                    []int
}

func (g *dualFlow) reset(r, s, m int) {
	n := 3 + 3*r + 2*s
	g.head = tailSlice(g.head, n)
	g.level = tailSlice(g.level, n)
	g.cur = tailSlice(g.cur, n)
	g.queue = tailSlice(g.queue, n)
	g.ones = tailSlice(g.ones, r)
	clear(g.ones)
	for j := range g.head {
		g.head[j] = -1
	}
	g.arcs = tailSlice(g.arcs, 2*(1+7*r+3*s+2*m))[:0]
}

// A cut through a discrepancy pays the same in either direction.
// Represent that pair with one residual edge pair initially full both ways.
func (g *dualFlow) edge(a, b int, c, d int64) {
	id := int32(len(g.arcs))
	g.arcs = append(g.arcs, dualArc{c, int32(b), g.head[a]}, dualArc{d, int32(a), g.head[b]})
	g.head[a], g.head[b] = id, id+1
}

func (g *dualFlow) levels() bool {
	for j := range g.level {
		g.level[j] = -1
	}
	g.level[0] = 0
	g.queue[0] = 0
	end := 1
	for i := 0; i < end; i++ {
		x := g.queue[i]
		for id := g.head[x]; id >= 0; id = g.arcs[id].next {
			e := g.arcs[id]
			if e.capacity > 0 && g.level[e.to] < 0 {
				g.level[e.to] = g.level[x] + 1
				g.queue[end] = e.to
				end++
			}
		}
	}
	return g.level[1] >= 0
}

func (g *dualFlow) push(u int32, amount int64) int64 {
	if u == 1 {
		return amount
	}
	sent := int64(0)
	for id := g.cur[u]; id >= 0; id = g.cur[u] {
		e := &g.arcs[id]
		if e.capacity > 0 && g.level[e.to] == g.level[u]+1 {
			d := g.push(e.to, min(e.capacity, amount-sent))
			if d > 0 {
				e.capacity -= d
				g.arcs[id^1].capacity += d
				sent += d
				if sent == amount {
					return sent
				}
			}
		}
		g.cur[u] = e.next
	}
	return sent
}

// A false result certifies cost > budget; a true result leaves the
// source-minimal cut in level. An unlimited budget uses the all-zero
// prediction as an upper bound. Never decode a partial maximum flow.
func (g *dualFlow) cut(budget int64) (int64, bool) {
	var paid int64
	for g.levels() {
		copy(g.cur, g.head)
		d := g.push(0, budget-paid+1)
		if d == 0 {
			panic("empty dual blocking flow")
		}
		paid += d
		if paid > budget {
			return paid, false
		}
	}
	return paid, true
}

func (g *dualFlow) bit(i int) int {
	if g.level[i] >= 0 {
		return 1
	}
	return 0
}

// x is the original row-major panel. No virtual row is present.
// Counts in the first partition are tallied while adding the 2m
// data edges so the remaining unary term only needs r edges per side.
func (g *dualFlow) column(x []int8, m, k, j, q, c int, room radixBill, hi, lo []int8) (radixBill, int8, bool) {
	a := (m + q - 1) / q
	r, s := min(a, q), max(a, q)
	flip := a > q
	g.reset(r, s, m)
	scale := int64(3*m + 1)
	miss := int64(c)*scale + 1
	infinity := int64(m)*miss + 1
	g.edge(2, 1, scale, 0)
	offset := 3 + 3*r
	for v := range s {
		b := offset + 2*v
		g.edge(b+1, b, infinity, 0)
		// |S| = 1-S0+S1.
		g.edge(0, b, scale, 0)
		g.edge(b+1, 1, scale, 0)
	}
	for i := range a {
		for l := range min(q, m-i*q) {
			t := i*q + l
			h, z := i, l
			if flip {
				h, z = l, i
			}
			xij := int(x[t*k+j])
			g.ones[h] += xij
			// |R-(S+xij)|. At x=0 the unpaired bit is R2.
			// At x=1 it is 1-R0. Both are billed below.
			u, v := 3+3*h+xij, offset+2*z
			g.edge(u, v, miss, miss)
			g.edge(u+1, v+1, miss, miss)
		}
	}
	shape := shapeForWidth(m, q)
	for i, w := range g.ones {
		u := 3 + 3*i
		size := shape.length(flip, i)
		g.edge(u+2, u+1, infinity, 0)
		g.edge(u+1, u, infinity, 0)
		// H in [-1,1] is equivalent to R2 <= p <= R0.
		g.edge(u+2, 2, infinity, 0)
		g.edge(2, u, infinity, 0)
		// |R-p| = (1-R0)+|R1-p|+R2 plus unpaired data terms.
		g.edge(0, u, scale+miss*int64(w), 0)
		g.edge(u+2, 1, scale+miss*int64(size-w), 0)
		g.edge(u+1, 2, scale, scale)
	}
	limit := min(infinity-1, int64(room.units)*scale+int64(room.errors))
	if limit < 0 {
		return radixBill{}, 0, false
	}
	fee, ok := g.cut(limit)
	if !ok {
		return radixBill{}, 0, false
	}
	base := g.bit(2)
	if hi != nil {
		rows, cols := hi, lo
		if flip {
			rows, cols = lo, hi
		}
		for i := range r {
			u := 3 + 3*i
			rows[i] = int8(g.bit(u) + g.bit(u+1) + g.bit(u+2) - 1 - base)
		}
		for i := range s {
			v := offset + 2*i
			cols[i] = int8(1 - g.bit(v) - g.bit(v+1))
		}
	}
	return radixBill{int(fee / scale), int(fee % scale)}, int8(base), true
}
