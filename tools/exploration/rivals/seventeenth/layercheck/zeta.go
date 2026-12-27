package main

// Valid heights only. A move sends mass down one step in one coordinate.
// Buckets decrease in height; coordinates have the same order in each bucket.
type arc struct{ from, to int }
type lattice struct {
	states []vector
	index  map[vector]int
	moves  [][]arc
	red    []vector
}

// cap[x] is the largest old distance to x. The enumeration enforces all
// pairwise constraints, not just those on a chosen spanning tree.
func makeLattice(red []vector, cap vector) lattice {
	r := len(red)
	hi := uint8(0)
	for _, v := range cap {
		hi = max(hi, v)
	}
	l := lattice{index: map[vector]int{}, moves: make([][]arc, int(hi)*r), red: red}
	var generate func(vector, int)
	generate = func(v vector, x int) {
		if x == r {
			l.index[v] = len(l.states)
			l.states = append(l.states, v)
			return
		}
		lo, top := 1, int(cap[x])
		for u := 0; u < x; u++ {
			lo = max(lo, int(v[u])-int(red[u][x]))
			top = min(top, int(v[u])+int(red[u][x]))
		}
		for y := lo; y <= top; y++ {
			v[x] = uint8(y)
			generate(v, x+1)
		}
	}
	generate(vector{}, 0)
	for i, v := range l.states {
		for x := range r {
			if v[x] == 1 {
				continue
			}
			w := v
			w[x]--
			if j, ok := l.index[w]; ok {
				bucket := int(hi-v[x])*r + x
				l.moves[bucket] = append(l.moves[bucket], arc{i, j})
			}
		}
	}
	return l
}

func (l lattice) project(v vector) vector {
	b := v
	for u, row := range l.red {
		for x := range l.red {
			b[x] = min(b[x], v[u]+row[x])
		}
	}
	return b
}

// Keep exact counts, so all entries can be checked, including those >=r.
func (l lattice) sum(cols []vector) []int {
	f := make([]int, len(l.states))
	for _, v := range cols {
		i, ok := l.index[l.project(v)]
		if !ok {
			panic("invalid projection")
		}
		f[i]++
	}
	for _, moves := range l.moves {
		for _, edge := range moves {
			f[edge.to] += f[edge.from]
		}
	}
	for i, v := range l.states {
		if f[i] != above(cols, v) {
			panic("wrong upper sum")
		}
	}
	return f
}

func zeta(g, k profile) (bool, int) {
	var cap vector
	for _, v := range g.blue {
		for x, h := range v {
			cap[x] = max(cap[x], h)
		}
	}
	for _, v := range k.blue {
		if !covers(cap, v) {
			return false, 0
		}
	}
	l := makeLattice(k.red, cap)
	old, newer := l.sum(g.blue), l.sum(k.blue)
	for i, h := range old {
		if h < min(len(g.red), newer[i]) {
			return false, len(l.states)
		}
	}
	return true, len(l.states)
}
