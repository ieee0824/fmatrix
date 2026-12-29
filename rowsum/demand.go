package rowsum

import (
	"math"
	"math/bits"
	"slices"
)

// Prices are unsigned integer weights. Add must be positive. Equal
// weights minimize operand references. Ties prefer fewer shared sums.
type Prices struct{ Add, Shared uint32 }

type counts struct{ adds, kept int }

func (p Prices) total(c counts) uint64 {
	return uint64(p.Add)*uint64(c.adds) + uint64(p.Shared)*uint64(c.kept)
}

func (p Prices) less(a, b counts) bool {
	x, y := p.total(a), p.total(b)
	if x == y {
		return a.kept < b.kept
	}
	return x < y
}

// Equality is not enough: at price 1 two requests can either share
// or make two copies. The second alternative wins our tie-break.
func (p Prices) cap() uint32 {
	return uint32(min(uint64(p.Shared)/uint64(p.Add)+2, uint64(^uint32(0))))
}

func charge(left *int64, x int64) bool {
	if *left < x {
		return false
	}
	*left -= x
	return true
}

type parts struct{ a, b int }
type target struct {
	copies uint32
	splits []parts
}
type demandGraph struct {
	inputs int
	roots  []int
	nodes  []target
}

// Intern all nonsingleton subsets of the requested sums. A subset is
// represented by its first atom and the ID of the sorted suffix. No
// bit mask or table is indexed by the global number of atoms.
func demandSets(rows neighbours, k int, left *int64) (demandGraph, bool) {
	m := len(rows.offset) - 1
	if !charge(left, int64(m)+int64(k)+int64(len(rows.to))) {
		return demandGraph{}, false
	}
	d := demandGraph{inputs: k, roots: make([]int, m)}
	initial := *left
	names := make(map[parts]int)
	var ids, terms []int
	for y := range m {
		row := rows.at(y)
		if len(row) == 0 {
			continue
		}
		if len(row) == 1 {
			d.roots[y] = 1 + row[0]
			continue
		}
		if !fitsSplits(len(row), initial) || len(row) >= bits.UintSize-1 {
			return demandGraph{}, false
		}
		masks := 1 << len(row)
		if masks > math.MaxInt/8 || !charge(left, int64(masks)) {
			return demandGraph{}, false
		}
		terms = append(terms[:0], row...)
		slices.Sort(terms)
		if cap(ids) < masks {
			ids = make([]int, masks)
		} else {
			ids = ids[:masks]
		}
		for set := 1; set < masks; set++ {
			head := 1 + terms[bits.TrailingZeros(uint(set))]
			rest := set & (set - 1)
			if rest == 0 {
				ids[set] = head
				continue
			}
			key := parts{head, ids[rest]}
			if x := names[key]; x != 0 {
				ids[set] = x
				continue
			}
			n := (1 << (bits.OnesCount(uint(set)) - 1)) - 1
			if !charge(left, int64(n)) {
				return demandGraph{}, false
			}
			t := target{splits: make([]parts, 0, n)}
			for a := (set - 1) & set; a > set/2; a = (a - 1) & set {
				t.splits = append(t.splits, parts{ids[a], ids[set^a]})
			}
			d.nodes = append(d.nodes, t)
			x := k + len(d.nodes)
			ids[set] = x
			names[key] = x
		}
		x := ids[masks-1]
		d.roots[y] = x
		d.nodes[x-k-1].copies++
	}
	return d, true
}

func tally(c circuit) counts {
	v := counts{adds: len(c.sums)}
	uses := make([]uint8, len(c.sums))
	add := func(x id) {
		j := int(x) - c.inputs - 1
		if j < 0 || uses[j] == 2 {
			return
		}
		uses[j]++
		if uses[j] == 2 {
			v.kept++
		}
	}
	for _, e := range c.sums {
		add(e.a)
		add(e.b)
	}
	for _, x := range c.out {
		add(x)
	}
	return v
}
