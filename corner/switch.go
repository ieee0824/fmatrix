package corner

import (
	"math"
	"unsafe"
)

// SwitchPlan combines consecutive changes on the same side of an
// output cell. A row of E and a column of F only interact when their
// merged sequence of changes switches sides. Plans are immutable.
type SwitchPlan struct {
	m, k, n int
	events  []change
}

// The prefix belongs entirely to one input. Moment uses weights k-t.
type prefix struct{ value, moment int64 }

type change struct {
	prefix
	owner int
}

// SwitchSlot is temporary space for one owner (a row or a column)
// or a list head. Contents need not be initialized by the caller.
type SwitchSlot struct {
	prefix
	at, offset int
	prev, next [2]int
}

// PrepareSwitches builds a time-ordered sequence of one-sided prefix
// states. It stores neither pairs nor products of values from A and B.
func PrepareSwitches(a, b *Matrix) (*SwitchPlan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	p := &SwitchPlan{m: a.m, k: a.n, n: b.n}
	if len(a.data) == 0 || len(b.data) == 0 {
		return p, nil
	}
	if p.m > math.MaxInt-2-p.n {
		return nil, ErrShape
	}
	// Owners 0 and 1 are list heads. Each time group is ordered by
	// end, change of a nonzero level, start. Touching intervals do
	// not overlap. Each owner occurs at most once at a given time.
	e, f := timeOrder(a.data, p.k), b.data
	state := make([]prefix, p.m+p.n+2)
	p.events = make([]change, 0, len(e)+len(f)+min(len(e), p.m)+min(len(f), p.n))
	var group [3][]change
	add := func(x Entry, owner int) {
		v := &state[owner]
		prev := v.value
		v.value += x.Value
		v.moment += int64(p.k-int(x.Row)) * x.Value
		kind := 1
		if v.value == 0 {
			kind = 0
		} else if prev == 0 {
			kind = 2
		}
		group[kind] = append(group[kind], change{*v, owner})
	}
	for len(e)+len(f) > 0 {
		t := int32(p.k)
		if len(e) > 0 {
			t = e[0].Row
		}
		if len(f) > 0 {
			t = min(t, f[0].Row)
		}
		for len(e) > 0 && e[0].Row == t {
			add(e[0], 2+int(e[0].Col))
			e = e[1:]
		}
		for len(f) > 0 && f[0].Row == t {
			add(f[0], 2+p.m+int(f[0].Col))
			f = f[1:]
		}
		for r, changes := range group {
			p.events = append(p.events, changes...)
			group[r] = changes[:0]
		}
	}
	// Close all remaining intervals at t=k. The change in the
	// moment is zero, so this eliminates the terminal outer product.
	for i, x := range state {
		if x.value != 0 {
			p.events = append(p.events, change{prefix{moment: x.moment}, i})
		}
	}
	return p, nil
}

// timeOrder transposes E into time order without allocating k slots
// when the inner axis is mostly empty. Stable byte passes avoid a
// comparison sort for widely separated positions.
func timeOrder(src []Entry, k int) []Entry {
	if k <= len(src) {
		return transpose(src, k)
	}
	buf := make([]Entry, len(src))
	var top int32
	var sorted = true
	for i, e := range src {
		sorted = sorted && e.Col >= top
		top = max(top, e.Col)
		buf[i] = Entry{e.Col, e.Row, e.Value}
	}
	if sorted {
		return buf
	}
	tmp := make([]Entry, len(src))
	for shift := uint(0); top>>shift != 0; shift += 8 {
		var at [256]int
		for _, x := range buf {
			at[byte(x.Row>>shift)]++
		}
		pos := 0
		for i, n := range at {
			at[i], pos = pos, pos+n
		}
		for _, x := range buf {
			key := byte(x.Row >> shift)
			tmp[at[key]] = x
			at[key]++
		}
		buf, tmp = tmp, buf
	}
	return buf
}

