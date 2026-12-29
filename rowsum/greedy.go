package rowsum

// A candidate links two inputs of a single orientation. Its support
// only decreases. Maintain buckets indexed by the current support size
// so that the largest available pair can be found in amortized O(1).
type candidate struct {
	a, b        int
	head, count int
	prev, next  int
}

type buckets struct {
	heads []int
	pairs []candidate
}

func (q buckets) link(i int) {
	p := &q.pairs[i]
	p.prev, p.next = 0, q.heads[p.count]
	if p.next != 0 {
		q.pairs[p.next].prev = i
	}
	q.heads[p.count] = i
}
func (q buckets) consume(i int) {
	p := &q.pairs[i]
	if p.count >= 2 {
		if p.prev == 0 {
			q.heads[p.count] = p.next
		} else {
			q.pairs[p.prev].next = p.next
		}
		if p.next != 0 {
			q.pairs[p.next].prev = p.prev
		}
	}
	p.count--
	if p.count >= 2 {
		q.link(i)
	}
}

// For t>=j, at least one of any j occurrences of a pair has
// disappeared by the end of these steps. The components of hit count
// the cells consumed by steps of size at least 2, ..., 7.
type hitCounts [6]int64

func (hit hitCounts) bound() int {
	a, b, c, d := hit[0], hit[1], hit[2], hit[3]
	weighted := (90*a + 30*b + 15*c + 9*d + 6*hit[4] + 4*hit[5]) / 70
	return int(min(a+b, 95*a/48, 5*a/3+d, (25*a+12*c)/15, weighted))
}

func sortedPair(a, b int) edge {
	if a > b {
		a, b = b, a
	}
	return edge{a, b}
}

// Output r is given by sources.at(r). A slot is one incidence, not an
// entire input. Claiming a slot invalidates every still-live pair
// containing it at this output, but leaves all other outputs alone.
func greedy(sources neighbours, k int) (circuit, hitCounts) {
	m := len(sources.offset) - 1
	c := start(m, k)
	type occurrence struct{ row, i, j, next int }
	var uses []occurrence
	q := buckets{heads: make([]int, m+1), pairs: make([]candidate, 1)}
	ids := make(map[edge]int)
	size := 0
	for r := range m {
		l, h := sources.offset[r], sources.offset[r+1]
		for i := l; i < h; i++ {
			for j := i + 1; j < h; j++ {
				key := sortedPair(sources.to[i], sources.to[j])
				at, ok := ids[key]
				if !ok {
					at = len(q.pairs)
					ids[key] = at
					q.pairs = append(q.pairs, candidate{a: key.row, b: key.col})
				}
				p := &q.pairs[at]
				uses = append(uses, occurrence{r, i, j, p.head})
				p.head = len(uses)
				p.count++
				size = max(size, p.count)
			}
		}
	}
	for i := len(q.pairs) - 1; i >= 1; i-- {
		if q.pairs[i].count >= 2 {
			q.link(i)
		}
	}
	taken := make([]bool, len(sources.to))
	claim := func(r, i int) {
		taken[i] = true
		for j := sources.offset[r]; j < sources.offset[r+1]; j++ {
			if !taken[j] {
				q.consume(ids[sortedPair(sources.to[i], sources.to[j])])
			}
		}
	}
	var hit hitCounts
	for size >= 2 {
		at := q.heads[size]
		if at == 0 {
			size--
			continue
		}
		p := q.pairs[at]
		name := c.add(id(p.a+1), id(p.b+1))
		for j := 2; j <= min(size, 7); j++ {
			hit[j-2] += int64(size) * 2
		}
		for h := p.head; h > 0; h = uses[h-1].next {
			u := uses[h-1]
			if taken[u.i] || taken[u.j] {
				continue
			}
			claim(u.row, u.i)
			claim(u.row, u.j)
			c.out[u.row] = c.add(c.out[u.row], name)
		}
	}
	direct := 0
	for r := range m {
		direct += max(0, len(sources.at(r))-1)
		for i := sources.offset[r]; i < sources.offset[r+1]; i++ {
			if !taken[i] {
				c.out[r] = c.add(c.out[r], id(sources.to[i]+1))
			}
		}
	}
	c.lower = max(0, direct-hit.bound())
	return c, hit
}
