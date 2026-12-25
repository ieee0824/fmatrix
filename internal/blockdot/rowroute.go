//go:build chainbench || armprobe

package blockdot

// RowRoute4 stores compressed differences and restores the product of
// each slab in topological order. It retains neither source operand.
type RowRoute4 struct {
	m, k, ring        int
	desc, order, data []uint32
	stats             RowRouteStats
}

type RowRouteStats struct {
	// Group and position counts. The dot includes both bytes per pair.
	Pairs, Short, Long, Wide, Links, Flipped int
	// A slab has either an implicit increasing or decreasing order, or
	// an explicit tree traversal. TreeWords excludes the traversal.
	Up, Down, Trees, TreeWords, TreePairs, Candidates int
}

func (q *RowRoute4) Stats() RowRouteStats { return q.stats }
func (q *RowRoute4) Bytes() int           { return 4 * (len(q.desc) + len(q.order) + len(q.data)) }
func (q *RowRoute4) WorkLen4() int        { return 4 * q.ring }
func (q *RowRoute4) Records() int         { return q.stats.Pairs }
func (q *RowRoute4) Groups() int          { return q.stats.Short }
func (q *RowRoute4) Checksum() uint32 {
	h := uint32(2166136261)
	for _, list := range [][]uint32{q.desc, q.order, q.data} {
		for _, v := range list {
			h = (h ^ v) * 16777619
		}
	}
	return h
}

// PackRowRoute4 keeps signed differences exact even when they do not
// fit in int8. The radius is in rows (0..15). Each row's direct edge
// is always available. Rows may be unaligned and k need not be even.
func PackRowRoute4(a []int8, m, k, radius, objective int) (*RowRoute4, error) {
	if !validShared(a, m, k) || m > 65535 || radius < 0 || radius > 15 || objective < RowRouteBytes || objective > RowRouteLocal {
		return nil, ErrShape
	}
	if objective == RowRouteStar {
		radius = 0
	}
	radius = min(radius, m-1)
	slabs := (k + 8191) / 8192
	q := &RowRoute4{m: m, k: k, desc: make([]uint32, m*slabs)}
	var s routeSearch
	if radius > 0 {
		s = routeSearch{nodes: make([]routeVertex, m), heap: make([]uint16, m), byPairs: objective == RowRouteHamming}
	}
	var modes [16]int
	total := 0
	for h := range slabs {
		p := routeSlab{a, k, 8192 * h, min(k, 8192*(h+1))}
		target := q.desc[h*m : (h+1)*m]
		var cost, tree routePrice
		if radius == 0 {
			for i := range m {
				cost.add(routeCompare(p.row(i), nil))
				target[i] = uint32(i) << 16
			}
			tree = cost
		} else {
			modes[h], cost, tree = s.choose(target, p, radius, objective != RowRouteLocal)
		}
		q.stats.Candidates += m + radius*m - radius*(radius+1)/2
		q.stats.TreeWords += tree.words
		q.stats.TreePairs += tree.pairs
		q.stats.Pairs += cost.pairs
		q.stats.Links += cost.links
		total += cost.words
		switch modes[h] {
		case routeTree:
			q.stats.Trees++
		case routeDown:
			q.stats.Down++
		default:
			q.stats.Up++
		}
	}
	q.order = make([]uint32, q.stats.Trees*m)
	q.data = make([]uint32, total-len(q.order))
	out, order := q.data, q.order
	for h := range slabs {
		p := routeSlab{a, k, 8192 * h, min(k, 8192*(h+1))}
		desc := q.desc[h*m : (h+1)*m]
		if modes[h] == routeTree {
			copy(order[:m], desc)
			order = order[m:]
			if slabs > 1 {
				q.ring = m
			}
		}
		for t, w := range desc {
			i, j := int(w>>16), int(w&65535)-1
			row, parent := p.row(i), p.row(j)
			e := routeMeasure(row, parent)
			q.stats.Short += e.near
			q.stats.Long += e.far
			q.stats.Wide += e.wide
			if e.flip {
				q.stats.Flipped++
			}
			tag := e.tag()
			// The first row always uses the zero root, leaving its
			// four parent bits available for the traversal mode.
			if t == 0 {
				if j >= 0 {
					panic("blockdot: non-root route start")
				}
				tag |= uint32(modes[h]) << 28
			} else if modes[h] != routeTree && j >= 0 {
				lag := max(i-j, j-i)
				tag |= uint32(lag) << 28
				if slabs > 1 {
					q.ring = max(q.ring, lag)
				}
			}
			desc[t] = tag
			e.emit(out[:e.words()], row, parent)
			out = out[e.words():]
		}
	}
	if len(out)+len(order) != 0 {
		panic("blockdot: route stream size")
	}
	return q, nil
}

// Mul4 accepts a fresh row-major right operand. All four lanes of a
// section's actual row product are restored before adding it to the
// output. A single slab reuses the output itself for parent values.
func (q *RowRoute4) Mul4(dst []int32, b []int8, work []uint32) error {
	if q == nil || q.m == 0 || len(dst) != 4*q.m || len(b) != 4*q.k || len(work) < q.WorkLen4() {
		return ErrShape
	}
	data, order := q.data, q.order
	for h := 0; h < len(q.desc)/q.m; h++ {
		desc := q.desc[h*q.m : (h+1)*q.m]
		mode := desc[0] >> 28
		rhs := b[4*8192*h : min(len(b), 4*8192*(h+1))]
		for t, tag := range desc {
			i, j := t, -1
			switch mode {
			case routeTree:
				i, j = int(order[t]>>16), int(order[t]&65535)-1
			case routeDown:
				i = q.m - 1 - t
				if lag := int(tag >> 28); t > 0 && lag != 0 {
					j = i + lag
				}
			default:
				if lag := int(tag >> 28); t > 0 && lag != 0 {
					j = i - lag
				}
			}
			var z [4]int32
			data = routeDot(&z, rhs, data, tag)
			if j >= 0 {
				if q.ring == 0 {
					v := dst[4*j : 4*j+4]
					for d := range z {
						z[d] += v[d]
					}
				} else {
					a := 4 * (j % q.ring)
					v := work[a : a+4]
					for d := range z {
						z[d] += int32(v[d])
					}
				}
			}
			if q.ring != 0 {
				a := 4 * (i % q.ring)
				v := work[a : a+4]
				for d := range z {
					v[d] = uint32(z[d])
				}
			}
			r := dst[4*i : 4*i+4]
			if h == 0 {
				copy(r, z[:])
			} else {
				for d := range z {
					r[d] += z[d]
				}
			}
		}
		if mode == routeTree {
			order = order[q.m:]
		}
	}
	return nil
}
