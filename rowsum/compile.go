package rowsum

import (
	"errors"
	"math"
	"slices"
	"unsafe"
)

// Integer is a supported element of the fixed left matrix.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

var (
	ErrShape = errors.New("rowsum: invalid matrix shape or index limit exceeded")
	ErrWork  = errors.New("rowsum: insufficient workspace")
)

// Matrix is an immutable left factor. A packed instruction is a pair of
// earlier value IDs. Terminal instructions write results directly to
// output. A repeated output can also be a single ID. Only one stream
// and one terminal format are present in an instance.
type Matrix struct {
	rows, cols, inputs, body int
	inline                   bool
	columns                  []uint32
	values                   []int64
	code8                    []uint8
	code16                   []uint16
	code32                   []uint32
}

// Compile reads a positive m by k row-major left factor, searches for
// common formal sums, and packs a program independent of the right
// matrix. It retains no reference to a. See Stats.Optimal for the
// scope of the optimality certificate.
func Compile[T Integer](a []T, m, k int, opt Options) (*Matrix, Stats, error) {
	p, s, c, err := prepareGraph(a, m, k, opt)
	if err != nil || s.Nonzeros == 0 {
		return p, s, err
	}
	if err := p.pack(c); err != nil {
		return nil, Stats{}, err
	}
	return p, s, nil
}

func prepareGraph[T Integer](a []T, m, k int, opt Options) (*Matrix, Stats, circuit, error) {
	p, s, g, err := indexAtoms(a, m, k)
	if err != nil || s.Nonzeros == 0 {
		return p, s, circuit{}, err
	}
	c := standard(g, &s, opt)
	return p, s, c, nil
}

func indexAtoms[T Integer](a []T, m, k int) (*Matrix, Stats, relation, error) {
	var s Stats
	const maxIndex = uint64(math.MaxUint32)
	if m <= 0 || k <= 0 || len(a)/m != k || len(a)%m != 0 || uint64(m) > maxIndex/2 || uint64(k) > maxIndex {
		return nil, s, relation{}, ErrShape
	}
	s.Rows, s.Cols = m, k
	for i := range m {
		prev := s.Nonzeros
		for _, x := range a[i*k : (i+1)*k] {
			if x != 0 {
				s.Nonzeros++
			}
		}
		if prev != s.Nonzeros {
			s.ActiveRows++
		}
	}
	// Two directed links per incidence. Sums and sources use 32-bit IDs.
	if uint64(s.Nonzeros) > min(maxIndex/2-1, uint64(math.MaxInt)/2-1) ||
		m > math.MaxInt-s.Nonzeros {
		return nil, Stats{}, relation{}, ErrShape
	}
	p := &Matrix{rows: m, cols: k}
	if s.Nonzeros == 0 {
		return p, s, relation{}, nil
	}
	s.DirectAdditions = s.Nonzeros - s.ActiveRows
	g := relation{rows: m, edges: make([]edge, 0, s.Nonzeros)}
	ids := make(map[T]int)
	identity, unit := true, true
	for j := range k {
		clear(ids)
		for i := range m {
			x := a[i*k+j]
			if x == 0 {
				continue
			}
			col, ok := ids[x]
			if !ok {
				col = g.cols
				g.cols++
				ids[x] = col
				identity = identity && col == j
				p.columns = append(p.columns, uint32(j))
				p.values = append(p.values, int64(x))
				if x != 1 {
					s.Multiplies++
					unit = false
				}
			}
			g.edges = append(g.edges, edge{i, col})
		}
	}
	if identity && g.cols == k {
		p.columns = nil
	} else {
		p.columns = slices.Clone(p.columns)
	}
	if unit {
		p.values = nil
	} else {
		p.values = slices.Clone(p.values)
	}
	s.Atoms = g.cols
	return p, s, g, nil
}

func standard(g relation, s *Stats, opt Options) circuit {
	if opt.WedgeBudget == 0 {
		opt.WedgeBudget = 16 * int64(s.Nonzeros)
	}
	builder := planner{opt, s}
	c := builder.solve(g, true)
	s.Additions = len(c.sums)
	s.LowerBound = c.lower
	return c
}

type word interface{ uint8 | uint16 | uint32 }

func width(i int) int {
	if i <= math.MaxUint8 {
		return 1
	}
	if i <= math.MaxUint16 {
		return 2
	}
	return 4
}

func (p *Matrix) pack(c circuit) error {
	p.inputs = c.inputs
	// A gate used only by one terminal can disappear from the body.
	// Count both representations, including a possible change of ID width.
	all := c.inputs + len(c.sums)
	used := make([]uint8, all+1)
	for _, e := range c.sums {
		used[e.a] = 2
		used[e.b] = 2
	}
	leaf := 0
	for _, x := range c.out {
		if int(x) <= c.inputs {
			continue
		}
		switch used[x] {
		case 0:
			used[x] = 1
			leaf++
		case 1:
			used[x] = 2
			leaf--
		}
	}
	fullSize := 2*uint64(len(c.sums)) + uint64(p.rows)
	compact := 2 * (uint64(len(c.sums)-leaf) + uint64(p.rows))
	p.body = len(c.sums)
	n := fullSize
	if compact*uint64(width(all-leaf)) <= fullSize*uint64(width(all)) {
		p.body -= leaf
		p.inline = true
		n = compact
	}
	w := width(p.body + p.inputs)
	if n > uint64(math.MaxInt)/uint64(w) {
		return ErrShape
	}
	switch w {
	case 1:
		p.code8 = encode[uint8](c, used, p.inline, int(n))
	case 2:
		p.code16 = encode[uint16](c, used, p.inline, int(n))
	default:
		p.code32 = encode[uint32](c, used, p.inline, int(n))
	}
	return nil
}

func encode[T word](c circuit, used []uint8, inline bool, n int) []T {
	out := make([]T, 0, n)
	names := make([]T, len(used))
	for i := 1; i <= c.inputs; i++ {
		names[i] = T(i)
	}
	live := c.inputs
	for j, e := range c.sums {
		idx := c.inputs + 1 + j
		if inline && used[idx] == 1 {
			continue
		}
		live++
		names[idx] = T(live)
		out = append(out, names[e.a], names[e.b])
	}
	for _, x := range c.out {
		if !inline {
			out = append(out, names[x])
			continue
		}
		if int(x) > c.inputs && used[x] == 1 {
			e := c.sums[int(x)-c.inputs-1]
			out = append(out, names[e.a], names[e.b])
		} else {
			out = append(out, names[x], 0)
		}
	}
	return out
}

// PayloadBytes counts used array contents. It excludes fixed Go object
// headers, spare capacity, planning memory, workspace, RHS and output.
func (p *Matrix) PayloadBytes() uint64 {
	return 4*uint64(len(p.columns)) + 8*uint64(len(p.values)) +
		uint64(len(p.code8)) + 2*uint64(len(p.code16)) + 4*uint64(len(p.code32))
}

// RetainedBytes includes the Matrix descriptor and capacities of all
// retained arrays. It excludes allocator rounding, GC bookkeeping,
// workspace, inputs and outputs.
func (p *Matrix) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 4*uint64(cap(p.columns)) + 8*uint64(cap(p.values)) +
		uint64(cap(p.code8)) + 2*uint64(cap(p.code16)) + 4*uint64(cap(p.code32))
}
