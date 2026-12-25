//go:build armprobe || chainbench

package blockdot

// jointStateGroup stores a common future and an arbitrary origin for the
// individual costs. Its members form a circular doubly linked list.
type jointStateGroup struct {
	price        int32
	count        uint16
	first, state uint8
}

// Group numbers start at one. A value with owner zero has never had an
// effective discount and still follows coefficient zero. The state bound
// is proved in docs/JOINT_STATE.md. Splitting can temporarily add one.
type jointStatePool struct {
	adjust            [256]int32
	owner, next, prev [256]uint8
	g                 [jointStateBound + 2]jointStateGroup
	ids               [jointStateBound + 1]uint8
	where             [jointStateCount]uint8
	n                 int
}

func (p *jointStatePool) cost(v uint8) int {
	id := p.owner[v]
	if id == 0 {
		v, id = 0, p.owner[0]
	}
	return int(p.g[id].price + p.adjust[v])
}

// Pay one byte less for v. Only an actual change of state needs a split.
// The returned group, if any, takes the discounted transition below.
func (p *jointStatePool) discount(v uint8, edge string) uint8 {
	id := p.owner[v]
	if id == 0 {
		id = p.owner[0]
	}
	g := &p.g[id]
	if jointStateDelta[g.state] != 3 {
		return 0
	}
	if p.owner[v] == 0 {
		// Insert just before zero, copying its price including any offset.
		tail := p.prev[0]
		p.next[tail], p.prev[v], p.next[v], p.prev[0] = v, tail, 0, v
		p.owner[v], p.adjust[v] = id, p.adjust[0]
		g.count++
	}
	p.adjust[v]--
	t := edge[g.state]
	if jointStateLift[t] == t {
		return 0
	}
	if g.count == 1 {
		return id
	}
	a, b := p.prev[v], p.next[v]
	p.next[a], p.prev[b] = b, a
	if g.first == v {
		g.first = b
	}
	g.count--
	// Unused IDs in the tail of ids can be recycled after a merge.
	if p.ids[p.n] == 0 {
		p.ids[p.n] = uint8(p.n + 1)
	}
	j := p.ids[p.n]
	p.n++
	p.g[j] = jointStateGroup{g.price, 1, v, g.state}
	p.owner[v], p.next[v], p.prev[v] = j, v, v
	return j
}

// Relabel the smaller group and splice it into the larger group.
func (p *jointStatePool) merge(dst, src uint8) {
	a, b := &p.g[dst], &p.g[src]
	for v := b.first; ; v = p.next[v] {
		p.owner[v] = dst
		p.adjust[v] += b.price - a.price
		if p.next[v] == b.first {
			break
		}
	}
	x, y := p.prev[a.first], p.prev[b.first]
	p.next[x], p.prev[b.first] = b.first, x
	p.next[y], p.prev[a.first] = a.first, y
	a.count += b.count
}

// Run once on a zero-initialized pool. All current prices increase by
// the full-price delta after discount() has charged its one exception.
func (p *jointStatePool) run(row []int8, xs []uint16) {
	p.n = 1
	p.g[1].count = 1
	p.ids[0], p.owner[0] = 1, 1
	for j, x := range xs {
		d := 8
		if j+1 < len(xs) {
			d = min(8, int(xs[j+1])-int(x))
		}
		edge := jointStateNext[(d-1)*jointStateCount : d*jointStateCount]
		special := p.discount(uint8(row[x]), edge)
		// ids[:i] are the distinct updated states. A stale where[t]
		// is harmless because we also check its owner and current state.
		for i := 0; i < p.n; {
			id := p.ids[i]
			g := &p.g[id]
			g.price += int32(jointStateDelta[g.state])
			t := edge[g.state]
			if id == special {
				t = jointStateLift[t]
			}
			g.state = t
			k := int(p.where[t])
			if k >= i || p.g[p.ids[k]].state != t {
				p.where[t] = uint8(i)
				i++
				continue
			}
			if p.g[p.ids[k]].count < g.count {
				p.ids[k], p.ids[i] = id, p.ids[k]
			}
			p.merge(p.ids[k], p.ids[i])
			p.n--
			p.ids[i], p.ids[p.n] = p.ids[p.n], p.ids[i]
		}
	}
}

// jointStatePick returns the exact common coefficient and payload size
// for a segment of width divisible by four. xs lists its nonzero columns
// in increasing order. The tie break is the lowest unsigned byte.
func jointStatePick(row []int8, xs []uint16) (value int8, cost int) {
	if len(xs) == 0 {
		return 0, 0
	}
	var p jointStatePool
	p.run(row, xs)
	cost = p.cost(0)
	for v := 1; v < 256; v++ {
		if p.owner[v] != 0 {
			if c := p.cost(uint8(v)); c < cost {
				value, cost = int8(v), c
			}
		}
	}
	return value, cost
}
