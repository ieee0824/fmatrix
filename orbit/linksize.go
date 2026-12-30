package orbit

// SizeBound gives lower bounds on the best Arithmetic price over all
// row partitions and all column trees with a prescribed number of links.
// Each field already includes the links. Basic <= RootLower <= Lower.
type SizeBound struct {
	Basic     int // largest group has size m, m-1, or at most m-2
	RootLower int // also charge incompatible root choices
	Lower     int // also test mutually exclusive classes of choices
}

// SizeBounds returns n lower bounds indexed by the number of nonroot
// edges. It discards all-zero rows, which can form a group at zero cost.
// Lower is exact for at most four nonzero rows. The minimum of Lower
// is valid when the link count is unspecified.
// To combine with LinkBounds take the larger bound at EACH link count
// before minimizing. Neither routine calls the other.
//
// With u distinct input rows the time is O(m*n*n + u*u*n), and the
// scratch space is O(m+n) words. See docs/ORBIT_LINKSIZE.md.
func SizeBounds(a []int64, m, n int, noSigns bool) ([]SizeBound, error) {
	return sizeBounds(a, m, n, noSigns, true)
}

// SizeBoundsLite skips the extra color-dependent spanning trees.
// Its Lower equals RootLower from SizeBounds at every link count.
func SizeBoundsLite(a []int64, m, n int, noSigns bool) ([]SizeBound, error) {
	return sizeBounds(a, m, n, noSigns, false)
}

func sizeBounds(a []int64, m, n int, noSigns, colors bool) ([]SizeBound, error) {
	w, err := prepare(a, m, n, nil, 0, Options{Search: Exact, NoSigns: noSigns})
	if err != nil {
		return nil, err
	}
	if n == 1 {
		// Only one edge. Group by its nonzero value.
		p := 2 * w.groupEdgeCost(0, 1, 1)
		return []SizeBound{{p, p, p}}, nil
	}
	rows := make([]int, 0, m)
	for i := range m {
		if rowCount(a[i*n:(i+1)*n], nil) != 0 {
			rows = append(rows, i)
		}
	}
	s := sizeMatrix{w, rows}
	return s.profile(colors), nil
}

// The compiler still sees the input rectangle. Row numbers for colors
// and omitted pairs are indices within active, in original input order.
type sizeMatrix struct {
	*compiler
	active []int
}

func (s *sizeMatrix) profile(colors bool) []SizeBound {
	m, n := len(s.active), s.n
	out := make([]SizeBound, n)
	if m == 0 {
		for k := range out {
			out[k] = SizeBound{k, k, k}
		}
		return out
	}
	// Untouched zero rows contribute nothing to the unshifted distance.
	plain := linkCurve(n, func(u, v int) int { return s.distance(u, v, true) }).price
	one := s.curve(sizeOne, -1).price
	if m <= 2 {
		for k := range out {
			v := k + 2*min(one[k], plain[k])
			out[k] = SizeBound{v, v, v}
		}
		return out
	}

	drop := s.curve(sizeDrop, -1)
	small := plain
	if m > 3 {
		small = s.curve(sizeSmall, -1).price
	}
	rowDrop, rowSmall := s.rowBounds(plain)
	rootDrop, conflicts := s.rootBounds(drop)
	for k := range out {
		d := max(drop.price[k], rowDrop[k])
		c := max(small[k], rowSmall[k])
		out[k].Basic = k + 2*min(one[k], d, c)
		rootDrop[k] = max(rootDrop[k], d)
		conflicts[k] = max(small[k]+conflicts[k], c)
		out[k].RootLower = k + 2*min(one[k], rootDrop[k], conflicts[k])
		out[k].Lower = out[k].RootLower
	}
	if colors {
		d := s.colorBounds(sizeDrop)
		c := plain
		if m > 3 {
			c = s.colorBounds(sizeSmall)
		}
		for k := range out {
			a := max(rootDrop[k], d[k])
			b := max(conflicts[k], c[k])
			out[k].Lower = k + 2*min(one[k], a, b)
		}
	}
	return out
}

type sizeBranch uint8

