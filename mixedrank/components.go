package mixedrank

import "encoding/binary"

// Components are obtained from the fundamental circuits relative to
// one basis. A nonbasis vector only uses pivots of its own component.
// Thus, for any subset of this bundle, the ranks of the restrictions
// add, even though the multiplication costs need not add.
type partition []int

func (p partition) find(i int) int {
	r := i
	for p[r] >= 0 {
		r = p[r]
	}
	for i != r {
		j := p[i]
		p[i] = r
		i = j
	}
	return r
}
func (p partition) join(i, j int) {
	i, j = p.find(i), p.find(j)
	if i == j {
		return
	}
	if p[i] > p[j] {
		i, j = j, i
	}
	p[i] += p[j]
	p[j] = i
}

type component struct {
	rank, k, node int
	parallel      bool
}

// Every scalar multiple of a given nonzero vector has the same
// normalized key. Exact string equality, not a hash alone, is used.
func normalize(v []uint16, key []byte) bool {
	for _, x := range v {
		if x == 0 {
			continue
		}
		z := inverse(x)
		for j, y := range v {
			binary.LittleEndian.PutUint16(key[2*j:], mult(y, z))
		}
		return true
	}
	return false
}

// profile uses the entire collection twice: once for its uniform
// upper bound, and once to separate the components for a lower bound.
func (s side) profile(lower, upper *tariff) { s.inspect(lower, upper, nil) }
func (s side) inspect(lower, upper *tariff, trace *[]partList) {
	v, c := make([]uint16, s.dim), make([]uint16, s.dim)
	parent := make(partition, s.other)
	parallel := make([]bool, s.other)
	parts := make([]component, s.other)
	seen := make(map[string]bool)
	key := make([]byte, 2*s.dim)
	for i := range s.count {
		u, t := i/s.span, i%s.span
		var b basis
		clear(seen)
		clear(parallel)
		clear(parts)
		for j := range parent {
			parent[j] = -1
		}

		for j := range s.other {
			e := s.block(u, j)
			s.get(e, t, v)
			if lower != nil && normalize(v, key) {
				if seen[string(key)] {
					parallel[j] = true
				} else {
					seen[string(key)] = true
				}
			}
			if at := b.reduce(v, c); at >= 0 {
				b = b.insert(v, c, at, j)
			} else {
				for h, z := range b {
					if c[h] != 0 {
						parent.join(j, z.id)
					}
				}
			}
		}
		for _, z := range b {
			parts[parent.find(z.id)].rank++
		}
		for j, x := range parallel {
			if x {
				parts[parent.find(j)].parallel = true
			}
		}
		for j, n := range parent {
			if n >= 0 {
				continue
			}
			comp := &parts[j]
			// Any k vectors are independent. A connected nullity-one
			// component is a single circuit, with no coloops.
			switch {
			case comp.rank >= -n-1:
				comp.k = comp.rank
			case comp.parallel:
				comp.k = 1
			default:
				comp.k = min(2, comp.rank)
			}
			if lower != nil && comp.k != -n {
				comp.node = lower.setup(s.row, s.dim, comp.k)
			}
		}
		if trace != nil {
			*trace = append(*trace, s.record(u, t, parts, parent))
		}
		r := len(b)
		star := -1
		if upper != nil && r != s.other {
			star = upper.setup(s.row, s.dim, r)
		}
		for j := range s.other {
			e := s.block(u, j)
			if upper != nil {
				if r == s.other {
					upper.fixed(s.row, e, s.dim)
				} else {
					upper.add(s.row, e, star, s.dim, r)
				}
			}
			if lower == nil {
				continue
			}
			root := parent.find(j)
			comp := parts[root]
			if comp.k == -parent[root] {
				lower.fixed(s.row, e, s.dim)
			} else {
				lower.add(s.row, e, comp.node, s.dim, comp.k)
			}
		}
	}
}

// ComponentCut minimizes the component lower bound with one cut.
// It returns a candidate split and a bound on the number of multiplies
// (each pivot is dense, interpolation zeros are skipped). Compile the
// split using Compile, then compare Sparse().Multiplies() to this bound
// to test optimality over every split and pivot choice over the field.
func ComponentCut(a []uint16, d Shape) (Split, int, error) {
	g, err := field(a, d)
	if err != nil {
		return Split{}, 0, err
	}
	low := newTariff(g.nr * g.nc)
	for _, row := range []bool{true, false} {
		g.side(row).profile(&low, nil)
	}
	mask, lb := low.solve()
	split, _ := g.certify(mask)
	return split, max(lb, g.lower(split.Witness)), nil
}