// Dims reports the logical dimensions of A and B.
func (p *SwitchPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// WorkLen returns the number of SwitchSlots required by Mul.
func (p *SwitchPlan) WorkLen() int {
	if len(p.events) == 0 {
		return 0
	}
	return p.m + p.n + 2
}

// Bytes counts the retained backing array, excluding work and output.
func (p *SwitchPlan) Bytes() int64 {
	return int64(cap(p.events)) * int64(unsafe.Sizeof(change{}))
}

// WorkBytes counts the minimum scratch storage on the current target.
func (p *SwitchPlan) WorkBytes() int64 {
	return int64(p.WorkLen()) * int64(unsafe.Sizeof(SwitchSlot{}))
}

const (
	all  = iota // all nonzero prefix pairs
	live        // only nonzero current levels
)

func detach(w []SwitchSlot, id, list int) {
	a, b := w[id].prev[list], w[id].next[list]
	w[a].next[list] = b
	w[b].prev[list] = a
}

func pushFront(w []SwitchSlot, head, id, list int) {
	b := w[head].next[list]
	w[id].prev[list], w[id].next[list] = head, b
	w[head].next[list], w[b].prev[list] = id, id
}

func initLists(w []SwitchSlot, m, n int) {
	clear(w)
	w[1].prev, w[1].next = [2]int{1, 1}, [2]int{1, 1}
	for i := range m {
		w[2+i].offset = i * n
	}
	for j := range n {
		w[2+m+j].offset = j
	}
}

// Return the old state and the opposite list to inspect. Both lists
// are ordered by decreasing timestamp. The other side is not mutated.
func (p *SwitchPlan) move(w []SwitchSlot, t int, e change) (prefix, int, int, int) {
	head := 0
	if e.owner >= p.m+2 {
		head = 1
	}
	x := &w[e.owner]
	old, last := x.prefix, x.at
	if old != (prefix{}) {
		detach(w, e.owner, all)
		if old.value != 0 {
			detach(w, e.owner, live)
		}
	}
	x.prefix, x.at = e.prefix, t
	if e.prefix != (prefix{}) {
		pushFront(w, head, e.owner, all)
		if e.value != 0 {
			pushFront(w, head, e.owner, live)
		}
	}
	list := all
	if old.value == 0 {
		list = live
	}
	return old, last, head ^ 1, list
}

// Mul overwrites dst with the row-major product. It uses no heap
// allocation. Work may contain data from an earlier multiplication.
func (p *SwitchPlan) Mul(dst []int64, work []SwitchSlot) error {
	if p == nil || !fits(len(dst), p.m, p.n) || len(work) < p.WorkLen() {
		return ErrShape
	}
	clear(dst)
	if len(p.events) == 0 {
		return nil
	}
	w := work[:p.WorkLen()]
	initLists(w, p.m, p.n)
	for t, e := range p.events {
		x, last, other, list := p.move(w, t+1, e)
		if x == (prefix{}) {
			continue
		}
		base := w[e.owner].offset
		for j := w[other].next[list]; w[j].at > last; j = w[j].next[list] {
			y := &w[j]
			dst[base+y.offset] += x.value*y.moment - x.moment*y.value
		}
	}
	restore(dst, p.n)
	return nil
}

// Visits counts the actual pairs traversed by Mul without computing
// cross-products. It is a separate diagnostic pass, not preparation.
func (p *SwitchPlan) Visits() uint64 {
	if len(p.events) == 0 {
		return 0
	}
	w := make([]SwitchSlot, p.WorkLen())
	initLists(w, p.m, p.n)
	var visits uint64
	for t, e := range p.events {
		x, last, other, list := p.move(w, t+1, e)
		if x != (prefix{}) {
			for j := w[other].next[list]; w[j].at > last; j = w[j].next[list] {
				visits = addCount(visits, 1)
			}
		}
	}
	return visits
}
