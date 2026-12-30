package factorgrid

// span physical leaves per child. The last child can be short.
// first is the global index of the level's first group.
type tierLevel struct{ span, childCount, first, width int }
type tierLayout struct {
	width, groups int
	levels        []tierLevel
	splits        uint64
	bound         int
}

func planTiers(d, width int, room uint64) (tierLayout, error) {
	if width < 2 {
		return tierLayout{}, ErrShape
	}
	return planLevels(d, width, room, nil)
}

// Override the bottom width if needed at later levels. Count all
// groups, including those with no rows, before allocating a DP.
func planLevels(d, width int, room uint64, next func(int, int) int) (tierLayout, error) {
	t := tierLayout{width: min(d, width), bound: 1}
	if d < 2 {
		return t, nil
	}
	bonus := 0
	for span, count := 1, d; count > 1; {
		b := min(count, width)
		h := len(t.levels)
		if h > 0 && next != nil {
			b = min(count, next(span, h))
		}
		if b < 2 {
			return tierLayout{}, ErrShape
		}
		if uint64(b)*uint64(b) > uint64(linearMax) {
			return tierLayout{}, ErrMergeLimit
		}
		if h > 0 {
			cuts := b - 1
			t.bound += min(cuts, 2)
			bonus = max(bonus, min(cuts, 4)-min(cuts, 2))
		}
		t.width = max(t.width, b)
		t.levels = append(t.levels, tierLevel{span, count, t.groups, b})
		q, r := uint64(b), uint64(count%b)
		work := (uint64(count/b)*(q*q*q-q) + r*r*r - r) / 6
		if work > room {
			return tierLayout{}, ErrMergeLimit
		}
		room -= work
		t.splits += work
		count = 1 + (count-1)/b
		t.groups += count
		if count > 1 {
			span *= b
		}
	}
	t.bound += bonus
	return t, nil
}

// mate links the first and last nonzero of one output in a completed
// subtree. Only these endpoints need the current symbol. heads and
// next store original gap ranks plus one.
type tierTape struct {
	order, heads, next, mate, label []int
	last                            int
}

func initialTierTape(d, groups int, core []mergeEntry) tierTape {
	s := len(core)
	order := linearOrder(s, func(i int) uint64 {
		e := core[i]
		return uint64(e.out)<<32 | uint64(e.leaf)
	})
	p := tierTape{order, make([]int, groups), make([]int, s), make([]int, s), make([]int, s), 0}
	// Include position as well as coefficient. Different positions
	// can pass through a chain of unary groups without new symbols.
	prev, code := make([]int64, d), make([]int, d)
	for _, i := range linearOrder(s, func(j int) uint64 { return uint64(core[order[j]].value) }) {
		e := core[order[i]]
		if prev[e.leaf] != e.value {
			p.last++
			prev[e.leaf], code[e.leaf] = e.value, p.last
		}
		p.mate[i] = i
		p.label[i] = code[e.leaf]
	}
	return p
}

func (t tierLayout) tape(d int, core []mergeEntry) tierTape {
	p := initialTierTape(d, t.groups, core)
	order, s := p.order, len(core)
	boundary := make([]int, d)
	for h, l := range t.levels {
		for j := 1; j < l.childCount; j++ {
			if j%l.width != 0 {
				boundary[j*l.span] = h
			}
		}
	}
	rmq := newMergeMax(boundary)
	// Prepend in reverse order to preserve ascending row and position.
	for i := s - 2; i >= 0; i-- {
		x, y := core[order[i]], core[order[i+1]]
		if x.out == y.out {
			h := rmq.get(x.leaf+1, y.leaf+1)
			l := t.levels[h]
			g := l.first + x.leaf/l.span/l.width
			p.next[i] = p.heads[g]
			p.heads[g] = i + 1
		}
	}
	return p
}

type tierEnds struct{ left, right int }
type tierLocal struct {
	rows  []tierEnds
	terms []mergeEntry
	id    []int
}

// A row touching u children leaves u-1 gap records. Read both symbols
// of the first gap and only the right symbol at each later gap.
func (a *tierLocal) gather(t *tierTape, core []mergeEntry, span, b, group int) {
	a.rows, a.terms = a.rows[:0], a.terms[:0]
	add := func(i int) {
		pos := core[t.order[i]].leaf / span % b
		a.terms = append(a.terms, mergeEntry{pos, len(a.rows), int64(t.label[i])})
	}
	for gap := t.heads[group] - 1; gap >= 0; {
		y := core[t.order[gap]].out
		edge := tierEnds{left: t.mate[gap]}
		add(gap)
		for gap >= 0 && core[t.order[gap]].out == y {
			add(gap + 1)
			edge.right = t.mate[gap+1]
			gap = t.next[gap] - 1
		}
		a.rows = append(a.rows, edge)
	}
}

func (a *tierLocal) solve(t *tierTape, degree int) ([]int, int) {
	if len(a.rows) == 0 {
		return nil, 0
	}
	if cap(a.id) < len(a.rows) {
		a.id = make([]int, len(a.rows))
	}
	a.id = a.id[:len(a.rows)]
	split, cost, next := mergeTagged(degree, a.terms, a.id, t.last)
	t.last = next
	for y, v := range a.rows {
		t.mate[v.left], t.mate[v.right] = v.right, v.left
		t.label[v.left], t.label[v.right] = a.id[y], a.id[y]
	}
	return split, cost
}
