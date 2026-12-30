package factorgrid

import (
	"math/bits"
	"unsafe"
)

// MergeFirst evaluates each shared sum inside the first output that
// needs it. Subsequent uses refer to compacted live positions. Every
// arithmetic expression is still evaluated exactly once. See MERGE_FIRST.md.
type MergeFirst struct {
	inputs, outputs int
	reverse         bool
	adds, revAdds   int
	layout          MergeFirstLayout
	products        []tapeProduct
	constants       []int64
	code, ids, move []byte
	radius          int
}

// MergeFirstLayout counts in the direction of construction. Atoms
// includes raw input occurrences and one evaluation per scaled product.
// Reuses counts reads of saved sums and products, including the Tail
// occurrences which need no explicit index. Live is the largest number
// of saved values across output boundaries. Peak includes pending sums
// and one local accumulator, so it equals Live+1 for a nonzero matrix.
// Leaves is the largest number of leaf reads in an output.
type MergeFirstLayout struct {
	Shared, SharedProducts, Live, Peak, Leaves int
	Atoms, Reuses, Tail                        int
	AtomBytes, ReuseBytes, Actions             int
}

const (
	firstAtom byte = iota
	firstAssign
	firstRead
	firstLast
	firstTail
	firstSave
	firstScale
	firstOut
	firstAdd  = 8
	firstZero = firstOut | firstAdd
)

// FirstUse makes an independent copy of the map for execution in
// fixed output order. It uses linear time and space in the program
// length plus the input and output sizes.
func (p *MergeTree) FirstUse() (*MergeFirst, error) {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 {
		return nil, ErrShape
	}
	a := unpackTape(&p.program)
	return p.makeFirst(&a), nil
}

func (p *MergeTree) makeFirst(a *tapeGraph) *MergeFirst {
	f := firstOrder(a)
	q := &MergeFirst{inputs: a.inputs, outputs: len(a.roots), reverse: p.reverse, products: a.products,
		adds: p.program.adds, revAdds: p.program.revAdds, constants: make([]int64, len(p.program.constants))}
	copy(q.constants, p.program.constants)
	q.pack(f)
	return q
}

func (p *MergeFirst) Layout() MergeFirstLayout { return p.layout }
func (p *MergeFirst) Rows() int {
	if p.reverse {
		return p.inputs
	}
	return p.outputs
}
func (p *MergeFirst) Cols() int {
	if p.reverse {
		return p.outputs
	}
	return p.inputs
}

// WorkLen includes storage for exact in-place operation at any width.
func (p *MergeFirst) WorkLen() int { return p.inputs + p.layout.Live }

// DirectWorkLen is sufficient when the operands are disjoint.
func (p *MergeFirst) DirectWorkLen() int { return p.layout.Live }
func (p *MergeFirst) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.products)+cap(p.constants)) + uint64(cap(p.code)+cap(p.ids)+cap(p.move))
}
func (p *MergeFirst) Stats() Stats          { return p.stats(false) }
func (p *MergeFirst) TransposeStats() Stats { return p.stats(true) }
func (p *MergeFirst) stats(tr bool) Stats {
	n := p.adds
	if p.reverse != tr {
		n = p.revAdds
	}
	return Stats{CoreRows: p.Rows(), CoreCols: p.Cols(), Additions: n, Multiplies: len(p.products),
		Coefficients: len(p.constants), IndexBytes: 8*len(p.products) + len(p.code) + len(p.ids) + len(p.move)}
}

func indexWidth(x int) int { return (bits.Len(uint(x)) + 7) / 8 }

func (p *MergeFirst) op(i int) byte       { return (p.code[i>>1] >> ((uint(i) & 1) * 4)) & 15 }
func (p *MergeFirst) setOp(i int, c byte) { p.code[i>>1] |= c << ((uint(i) & 1) * 4) }

func (p *MergeFirst) index(i, size int) int {
	switch size {
	case 0:
		return 0
	case 1:
		return int(p.ids[i])
	case 2:
		return int(p.ids[i]) | int(p.ids[i+1])<<8
	case 3:
		return int(p.ids[i]) | int(p.ids[i+1])<<8 | int(p.ids[i+2])<<16
	default:
		return int(p.ids[i]) | int(p.ids[i+1])<<8 | int(p.ids[i+2])<<16 | int(p.ids[i+3])<<24
	}
}

func (p *MergeFirst) physical(i int) int {
	if p.radius == 0 {
		return i
	}
	if p.radius <= 7 {
		return i - p.radius + int((p.move[i>>1]>>((uint(i)&1)*4))&15)
	}
	return i - p.radius + int(p.move[i])
}
