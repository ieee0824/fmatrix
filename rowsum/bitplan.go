package rowsum

import (
	"math"
	"math/bits"
)

// A subset decision survives exactly between the first and last rows
// that include it. All eligible subsets are also live there. Charge each
// definition exactly once, in its first row.
type bitStep struct {
	old    int
	added  []int
	chosen []int // complete selection at this row for each surviving mask
}
type bitWork struct {
	width  int
	states int64
	words  int
}

func (b inventory) selectWords(rows neighbours, p Prices, left *int64, stats *bitWork) (counts, []bool, bool) {
	previous := []counts{{}}
	steps := make([]bitStep, len(b.row))
	present := make([]int, len(b.sets))
	var live []int
	for y, ids := range b.row {
		boundary := len(live)
		for _, j := range ids {
			present[j] = y + 1
			if b.sets[j].first == y {
				live = append(live, j)
				stats.words++
			}
		}
		w := len(live)
		stats.width = max(stats.width, w)
		if w >= bits.UintSize-1 {
			return counts{}, nil, false
		}
		extent := 1 << w
		// Pay for the state table, reconstruction and all definition
		// charges. Reserve before allocating an exponential table.
		extra := int64(5 + 2*(w-boundary))
		if int64(extent) > *left/extra || extent > math.MaxInt/32 {
			return counts{}, nil, false
		}
		*left -= int64(extent) * extra
		stats.states += int64(extent)
		here, carry := 0, 0
		carryBit := make([]int, w)
		for i, j := range live {
			if !charge(left, int64(4*w+1)*int64(len(b.sets[j].terms))) {
				return counts{}, nil, false
			}
			if present[j] == y+1 {
				here |= 1 << i
			}
			if b.sets[j].last > y {
				carryBit[i] = 1 << carry
				carry++
			}
		}
		step := bitStep{boundary, append([]int(nil), live[boundary:]...), make([]int, 1<<carry)}
		t := b.table(live)
		current := make([]counts, len(step.chosen))
		for i := range current {
			current[i].adds = -1
		}
		project := make([]int, extent)
		old := len(previous) - 1
		rowCost := max(0, len(rows.at(y))-1)
		for m := range extent {
			if m != 0 {
				i := bits.TrailingZeros(uint(m))
				project[m] = project[m&(m-1)] | carryBit[i]
			}
			cost := previous[m&old]
			if cost.adds < 0 {
				continue
			}
			cost.adds += rowCost - t.saved[here&m]
			if cost.adds > len(rows.to) {
				continue
			}
			for rem := m &^ old; rem != 0; rem &= rem - 1 {
				i := bits.TrailingZeros(uint(rem))
				cost.adds += len(b.sets[live[i]].terms) - 1 - t.saved[t.inside[i]&m]
				cost.kept++
				if cost.adds > len(rows.to) {
					break
				}
			}
			// Skip redundant partial dictionaries that already exceed
			// the independent computation. This also bounds arithmetic.
			if cost.adds > len(rows.to) {
				continue
			}
			out := project[m]
			if current[out].adds < 0 || p.less(cost, current[out]) {
				current[out] = cost
				step.chosen[out] = m
			}
		}
		previous = current
		steps[y] = step
		next := live[:0]
		for i, j := range live {
			if carryBit[i] != 0 {
				next = append(next, j)
			}
		}
		live = next
	}
	result := make([]bool, len(b.sets))
	z := 0
	for i := len(steps) - 1; i >= 0; i-- {
		step := steps[i]
		m := step.chosen[z]
		for j, x := range step.added {
			result[x] = (m>>(step.old+j))&1 != 0
		}
		z = m & ((1 << step.old) - 1)
	}
	return previous[0], result, true
}

// Recover a disjoint cover from each local table. All proper
// subwords precede their first parent in the inventory. Marks are
// cleared by visiting only the current support, never every column.
func (b inventory) build(rows neighbours, k int, selected []bool) circuit {
	c := start(len(b.row), k)
	ref := make([]id, len(b.sets))
	marked := make([]bool, k)
	emit := func(terms []int, table coverTable, mask int) id {
		var x id
		for rest := table.which[mask]; rest != 0; rest &= rest - 1 {
			j := table.ids[bits.TrailingZeros(uint(rest))]
			x = c.add(x, ref[j])
			for _, a := range b.sets[j].terms {
				marked[a] = true
			}
		}
		for _, a := range terms {
			if !marked[a] {
				x = c.add(x, id(a+1))
			}
			marked[a] = false
		}
		return x
	}
	var used []int
	for y, ids := range b.row {
		used = used[:0]
		for _, j := range ids {
			if selected[j] {
				used = append(used, j)
			}
		}
		if len(used) == 0 {
			for _, a := range rows.at(y) {
				c.out[y] = c.add(c.out[y], id(a+1))
			}
			continue
		}
		t := b.table(used)
		for i, j := range used {
			w := b.sets[j]
			if w.first == y {
				ref[j] = emit(w.terms, t, t.inside[i])
			}
		}
		c.out[y] = emit(rows.at(y), t, (1<<len(used))-1)
	}
	return c
}
