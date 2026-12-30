package factorgrid

// Only the boundaries next to a merged pair can change. Every
// candidate at a surviving boundary can only get more expensive
// as the intervals grow, even when some coefficients are zero.
// Buckets therefore need only a single increasing scan.
type mergeQueue struct {
	first, next, prev, price []int
	cursor                   int
}

func newMergeQueue(leaves, outputs int) mergeQueue {
	return mergeQueue{make([]int, outputs+1), make([]int, leaves), make([]int, leaves), make([]int, leaves), 0}
}
func (q *mergeQueue) insert(t, price int) {
	h := q.first[price]
	q.price[t], q.prev[t], q.next[t] = price, 0, h
	if h != 0 {
		q.prev[h] = t
	}
	q.first[price] = t
}
func (q *mergeQueue) remove(t int) {
	before, after := q.prev[t], q.next[t]
	if before > 0 {
		q.next[before] = after
	} else {
		q.first[q.price[t]] = after
	}
	if after > 0 {
		q.prev[after] = before
	}
}
func (q *mergeQueue) cheapest() int {
	for q.first[q.cursor] == 0 {
		q.cursor++
	}
	t := q.first[q.cursor]
	q.remove(t)
	return t
}

// Adjacent groups refer to the starting physical column of each
// block. A frontier boundary and its right block use the same ID.
// Zero is never a boundary. The first block always starts at zero.
func (b *mergeBuild) greedy() (mergeBlock, int) {
	d := b.leaves
	groups := make([]mergeBlock, d)
	left, right := make([]int, d), make([]int, d)
	q := newMergeQueue(d, b.outputs)
	buf := make([]int, b.outputs)
	price := func(t int) int {
		count := 0
		copy(buf, groups[left[t]].id)
		b.zip.combine(buf, groups[t].id, func(_, _, x, y int) {
			if x != 0 && y != 0 {
				count++
			}
		})
		return count
	}
	for i := range groups {
		left[i], right[i] = i-1, i+1
		groups[i] = b.leaf(i)
		if b.full {
			return mergeBlock{}, 0
		}
		if i != 0 {
			q.insert(i, price(i))
		}
	}
	// The largest price, third largest, etc. bound every ordered
	// tree's additions from below when all entries are nonzero.
	lower := 0
	for remaining := d - 1; remaining > 0; remaining-- {
		t := q.cheapest()
		if remaining%2 != 0 {
			lower += q.price[t]
		}
		i, j := left[t], right[t]
		if i > 0 {
			q.remove(i)
		}
		if j < d {
			q.remove(j)
		}
		groups[i] = b.join(groups[i], groups[t])
		if b.full {
			return mergeBlock{}, 0
		}
		right[i] = j
		if j < d {
			left[j] = i
			q.insert(j, price(j))
		}
		if i > 0 {
			q.insert(i, price(i))
		}
	}
	return groups[0], lower
}

// GreedyBound returns a lower bound on the minimum additions for
// the ordered tree in the chosen orientation. It is available only
// for a greedy construction with no zero entries. For ByRows, the
// bound includes the constant cost change on reversing the program.
func (p *MergeTree) GreedyBound() (int, bool) {
	if p == nil || !p.certified {
		return 0, false
	}
	x := p.lower
	if p.reverse {
		x += p.program.revAdds - p.program.adds
	}
	return max(x, 0), true
}
