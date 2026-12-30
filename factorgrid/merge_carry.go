package factorgrid

import "unsafe"

// MergeCarry uses a fixed tree and fixed output order. A consecutive
// group of equal-arity expressions can pass one operand or one result
// to its neighbour, or infer addresses from unit strides. A plan owns
// its data. Neither the matrix nor the original tree is needed to run it.
type MergeCarry struct {
	tape   *MergeTape
	runs   []carryRun
	layout MergeCarryLayout
}

// MergeCarryLayout counts in construction order. Original counts source
// occurrences before forwarding, Reads counts the remaining value loads,
// References counts the stored operand indices. All exclude products.
// Named includes definition addresses whose store is omitted. Runs and
// the four row counts describe the new encoding only. Strided may overlap
// Fan, Walk or Chain. With Fallback the original Base tape is executed.
type MergeCarryLayout struct {
	Base                                       MergeTapeMode
	Fallback                                   bool
	IndexBits, Named, Runs                     int
	Original, Reads, References, SkippedStores int
	Fan, Walk, Chain, Strided                  int
}

// Carry considers both Fold and Run (default price). For each it finds
// an exact partition into the supported run forms for the unrounded bit
// price in MERGE_CARRY.md. Compare the actual index bytes, including
// rounded transpose marks, against both unmodified tapes. Break ties
// toward fewer memory operations. No execution-time guarantee is made.
// Construction is linear in the size of the tree program and its axes.
func (p *MergeTree) Carry() (*MergeCarry, error) {
	if p == nil || p.Rows() < 1 || p.Cols() < 1 {
		return nil, ErrShape
	}
	var best *MergeCarry
	for _, mode := range []MergeTapeMode{MergeRunTape, MergeFoldTape} {
		q, err := p.Tape(mode)
		if err != nil {
			return nil, err
		}
		b := q.layout
		raw := &MergeCarry{tape: q, layout: MergeCarryLayout{
			Base: mode, Fallback: true, IndexBits: b.IndexBits, Named: b.Named,
			Original: b.References, Reads: b.References, References: b.References,
		}}
		if raw.prefer(best) {
			best = raw
		}
		var plan *MergeCarry
		if b.IndexBits == 16 {
			plan = compileCarry(q, q.short)
		} else {
			plan = compileCarry(q, q.long)
		}
		if plan.prefer(best) {
			best = plan
		}
	}
	return best, nil
}

func (p *MergeCarry) prefer(q *MergeCarry) bool {
	if q == nil {
		return true
	}
	a, b := p.Stats().IndexBytes, q.Stats().IndexBytes
	if a != b {
		return a < b
	}
	cost := func(z MergeCarryLayout) int {
		return z.Reads + z.Named - z.SkippedStores
	}
	return cost(p.layout) < cost(q.layout)
}

func (p *MergeCarry) Layout() MergeCarryLayout { return p.layout }
func (p *MergeCarry) Rows() int                { return p.tape.Rows() }
func (p *MergeCarry) Cols() int                { return p.tape.Cols() }

// WorkLen suffices even when the two operands coincide exactly.
func (p *MergeCarry) WorkLen() int { return p.tape.WorkLen() }

// WorkLenFor enables groups of four adjacent columns when width >= 4.
func (p *MergeCarry) WorkLenFor(width int) int { return p.tape.WorkLenFor(width) }
func (p *MergeCarry) Stats() Stats             { return p.stats(false) }
func (p *MergeCarry) TransposeStats() Stats    { return p.stats(true) }
func (p *MergeCarry) stats(tr bool) Stats {
	s := p.tape.stats(tr)
	s.IndexBytes += 8 * len(p.runs)
	return s
}
func (p *MergeCarry) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + p.tape.RetainedBytes() + 8*uint64(cap(p.runs))
}

type carryForm uint8

const (
	carryPlain carryForm = iota
	carryFan
	carryWalk
	carryOnly
	carryChain
	// The next five forms use +1, then the same five use -1.
	carryPlainUp
	carryFanUp
	carryWalkUp
	carryOnlyUp
	carryChainUp
	carryPlainDown
	carryFanDown
	carryWalkDown
	carryOnlyDown
	carryChainDown
	carryForms
)

func (m carryForm) shape() carryForm { return m % 5 }
func (m carryForm) step() int {
	if m < carryPlainUp {
		return 0
	}
	if m < carryPlainDown {
		return 1
	}
	return -1
}

// One descriptor per run. A run never crosses the boundary between
// intermediate values and physical outputs. The interpreter infers
// the destination region from the number of rows already processed.
type carryRun uint64

const carryMask = (1 << 29) - 1

func makeCarryRun(m carryForm, n, k int) carryRun {
	return carryRun(n) | carryRun(k)<<29 | carryRun(m)<<58
}
func (r carryRun) form() carryForm { return carryForm(r >> 58) }
func (r carryRun) count() int      { return int(r & carryMask) }
func (r carryRun) arity() int      { return int(r >> 29 & carryMask) }
func (r carryRun) reads() int {
	n, k := r.count(), r.arity()
	if r.form().shape() == carryPlain {
		return n * k
	}
	return k + (n-1)*(k-1)
}
func (r carryRun) indices() int {
	if r.form().step() != 0 {
		return r.arity()
	}
	return r.reads()
}
func (r carryRun) skipped() int {
	if r.form().shape() == carryOnly {
		return r.count() - 1
	}
	return 0
}
