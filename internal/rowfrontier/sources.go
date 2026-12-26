package rowfrontier

import (
	"cmp"
	"slices"
)

// For each possible number q of arcs we need the maximum price sum of q
// distinct sources that can reach q distinct targets. Sort by source price
// and keep each source whose addition preserves a matching. Augmenting
// paths never remove any earlier source from the selected set.
type sources struct {
	out                  [][]int
	order, owner, target []int
	seen, from, queue    []int
	probes               int64
}

func newSources(n int) sources {
	s := sources{
		out: make([][]int, n), owner: make([]int, n), order: make([]int, n), target: make([]int, n),
		seen: make([]int, n), from: make([]int, n), queue: make([]int, 0, n),
	}
	for i := range n {
		s.order[i] = i
	}
	return s
}

// put uses a breadth-first augmenting path, favouring available targets
// before longer alternating paths. seen and from are indexed by target.
func (s *sources) put(start, stamp int) bool {
	s.queue = append(s.queue[:0], start)
	for i := 0; i < len(s.queue); i++ {
		u := s.queue[i]
		for _, v := range s.out[u] {
			s.probes++
			if s.seen[v] == stamp {
				continue
			}
			s.seen[v], s.from[v] = stamp, u
			if s.owner[v] == -1 {
				for {
					x := s.from[v]
					// Except at start, the former target led to x.
					previous := s.target[x]
					s.owner[v], s.target[x] = x, v
					if x == start {
						return true
					}
					v = previous
				}
			}
			s.queue = append(s.queue, s.owner[v])
		}
	}
	return false
}

// chosen is in order of acceptance: all its prefixes are optimal, even
// when some prices are zero or negative.
func (s *sources) choose(price []int64) []int {
	clear(s.seen)
	for i := range s.owner {
		s.owner[i], s.target[i] = -1, -1
	}
	slices.SortFunc(s.order, func(i, j int) int {
		if c := cmp.Compare(price[j], price[i]); c != 0 {
			return c
		}
		return cmp.Compare(i, j)
	})
	chosen := make([]int, 0, len(price))
	for i, u := range s.order {
		if len(s.out[u]) != 0 && s.put(u, i+1) {
			chosen = append(chosen, u)
		}
	}
	return chosen
}
