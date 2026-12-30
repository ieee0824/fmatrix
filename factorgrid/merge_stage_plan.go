package factorgrid

// The shared sums occur in the original topological order. Rank 0
// denotes an input, a scaled leaf or the output-only forest. The
// corresponding slice positions are zero-based.
type tapeFamilies struct {
	roots       []int
	private     [][]int
	need, owner []int
}

// need is the latest shared dependency hidden inside a private
// gate, numbered from 1. The private gates of each root end up
// sorted by decreasing need and then reverse topological order.
// Thus every prefix is closed upwards, up to the root.
func (a *tapeGraph) families() tapeFamilies {
	d := len(a.gates)
	base := a.inputs + len(a.products) + 1
	f := tapeFamilies{need: make([]int, d), owner: make([]int, d)}
	latest := func(v int) int {
		if v < base {
			return 0
		}
		j := v - base
		if a.gates[j].uses > 1 {
			return f.owner[j]
		}
		return f.need[j]
	}
	for i, v := range a.gates {
		if v.uses > 1 {
			f.roots = append(f.roots, i)
			f.owner[i] = len(f.roots)
		} else {
			f.need[i] = max(latest(v.x), latest(v.y))
		}
	}
	h := len(f.roots)
	f.private = make([][]int, h)
	count := make([]int, h)
	for i := d - 1; i >= 0; i-- {
		u := f.owner[i]
		if u == 0 {
			continue
		}
		v := a.gates[i]
		for _, x := range [2]int{v.x, v.y} {
			if x >= base && a.gates[x-base].uses == 1 {
				f.owner[x-base] = u
				count[u-1]++
			}
		}
	}
	b := make([]int, h+1)
	next := make([]int, d)
	for i, v := range a.gates {
		if f.owner[i] > 0 && v.uses == 1 {
			j := f.need[i]
			next[i], b[j] = b[j], i+1
		}
	}
	pool := make([]int, d-h)
	for i, c := range count {
		f.private[i], pool = pool[:0:c], pool[c:]
	}
	for j := h; j >= 0; j-- {
		for t := b[j]; t != 0; t = next[t-1] {
			u := f.owner[t-1] - 1
			f.private[u] = append(f.private[u], t-1)
		}
	}
	return f
}

type stageGroup struct{ lo, hi, k int }
type stageChoice struct {
	groups           []stageGroup
	expanded, trials int
	score            int64
}
type stageValue struct {
	score, expanded int64
	groups, start   int
}

func (x stageValue) better(y stageValue) bool {
	if x.score != y.score {
		return x.score > y.score
	}
	if x.expanded != y.expanded {
		return x.expanded > y.expanded
	}
	return x.groups < y.groups
}

// For a stage of arity k ending at shared root i, legal left prefixes
// j form an interval. A new root can invalidate all j below a higher
// threshold or invalidate the arity altogether. The deque holds the
// undominated starts ordered by their adjusted prefix scores.
type stageQueue struct {
	last   int
	active []stageValue
}

func (q *stageQueue) candidate(i, need, removed, price int, start stageValue) stageValue {
	a := q.active
	if q.last != i-1 {
		a = a[:0]
	}
	for len(a) > 0 && a[0].start < need {
		a = a[1:]
	}
	start.start = i - 1
	x := int64(removed) * int64(i-1)
	start.expanded -= x
	start.score -= x
	for len(a) > 0 && !a[len(a)-1].better(start) {
		a = a[:len(a)-1]
	}
	q.active = append(a, start)
	q.last = i
	v := q.active[0]
	y := int64(removed) * int64(i)
	v.score += y - int64(price)
	v.expanded += y
	v.groups++
	return v
}

// One state per eligible additional term. The total across the
// shared roots is at most the number of private additions.
func (f tapeFamilies) choose(limit, price int) stageChoice {
	width := 0
	for _, v := range f.private {
		width = max(width, len(v))
	}
	width = min(width, max(0, limit-2))
	q := make([]stageQueue, width+1)
	trace := make([]stageGroup, len(f.roots)+1)
	var best stageValue
	var z stageChoice
	for pos, g := range f.private {
		i := pos + 1
		prev := best
		for c := 1; c <= min(width, len(g)); c++ {
			z.trials++
			b := 0
			if c < len(g) {
				b = f.need[g[c]]
			}
			if b >= i {
				panic("unordered shared operand")
			}
			v := q[c].candidate(i, b, c, price, prev)
			if v.better(best) {
				best = v
				trace[i] = stageGroup{v.start, i, c + 2}
			}
		}
	}
	z.score, z.expanded = best.score, int(best.expanded)
	z.groups = make([]stageGroup, best.groups)
	for i, j := len(f.roots), best.groups; i > 0; {
		g := trace[i]
		if g.k == 0 {
			i--
			continue
		}
		j--
		z.groups[j] = g
		i = g.lo
	}
	return z
}
