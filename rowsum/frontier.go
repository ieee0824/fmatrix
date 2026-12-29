package rowsum

import "encoding/binary"

type demandTrace struct {
	next  *demandTrace
	x     int
	split parts
	keep  bool
}
type demandState struct {
	key  string
	cost counts
	path *demandTrace
}

type demandWork struct {
	width, peak     int
	states, choices int64
}

// Process supports in reverse topological order. The frontier has one
// slot per unprocessed support with a possible parent already processed.
// Only new requests need slots. Original root counts are fixed and are
// added as the support leaves the frontier. If outputs alone force
// sharing, further requests cannot affect any decision or descendant.
func (d *demandGraph) minimize(p Prices, left *int64, w *demandWork) (counts, *demandTrace, bool) {
	limit := p.cap()
	first := d.inputs + 1
	slot := make([]int, len(d.nodes))
	var live []int
	activate := func(x int) {
		if x < first || slot[x-first] != 0 || d.nodes[x-first].copies >= limit {
			return
		}
		live = append(live, x)
		slot[x-first] = len(live)
	}
	current := []demandState{{}}
	var previous, buf []byte
	for j := len(d.nodes) - 1; j >= 0; j-- {
		x := first + j
		node := &d.nodes[j]
		position := slot[j] - 1
		if position >= 0 {
			// Move the last live slot into the hole.
			y := live[len(live)-1]
			slot[y-first] = position + 1
			live[position] = y
			live = live[:len(live)-1]
		}
		carried := len(live)
		for _, ab := range node.splits {
			activate(ab.a)
			activate(ab.b)
		}
		width := len(live)
		w.width = max(w.width, width)
		w.peak = max(w.peak, len(current))
		size := 4 * width
		if cap(buf) < size {
			buf = make([]byte, size)
		} else {
			buf = buf[:size]
		}
		var next []demandState
		where := make(map[string]int)
		for _, s := range current {
			if !charge(left, 1+int64(width)) {
				return counts{}, nil, false
			}
			previous = append(previous[:0], s.key...)
			w.states++
			requests := node.copies
			if position >= 0 {
				requests += binary.LittleEndian.Uint32(previous[4*position:])
				copy(previous[4*position:], previous[4*carried:])
			}
			copies := min(requests, limit)
			// Increase the two children's demands and consider this
			// prefix of decisions for the resulting frontier state.
			relax := func(ab parts, n uint32) bool {
				if !charge(left, 1+int64(width)) {
					return false
				}
				w.choices++
				copy(buf, previous[:4*carried])
				clear(buf[4*carried:])
				for _, y := range [2]int{ab.a, ab.b} {
					if y < first || d.nodes[y-first].copies >= limit {
						continue
					}
					at := buf[4*(slot[y-first]-1):]
					need := limit - d.nodes[y-first].copies
					v := binary.LittleEndian.Uint32(at)
					binary.LittleEndian.PutUint32(at, v+min(n, need-v))
				}
				cost := s.cost
				cost.adds += int(n)
				keep := n == 1 && copies > 1
				if keep {
					cost.kept++
				}
				z, ok := where[string(buf)]
				if !ok {
					z = len(next)
					key := string(buf)
					where[key] = z
					next = append(next, demandState{key: key})
				} else if !p.less(cost, next[z].cost) {
					return true
				}
				path := s.path
				if n > 0 {
					path = &demandTrace{next: path, x: x, split: ab, keep: keep}
				}
				next[z].cost, next[z].path = cost, path
				return true
			}
			if copies == 0 {
				if !relax(parts{}, 0) {
					return counts{}, nil, false
				}
				continue
			}
			for _, ab := range node.splits {
				if !relax(ab, 1) {
					return counts{}, nil, false
				}
				if copies > 1 && copies < limit && !relax(ab, copies) {
					return counts{}, nil, false
				}
			}
		}
		current = next
	}
	return current[0].cost, current[0].path, true
}

// A non-retained sum is recomputed at every use. A retained sum has
// one definition even if its demand exceeded the saturation threshold.
func (d *demandGraph) build(path *demandTrace) circuit {
	c := start(len(d.roots), d.inputs)
	first := d.inputs + 1
	choices := make([]*demandTrace, len(d.nodes))
	refs := make([]id, len(d.nodes))
	for q := path; q != nil; q = q.next {
		choices[q.x-first] = q
	}
	var emit func(int) id
	emit = func(x int) id {
		if x < first {
			return id(x)
		}
		j := x - first
		if refs[j] != 0 {
			return refs[j]
		}
		node := choices[j]
		a := emit(node.split.a)
		b := emit(node.split.b)
		v := c.add(a, b)
		if node.keep {
			refs[j] = v
		}
		return v
	}
	for y, x := range d.roots {
		c.out[y] = emit(x)
	}
	return c
}
