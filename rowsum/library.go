package rowsum

import (
	"math"
	"math/bits"
	"slices"
)

// Candidate IDs are increasing along strict containment. Equal sets
// across rows share a key (minimum atom, sorted suffix ID). Negative
// suffix IDs stand for single atoms and never become decisions.
type wordSet struct {
	terms              []int
	first, last, users int
}
type inventory struct {
	sets []wordSet
	row  [][]int
}
type collector struct {
	inventory
	names map[parts]int
	ids   []int
}

// Each list is sorted. A row may be observed through several of its
// intersections, so count incidences, not pairs of rows.
func (b *collector) observe(y int, row []int, left *int64) bool {
	if len(row) < 2 {
		return true
	}
	if len(row) >= bits.UintSize-1 {
		return false
	}
	n := 1 << len(row)
	if n > math.MaxInt/8 || !charge(left, int64(n)) {
		return false
	}
	if cap(b.ids) < n {
		b.ids = make([]int, n)
	} else {
		b.ids = b.ids[:n]
	}
	for mask := 1; mask < n; mask++ {
		x := row[bits.TrailingZeros(uint(mask))]
		rest := mask & (mask - 1)
		if rest == 0 {
			b.ids[mask] = -1 - x
			continue
		}
		suffix := b.ids[rest]
		key := parts{x, suffix}
		j, ok := b.names[key]
		if !ok {
			d := bits.OnesCount(uint(mask))
			if !charge(left, int64(d)) {
				return false
			}
			v := make([]int, d)
			v[0] = x
			if suffix < 0 {
				v[1] = -1 - suffix
			} else {
				copy(v[1:], b.sets[suffix].terms)
			}
			j = len(b.sets)
			b.sets = append(b.sets, wordSet{terms: v, first: y, last: -1})
			b.names[key] = j
		}
		b.ids[mask] = j
		e := &b.sets[j]
		if e.last != y {
			e.last = y
			e.users++
			b.row[y] = append(b.row[y], j)
		}
	}
	return true
}

// A reusable sum is present in an intersection with another row.
// For short, heavily repeated rows, scanning the row powerset once
// avoids enumerating the same subsets for every partner.
func collectWords(r, a neighbours, p Prices, left *int64) (inventory, bool) {
	m := len(r.offset) - 1
	if !charge(left, int64(m)+int64(len(r.to))) {
		return inventory{}, false
	}
	b := collector{inventory: inventory{row: make([][]int, m)}, names: make(map[parts]int)}
	meet := make([][]int, m)
	var row, touched []int
	for y := range m {
		row = append(row[:0], r.at(y)...)
		if len(row) < 2 {
			continue
		}
		slices.Sort(row)
		work := int64(0)
		for _, x := range row {
			work += int64(len(a.at(x)) - 1)
		}
		if len(row) < bits.UintSize-1 && int64(1)<<len(row) <= work {
			if !b.observe(y, row, left) {
				return inventory{}, false
			}
			continue
		}
		if !charge(left, work) {
			return inventory{}, false
		}
		touched = touched[:0]
		for _, x := range row {
			for _, z := range a.at(x) {
				if z == y {
					continue
				}
				if len(meet[z]) == 0 {
					touched = append(touched, z)
				}
				meet[z] = append(meet[z], x)
			}
		}
		for _, z := range touched {
			if !fitsMeeting(len(meet[z]), p, *left) || !b.observe(y, meet[z], left) {
				return inventory{}, false
			}
			meet[z] = meet[z][:0]
		}
	}
	// Expanding term j everywhere adds at most
	// (|j|-1)(users[j]-1) additions and removes one shared sum.
	// Its full rectangle has at most len(r.to) cells.
	for y, js := range b.row {
		out := js[:0]
		for _, j := range js {
			w := &b.sets[j]
			saving := (len(w.terms) - 1) * (w.users - 1)
			if uint64(saving)*uint64(p.Add) > uint64(p.Shared) {
				out = append(out, j)
			}
		}
		b.row[y] = out
	}
	return b.inventory, true
}

// Return whether the sorted supports intersect and whether x is
// contained in y. No interval-width or global-atom mask is needed.
func intersects(x, y []int) (overlap, contained bool) {
	match := 0
	for i, j := 0, 0; i < len(x) && j < len(y); {
		switch {
		case x[i] == y[j]:
			match++
			i++
			j++
		case x[i] < y[j]:
			i++
		default:
			j++
		}
	}
	return match > 0, match == len(x)
}

type coverTable struct {
	ids              []int
	conflict, inside []int
	saved, which     []int
}

// Any set of disjoint dictionary words inside a support replaces
// exactly sum(|word|-1) operands. One table suffices for the row and
// all definitions charged at this row, including nested definitions.
func (b inventory) table(ids []int) coverTable {
	w := len(ids)
	t := coverTable{ids: ids, conflict: make([]int, w), inside: make([]int, w), saved: make([]int, 1<<w), which: make([]int, 1<<w)}
	for i, u := range ids {
		for j, v := range ids {
			if i == j {
				continue
			}
			share, in := intersects(b.sets[u].terms, b.sets[v].terms)
			if share {
				t.conflict[i] |= 1 << j
			}
			if in {
				t.inside[j] |= 1 << i
			}
		}
	}
	for m := 1; m < len(t.saved); m++ {
		i := bits.TrailingZeros(uint(m))
		skip := m & (m - 1)
		take := skip &^ t.conflict[i]
		credit := len(b.sets[ids[i]].terms) - 1 + t.saved[take]
		if credit > t.saved[skip] {
			t.saved[m], t.which[m] = credit, t.which[take]|(1<<i)
		} else {
			t.saved[m], t.which[m] = t.saved[skip], t.which[skip]
		}
	}
	return t
}
