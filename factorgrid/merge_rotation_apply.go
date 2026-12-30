package factorgrid

// Process one step from the chosen center outwards. Without the
// other side, reuse the old projection. Otherwise a two-sided old
// addition loses the number of physical users represented here.
func (a *rotationGrid) extend(i, j, cut, move int) {
	g := len(a.pairs)
	a.tmp, a.index = a.tmp[:0], a.index[:0]
	for h, p := range a.pairs {
		x, y := a.x.labels[i*g+h], a.y.labels[j*g+h]
		if x == 0 || y == 0 {
			a.answer[h] = max(x, y)
			continue
		}
		switch move {
		case rotateLeft:
			outer, inner := a.arena.split(x, cut)
			if outer == 0 {
				continue
			}
			if inner != 0 {
				a.arena.drop(x, p.weight)
			}
			x, y = outer, a.answer[h]
		case rotateRight:
			inner, outer := a.arena.split(y, cut)
			if outer == 0 {
				continue
			}
			if inner != 0 {
				a.arena.drop(y, p.weight)
			}
			x, y = a.answer[h], outer
		}
		a.index = append(a.index, h)
		a.tmp = append(a.tmp, rotationPair{x: x, y: y, weight: p.weight})
	}
	a.unique = a.arena.group(a.tmp, a.unique)
	base := a.arena.add(cut, a.unique)
	for i, p := range a.tmp {
		a.answer[a.index[i]] = base + p.class
	}
}

func (a *rotationGrid) apply(k int, nodes []rotationNode) (root, moves int) {
	a.answer = rotateSize(a.answer, len(a.pairs))
	q := len(a.y.nodes)
	path := a.x.keys[:0]
	i, j := 0, 0
	for a.cells[i*q+j].move != rotateCenter {
		path = append(path, i*q+j)
		if a.cells[i*q+j].move == rotateLeft {
			i++
		} else {
			j++
		}
	}
	nodes[k] = rotationNode{a.x.nodes[i], a.y.nodes[j]}
	a.extend(i, j, k, rotateCenter)
	root = k
	for h := len(path) - 1; h >= 0; h-- {
		t := path[h]
		i, j = t/q, t%q
		m := a.cells[t].move
		var c int
		if m == rotateLeft {
			c = a.x.nodes[i]
			nodes[c].right = root
		} else {
			c = a.y.nodes[j]
			nodes[c].left = root
		}
		a.extend(i, j, c, m)
		root = c
	}
	a.x.keys = path[:0]
	return root, len(path)
}
