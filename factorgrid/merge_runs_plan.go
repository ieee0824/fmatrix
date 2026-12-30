package factorgrid

// A run is consecutive in construction output order. Every row of
// the run uses exactly arity references, without padding by additions.
type tapeRun struct{ end, arity int32 }

type runPrefix struct {
	score                      int64
	expanded, runs, start, end int
}

func (a runPrefix) better(b runPrefix) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if a.expanded != b.expanded {
		return a.expanded > b.expanded
	}
	return a.runs < b.runs
}

// With all reusable definitions retained, the maximum number of
// operands of a nonempty output is one plus the size of its exclusive
// top tree. Zero denotes an empty output. Exclusive top trees across
// outputs are pairwise disjoint.
func (a *tapeGraph) capacities(limit int) []int {
	atoms := a.inputs + len(a.products)
	size := func(v int) int {
		if v == 0 {
			return 0
		}
		if v <= atoms {
			return 1
		}
		return a.gates[v-atoms-1].code
	}
	for i := range a.gates {
		g := &a.gates[i]
		g.keep = true
		g.code = 1
		if g.uses == 1 {
			g.code = min(limit, size(g.x)+size(g.y))
		}
	}
	r := make([]int, len(a.roots))
	for i, v := range a.roots {
		r[i] = size(v)
	}
	return r
}

// Maximize saved operand words minus price per run. The continuation
// for a fixed arity competes only with the best previous prefix plus
// a new header. No loop up to the global width inside each row.
func chooseRuns(capacity []int, price int) ([]tapeRun, runPrefix) {
	type link struct{ start, arity int32 }
	trace := make([]link, len(capacity))
	width := 1
	for _, r := range capacity {
		width = max(width, r)
	}
	state := make([]runPrefix, width+1)
	var best runPrefix
	for i, r := range capacity {
		lo := 1
		if r == 0 {
			lo, r = 0, 1
		}
		fresh := best
		fresh.start = i
		fresh.runs++
		fresh.score -= int64(price)
		for k := lo; k <= r; k++ {
			v := fresh
			if u := state[k]; i > 0 && u.end == i && u.better(v) {
				v = u
			}
			v.end = i + 1
			if k == 0 {
				v.score++
			} else {
				v.score += int64(k - 1)
				v.expanded += k - 1
			}
			state[k] = v
			if k == lo || v.better(best) {
				best = v
				trace[i] = link{int32(v.start), int32(k)}
			}
		}
	}
	runs := make([]tapeRun, best.runs)
	end := len(capacity)
	for j := len(runs) - 1; j >= 0; j-- {
		l := trace[end-1]
		runs[j] = tapeRun{int32(end), l.arity}
		end = int(l.start)
	}
	return runs, best
}
