package factorgrid

const (
	rotateCenter = iota
	rotateLeft
	rotateRight
)

type rotationCell struct{ center, left, right, price, move int }
type rotationGrid struct {
	arena              rotationArena
	x, y               rotationAxis
	pairs, tmp, unique []rotationPair
	cells              []rotationCell
	index, answer      []int
}

// Each extra distinct far-side label and the possible absence of
// zero gives one prefix charge. Opening a near-side branch with both
// parts present absorbs the last charge only if all users took part.
func (a *rotationGrid) oriented(x, y *rotationAxis, transpose bool) {
	y.sort(&a.arena)
	g, n := len(a.pairs), len(y.nodes)
	step, stride := n, 1
	if transpose {
		step, stride = 1, len(x.nodes)
	}
	for i := range x.nodes {
		x.keys = x.keys[:0]
		open := i+1 < len(x.nodes)
		for rank, j := range y.order {
			u := x.labels[i*g+j]
			if u == 0 {
				continue
			}
			w := &a.arena.wires[u]
			if w.hits == 0 {
				x.keys = append(x.keys, j)
				w.until = y.zero[j]
			} else {
				w.until = min(w.until, y.zero[j])
				if t := y.tau.get(w.prev, rank); t > 0 {
					cell := &a.cells[i*step+(t-1)*stride]
					if !transpose {
						cell.center++
					}
					if open && x.labels[(i+1)*g+j] != u {
						if transpose {
							cell.right++
						} else {
							cell.left++
						}
					}
				}
			}
			w.hits += a.pairs[j].weight
			w.prev = rank
		}
		for _, j := range x.keys {
			u := x.labels[i*g+j]
			w := &a.arena.wires[u]
			if w.until > 0 {
				cell := &a.cells[i*step+(w.until-1)*stride]
				if !transpose {
					cell.center++
				}
				if open {
					inner := x.labels[(i+1)*g+j]
					if inner != u && (inner == 0 || w.hits < w.users) {
						if transpose {
							cell.right++
						} else {
							cell.left++
						}
					}
				}
			}
			w.hits = 0
		}
		for j := n - 2; j >= 0; j-- {
			off := i*step + j*stride
			p, q := &a.cells[off], &a.cells[off+stride]
			if transpose {
				p.right += q.right
			} else {
				p.left += q.left
				p.center += q.center
			}
		}
	}
}

func (a *rotationGrid) priceProjected() {
	clear(a.cells)
	a.oriented(&a.x, &a.y, false)
	a.oriented(&a.y, &a.x, true)
}

// The direct count is linear in the larger dimension for thin grids.
// It also gives a separate oracle for the projection calculation.
func (a *rotationGrid) priceDirect() {
	clear(a.cells)
	for i, x := range a.x.nodes {
		for j, y := range a.y.nodes {
			a.tmp = a.tmp[:0]
			for h, p := range a.pairs {
				u, v := a.x.labels[i*len(a.pairs)+h], a.y.labels[j*len(a.pairs)+h]
				if u != 0 && v != 0 {
					a.tmp = append(a.tmp, rotationPair{x: u, y: v, weight: p.weight})
				}
			}
			a.unique = a.arena.group(a.tmp, a.unique)
			z := &a.cells[i*len(a.y.nodes)+j]
			z.center = len(a.unique)
			for _, p := range a.unique {
				a.arena.wires[p.x].hits += p.weight
				a.arena.wires[p.y].hits += p.weight
			}
			for _, p := range a.unique {
				if i+1 < len(a.x.nodes) {
					outer, inner := a.arena.split(p.x, x)
					w := &a.arena.wires[p.x]
					if outer != 0 {
						z.left++
						if inner != 0 && w.hits == w.users {
							z.left--
						}
					}
					w.hits = 0
				}
				if j+1 < len(a.y.nodes) {
					inner, outer := a.arena.split(p.y, y)
					w := &a.arena.wires[p.y]
					if outer != 0 {
						z.right++
						if inner != 0 && w.hits == w.users {
							z.right--
						}
					}
					w.hits = 0
				}
			}
			for _, p := range a.unique {
				a.arena.wires[p.x].hits = 0
				a.arena.wires[p.y].hits = 0
			}
		}
	}
}

// Choose a minimum path from (0,0) to an arbitrary center. Keep the
// original connection on ties and prefer opening the left to the right.
func (a *rotationGrid) solve() {
	p, q := len(a.x.nodes), len(a.y.nodes)
	for i := p - 1; i >= 0; i-- {
		for j := q - 1; j >= 0; j-- {
			z := &a.cells[i*q+j]
			z.price, z.move = z.center, rotateCenter
			if i+1 < p {
				if v := z.left + a.cells[(i+1)*q+j].price; v < z.price {
					z.price, z.move = v, rotateLeft
				}
			}
			if j+1 < q {
				if v := z.right + a.cells[i*q+j+1].price; v < z.price {
					z.price, z.move = v, rotateRight
				}
			}
		}
	}
}
