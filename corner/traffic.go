package corner

// Traffic distinguishes changes of side with at least one live level
// from actual visits after zero prefixes have been removed. Both counts
// include the closing changes at k and saturate at MaxUint64.
type Traffic struct {
	Switches uint64
	Visits   uint64
}

const (
	absent = iota // both components zero
	momentOnly
	activeLevel
)

type bucket [3]int

// A Fenwick tree for suffixes. Each side numbers its own consecutive
// runs of updates from 1. A query after r includes only later runs.
type recent []bucket

func (f recent) add(at, state, delta int) {
	for at != 0 {
		f[at-1][state] += delta
		at &= at - 1
	}
}

func (f recent) after(r int) (out bucket) {
	for i := r + 1; i <= len(f); i += i & -i {
		x := &f[i-1]
		out[0] += x[0]
		out[1] += x[1]
		out[2] += x[2]
	}
	return
}

type frontier struct {
	own, other, state int
}

type counter struct {
	last  []frontier
	tree  [2]recent
	runs  [2]int
	prev  int
	stats Traffic
}

func newCounter(m, n, runs int) counter {
	if runs == 0 {
		return counter{}
	}
	buf := make(recent, runs+1)
	h := len(buf) / 2
	return counter{last: make([]frontier, m+n+2), tree: [2]recent{buf[:h:h], buf[h:]}, prev: -1}
}

func (c *counter) move(id, side int, level, moment bool) {
	if c.prev != side {
		c.runs[side]++
		c.prev = side
	}
	x := &c.last[id]
	other := side ^ 1
	if c.runs[other] > x.other {
		more := c.tree[other].after(x.other)
		u, v := more[activeLevel], 0
		switch x.state {
		case activeLevel:
			v = u + more[momentOnly]
			u = v + more[absent]
		case momentOnly:
			v = u
		}
		c.stats.Switches = addCount(c.stats.Switches, u)
		c.stats.Visits = addCount(c.stats.Visits, v)
	}
	state := absent
	if level {
		state = activeLevel
	} else if moment {
		state = momentOnly
	}
	if x.own == c.runs[side] && x.state == state {
		return
	}
	c.tree[side].add(x.own, x.state, -1)
	c.tree[side].add(c.runs[side], state, 1)
	*x = frontier{c.runs[side], c.runs[other], state}
}

// Traffic counts all structural switches and all pairs traversed by
// Mul without visiting the pairs. For z changes in b same-side runs,
// it uses O(z log(b+1)+m+n) time and O(b+m+n) temporary words.
func (p *SwitchPlan) Traffic() Traffic {
	prev, runs := -1, 0
	for i := range p.events {
		side := 0
		if p.events[i].owner >= p.m+2 {
			side = 1
		}
		if prev != side {
			prev, runs = side, runs+1
		}
	}
	c := newCounter(p.m, p.n, runs)
	for i := range p.events {
		e := &p.events[i]
		side := 0
		if e.owner >= p.m+2 {
			side = 1
		}
		c.move(e.owner, side, e.value != 0, e.moment != 0)
	}
	return c.stats
}

// Visits counts the actual visits after folding and narrowing, which
// can remove prefixes that are nonzero at full width. No products or
// lists of output cells are constructed.
func (p *WordSwitchPlan) Visits() uint64 {
	prev, runs := -1, 0
	for i := range p.events {
		side := 0
		if p.events[i].owner >= p.m+2 {
			side = 1
		}
		if prev != side {
			prev, runs = side, runs+1
		}
	}
	c := newCounter(p.m, p.n, runs)
	for i := range p.events {
		e := &p.events[i]
		side := 0
		if e.owner >= p.m+2 {
			side = 1
		}
		c.move(e.owner, side, e.value != 0, e.moment != 0)
	}
	return c.stats.Visits
}
