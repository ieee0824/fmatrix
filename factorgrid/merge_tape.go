package factorgrid

import "unsafe"

// A MergeTape evaluates the same map as a MergeTree. Unlike a tree, its
// intermediate sums have permanent addresses. A tape records the operands
// in order and infers all destinations. It owns its data and can be reused
// after the source tree has been discarded.
type MergeTape struct {
	inputs, outputs int
	adds, revAdds   int
	reverse         bool
	layout          MergeTapeLayout
	products        []tapeProduct
	constants       []int64
	short           tapeLists[uint16]
	long            tapeLists[uint32]
	last            []uint64
	runs            []tapeRun
	groups          []tapeStage
}

type tapeIndex interface{ uint16 | uint32 }
type tapeLists[T tapeIndex] struct{ refs, lengths []T }

type MergeTapeMode uint8

const (
	// MergeBinaryTape retains all sums, with no length headers.
	MergeBinaryTape MergeTapeMode = iota
	// MergeFoldTape expands every sum that is read just once, even at an output.
	MergeFoldTape
	// MergeTrimTape also expands selected two-term sums that are read twice.
	// Each of these saves one index word and costs one additional addition
	// in either direction. This does not optimize the byte size of the whole plan.
	MergeTrimTape
	// MergeRunTape uses variable-length output runs of equal arity,
	// with the default price of four operand words per run.
	MergeRunTape
	// MergeStageTape also selects groups of equal-arity shared roots.
	// Default prices are six words per group and four per output run.
	MergeStageTape
)

// MergeTapeLayout describes the orientation in which the tree was compiled.
// References excludes the scaled leaves, whose operands are stored separately.
// For Trim, Extra is the size of an independent set of two-use, two-term
// expressions. Upper bounds the best possible saving, in index words,
// compared with Fold under whole-expression substitution. Equality certifies it.
type MergeTapeLayout struct {
	Mode                                        MergeTapeMode
	Named, References, Headers, IndexBits, Runs int
	Candidates, Edges, Extra, Upper             int
}

// Tape converts an already compiled tree. No access to the matrix is needed.
func (p *MergeTree) Tape(mode MergeTapeMode) (*MergeTape, error) {
	if mode == MergeStageTape {
		q, _, e := p.StageTape(0, 6, 4)
		return q, e
	}
	if mode == MergeRunTape {
		q, _, e := p.RunTape(0, 4)
		return q, e
	}
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || mode > MergeTrimTape {
		return nil, ErrShape
	}
	a := unpackTape(&p.program)
	z := MergeTapeLayout{Mode: mode}
	binary := mode == MergeBinaryTape
	for i := range a.gates {
		g := &a.gates[i]
		g.keep = binary || g.uses > 1
	}
	if mode == MergeTrimTape {
		a.trim(&z)
	}
	t := a.encode(binary, z.Extra)
	return p.packTape(&a, t, z), nil
}
func (p *MergeTree) packTape(a *tapeGraph, t tapeStream, z MergeTapeLayout) *MergeTape {
	z.Named = t.slots - 1 - a.inputs - len(a.products)
	z.Headers, z.References = len(t.lengths), len(t.refs)
	q := &MergeTape{inputs: a.inputs, outputs: len(a.roots), adds: p.program.adds + z.Extra,
		revAdds: p.program.revAdds + z.Extra, reverse: p.reverse, products: a.products,
		constants: make([]int64, len(p.program.constants))}
	copy(q.constants, p.program.constants)
	q.mark(t)
	z.IndexBits = 32
	if t.slots <= 1<<16 {
		z.IndexBits = 16
		for _, r := range t.lengths {
			if r >= 1<<16 {
				z.IndexBits = 32
				break
			}
		}
	}
	if z.IndexBits == 16 {
		pack := func(u []uint32) []uint16 {
			out := make([]uint16, len(u))
			for i, v := range u {
				out[i] = uint16(v)
			}
			return out
		}
		q.short = tapeLists[uint16]{pack(t.refs), pack(t.lengths)}
	} else {
		q.long = tapeLists[uint32]{t.refs, t.lengths}
	}
	q.layout = z
	return q
}

// For each nonzero address mark its last source occurrence. The transpose
// visits reads in reverse order, so this distinguishes assignment from addition.
// The forward interpreter reads no marks and does not mask its source indices.
func (p *MergeTape) mark(t tapeStream) {
	n := len(p.products)
	p.last = make([]uint64, (n+len(t.refs)+63)/64)
	seen := make([]bool, t.slots)
	note := func(i int, x uint32) {
		if !seen[x] {
			p.last[i/64] |= uint64(1) << uint(i%64)
			seen[x] = true
		}
	}
	seen[0] = true
	for i := len(t.refs) - 1; i >= 0; i-- {
		note(n+i, t.refs[i])
	}
	for i := n - 1; i >= 0; i-- {
		note(i, p.products[i].src)
	}
}

func (p *MergeTape) Rows() int {
	if p.reverse {
		return p.inputs
	}
	return p.outputs
}
func (p *MergeTape) Cols() int {
	if p.reverse {
		return p.outputs
	}
	return p.inputs
}
func (p *MergeTape) Layout() MergeTapeLayout { return p.layout }

// WorkLen is sufficient at any positive width.
func (p *MergeTape) WorkLen() int { return 1 + p.inputs + len(p.products) + p.layout.Named }

// WorkLenFor includes room to evaluate groups of four columns together.
// Giving Mul less space, down to WorkLen, selects the scalar interpreter.
func (p *MergeTape) WorkLenFor(width int) int {
	if width >= 4 {
		return 4 * p.WorkLen()
	}
	return p.WorkLen()
}

func (p *MergeTape) indexBytes() int {
	return (p.layout.References+p.layout.Headers)*(p.layout.IndexBits/8) + 8*(len(p.last)+len(p.products)+len(p.runs)) + 12*len(p.groups)
}
func (p *MergeTape) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.products)+cap(p.constants)+cap(p.last)+cap(p.runs)) + 12*uint64(cap(p.groups)) +
		2*uint64(cap(p.short.refs)+cap(p.short.lengths)) + 4*uint64(cap(p.long.refs)+cap(p.long.lengths))
}
func (p *MergeTape) Stats() Stats          { return p.stats(false) }
func (p *MergeTape) TransposeStats() Stats { return p.stats(true) }
func (p *MergeTape) stats(tr bool) Stats {
	adds := p.adds
	if tr != p.reverse {
		adds = p.revAdds
	}
	return Stats{CoreRows: p.Rows(), CoreCols: p.Cols(), Additions: adds, Multiplies: len(p.products), Coefficients: len(p.constants), IndexBytes: p.indexBytes()}
}
