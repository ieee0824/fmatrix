package factorgrid

// MergeTwoSide holds the left-hand classes of a binary inner-product
// tree. It owns its data. Each Evaluate independently classifies the
// supplied right-hand side and chooses how far to extend the tables.
type MergeTwoSide struct {
	m, d  int
	nodes []twoSideNode // root first, children after the parent
	roots []int         // physical output row -> root class
}

func (p *MergeTwoSide) Rows() int { return p.m }
func (p *MergeTwoSide) Cols() int { return p.d }

type twoSideNode struct {
	leaf, l, r int // leaf is an input coordinate, or -1 for a sum
	rows       []twoSideRow
	products   int // number of nonzero, non-identity coefficients
}

type twoSideRow struct {
	x, y, frequency int // child classes and number of physical rows
	coefficient     int64
}

type twoSideIndex struct {
	id, rep, freq []int // dense IDs, representative and size per class
}

func twoSidePair(x, y int) uint64 { return uint64(x)<<32 | uint64(y) }

func twoSideClasses(n int, key func(int) uint64) twoSideIndex {
	g := twoSideIndex{id: make([]int, n)}
	var previous uint64
	for k, i := range linearOrder(n, key) {
		v := key(i)
		if k == 0 || v != previous {
			g.rep = append(g.rep, i)
			g.freq = append(g.freq, 0)
			previous = v
		}
		j := len(g.rep) - 1
		g.id[i] = j
		g.freq[j]++
	}
	return g
}

// Bound all pair keys, price counters and individual arena indices,
// including on 32-bit targets. This is not a memory availability check.
const twoSideLimit = min(linearMax, maxBandInt/128)

func twoSideShape(m, d int) bool {
	return m > 0 && d > 0 && d <= maxBandInt/1024 && m <= twoSideLimit/d
}

func (n *twoSideNode) setCoefficient(i int, c int64) {
	n.rows[i].coefficient = c
	if c != 0 && c != 1 {
		n.products++
	}
}

// CompileMergeTwoSide builds a deterministic O(m*d) plan for row-major
// A, including zeros. Mode must be MergeBalanced or MergePrefix.
// For a different forward tree without zero entries use MergeTree.TwoSide.
func CompileMergeTwoSide(a []int64, m, d int, mode MergeMode) (*MergeTwoSide, error) {
	if !twoSideShape(m, d) || len(a) != m*d || (mode != MergeBalanced && mode != MergePrefix) {
		return nil, ErrShape
	}
	p := &MergeTwoSide{m: m, d: d, nodes: make([]twoSideNode, 2*d-1)}
	// Until expansion, l and r hold the half-open input interval.
	p.nodes[0].r = d
	next := 1
	for i := range p.nodes {
		n := &p.nodes[i]
		lo, hi := n.l, n.r
		if hi-lo == 1 {
			n.leaf = lo
			continue
		}
		k := lo + (hi-lo)/2
		if mode == MergePrefix {
			k = hi - 1
		}
		n.leaf, n.l, n.r = -1, next, next+1
		p.nodes[n.l] = twoSideNode{l: lo, r: k}
		p.nodes[n.r] = twoSideNode{l: k, r: hi}
		next += 2
	}
	ids := make([][]int, len(p.nodes))
	for i := len(p.nodes) - 1; i >= 0; i-- {
		n := &p.nodes[i]
		key := func(j int) uint64 {
			if n.leaf >= 0 {
				return uint64(a[j*d+n.leaf])
			}
			return twoSidePair(ids[n.l][j], ids[n.r][j])
		}
		g := twoSideClasses(m, key)
		ids[i] = g.id
		n.rows = make([]twoSideRow, len(g.rep))
		for j, rep := range g.rep {
			n.rows[j].frequency = g.freq[j]
			if n.leaf >= 0 {
				n.setCoefficient(j, a[rep*d+n.leaf])
			} else {
				n.rows[j].x, n.rows[j].y = ids[n.l][rep], ids[n.r][rep]
			}
		}
		if n.leaf < 0 {
			ids[n.l], ids[n.r] = nil, nil
		}
	}
	p.roots = ids[0]
	return p, nil
}

// TwoSide recovers the original forward tree directly from its shared
// expressions, without reading or expanding A. It returns ErrShape for
// a transposed program or if any zero coefficient elided an operand.
func (p *MergeTree) TwoSide() (*MergeTwoSide, error) {
	if p == nil || p.reverse || !twoSideShape(p.Rows(), p.Cols()) {
		return nil, ErrShape
	}
	a := unpackTape(&p.program)
	m, d := len(a.roots), a.inputs
	out := &MergeTwoSide{m: m, d: d, nodes: make([]twoSideNode, 2*d-1), roots: make([]int, m)}
	atoms := d + len(a.products)
	type location struct{ owner, row int }
	seen := make([]location, 1+atoms+len(a.gates))
	used := make([]bool, d)
	// Store the original wire in x until the owner is expanded.
	bind := func(i, w, count int) int {
		if w == 0 {
			return -1
		}
		n := &out.nodes[i]
		s := &seen[w]
		if s.owner == 0 {
			s.owner, s.row = i+1, len(n.rows)
			n.rows = append(n.rows, twoSideRow{x: w})
		}
		if s.owner != i+1 {
			return -1
		}
		n.rows[s.row].frequency += count
		return s.row
	}
	for i, w := range a.roots {
		out.roots[i] = bind(0, w, 1)
		if out.roots[i] < 0 {
			return nil, ErrShape
		}
	}
	next := 1
	for i := 0; i < next; i++ {
		n := &out.nodes[i]
		if n.rows[0].x <= atoms {
			for j, v := range n.rows {
				if v.x > atoms {
					return nil, ErrShape
				}
				k, c := v.x-1, int64(1)
				if v.x > d {
					h := a.products[v.x-d-1]
					k, c = int(h.src)-1, p.program.constants[h.coefficient]
				}
				if j == 0 {
					if used[k] {
						return nil, ErrShape
					}
					n.leaf, used[k] = k, true
				}
				if n.leaf != k {
					return nil, ErrShape
				}
				n.rows[j].x = 0
				n.setCoefficient(j, c)
			}
			continue
		}
		if next+2 > len(out.nodes) {
			return nil, ErrShape
		}
		n.leaf, n.l, n.r = -1, next, next+1
		next += 2
		for j, v := range n.rows {
			if v.x <= atoms {
				return nil, ErrShape
			}
			h := a.gates[v.x-atoms-1]
			x, y := bind(n.l, h.x, v.frequency), bind(n.r, h.y, v.frequency)
			if x < 0 || y < 0 {
				return nil, ErrShape
			}
			n.rows[j].x, n.rows[j].y = x, y
		}
	}
	if next != len(out.nodes) {
		return nil, ErrShape
	}
	return out, nil
}