const (
	sizeOne sizeBranch = iota
	sizeDrop
	sizeSmall
)

// For four rows distinguish all singleton choices. With the three
// matchings in the small branch, this gives the exact optimum.
func (s *sizeMatrix) colors(branch sizeBranch) int {
	if branch == sizeDrop && len(s.active) == 4 {
		return 4
	}
	return 3
}

// Minimize over the single color shared by the entire tree. We cannot
// charge a penalty using a color chosen separately for each edge.
func (s *sizeMatrix) colorBounds(branch sizeBranch) []int {
	p := s.curve(branch, 0).price
	for color := 1; color < s.colors(branch); color++ {
		for k, cost := range s.curve(branch, color).price {
			p[k] = min(p[k], cost)
		}
	}
	return p
}

func (s *sizeMatrix) curve(branch sizeBranch, color int) linksProfile {
	return linkCurve(s.n, func(u, v int) int {
		best := s.price(u, v, 1, branch, color)
		if !s.opt.NoSigns && u != 0 && best > 0 {
			best = min(best, s.price(u, v, -1, branch, color))
		}
		return best
	})
}

func (s *sizeMatrix) price(u, v int, sign int64, branch sizeBranch, color int) int {
	m := len(s.active)
	e := s.histogram(u, v, sign, branch == sizeSmall && color >= 0)
	switch branch {
	case sizeOne:
		return e.one
	case sizeDrop:
		start, step := 0, 1
		if color >= 0 {
			start, step = color, s.colors(branch)
		}
		best := m
		for i := start; i < m; i += step {
			best = min(best, e.without(s.keys[i]))
		}
		return best
	default:
		cost := e.small
		for _, pair := range e.omitted[:e.requests] {
			if pair.color(m) != color {
				cost++
			}
		}
		return cost
	}
}

type sizeMode struct {
	winner uint64
	one    int
	unique bool
}

// Charge the row with value x separately. The old mode loses one vote
// exactly when the winning symbol is unique and that symbol is x.
func (m sizeMode) without(x uint64) int {
	cost := m.one - 1
	if x != 0 {
		cost++
	}
	if m.unique && x == m.winner {
		cost++
	}
	return cost
}

type sizeEdge struct {
	sizeMode
	small, requests int
	omitted         [2]sizePair
}

type sizePair struct{ a, b int }

func (r sizePair) color(m int) int {
	if m == 4 {
		// The pair containing row zero determines the matching.
		if r.a == 0 {
			return r.b - 1
		}
		return (6 - r.a - r.b) - 1
	}
	return (r.a + r.b) % 3
}

// Leave the actual differences in keys. The artificial extra zero votes
// for the mode only. A request is a nonzero class of size exactly m-2.
func (s *sizeMatrix) histogram(u, v int, sign int64, requests bool) sizeEdge {
	m := len(s.active)
	ids := s.modeIDs[:0]
	for i, row := range s.active {
		base := row * s.n
		s.keys[i] = uint64(s.at(base, v) - sign*s.at(base, u))
		if s.keys[i] != 0 {
			ids = append(ids, i)
		}
	}
	s.sort(ids)
	most := m - len(ids) + 1
	var e sizeEdge
	e.unique = true // Start with the zero symbol alone.
	for i := 0; i < len(ids); {
		key := s.keys[ids[i]]
		j := i + 1
		for j < len(ids) && s.keys[ids[j]] == key {
			j++
		}
		count := j - i
		if count > most {
			most, e.winner, e.unique = count, key, true
		} else if count == most {
			e.unique = false
		}
		if m >= 3 {
			e.small += 1 + (count-1)/(m-2)
		}
		if requests && m >= 4 && count == m-2 {
			// There are at most two such runs (only one for m>4).
			p := sizePair{a: -1}
			for row, x := range s.keys[:m] {
				if x != key {
					if p.a < 0 {
						p.a = row
					} else {
						p.b = row
						break
					}
				}
			}
			e.omitted[e.requests] = p
			e.requests++
		}
		i = j
	}
	e.one = m + 1 - most
	return e
}
