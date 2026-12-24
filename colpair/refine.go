package colpair

// A group splits only on receiving both a marked and an unmarked
// column. Keep one child at the old index and append the other with
// a link to that index. Reversing the log reconstructs the split tree.
type group struct {
	size, parent      int32
	first, next, hits int32
}

func (p *planner) refine(a matrix) {
	groups := make([]group, p.Active+1)
	links := make([]int32, a.k)
	groups[1].size = int32(p.Active)
	end := 2
	for j, s := range p.slot {
		if s < 0 {
			p.slot[j] = 1
		}
	}
	for size := len(p.head) - 1; size > 0; size-- {
		for i := int(p.head[size]) - 1; i >= 0; i = int(p.link[i]) - 1 {
			var touched int32
			for base := 0; base < a.k; base += a.span {
				for _, j := range a.chunk(i, base) {
					id := p.slot[j]
					g := &groups[id]
					if g.size == 1 {
						continue
					}
					if g.first == 0 {
						g.next, touched = touched, id
					}
					g.hits++
					links[j], g.first = g.first, int32(j+1)
				}
			}
			// Walk only the marked members of the touched groups.
			for id := touched; id != 0; id = groups[id].next {
				g := &groups[id]
				if g.hits < g.size {
					g.size -= g.hits
					groups[end] = group{size: g.hits, parent: id}
					for t := g.first; t != 0; t = links[t-1] {
						p.slot[t-1] = int32(end)
					}
					end++
				}
				g.first, g.hits = 0, 0
			}
		}
	}
	// At a leaf every pair has equal column support. Use first as a
	// one-based leftover column from this point on.
	for j, id := range p.slot {
		if id == 0 {
			continue
		}
		g := &groups[id]
		g.first = p.match(g.first-1, int32(j)) + 1
	}
	for id := end - 1; id > 1; id-- {
		if v := groups[id].first; v != 0 {
			g := &groups[groups[id].parent]
			g.first = p.match(g.first-1, v-1) + 1
		}
	}
	if v := groups[1].first; v != 0 {
		p.slot[v-1] = -1
	}
}
