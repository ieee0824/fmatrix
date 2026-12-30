package factorgrid

import "unsafe"

// MergeFootprintStats prices one retained run tape and its simultaneous
// work arrays. It excludes the input, output and temporary planning space.
// BudgetStates is zero unless the 16-bit limit required a constrained
// pass. LowerBound applies to this tree, run format and arity limit.
type MergeFootprintStats struct {
	RetainedBytes, WorkBytes, TotalBytes, LowerBound uint64
	WorkWords, Lanes, IndexBytes, IndexBits          int
	References, Runs, Widest, Expanded, Skipped      int
	BudgetStates                                     int
}

// Exact reports whether this plan has a matching lower bound.
func (s MergeFootprintStats) Exact() bool {
	return s.TotalBytes > 0 && s.TotalBytes == s.LowerBound
}

// FootprintTapeFor minimizes RetainedBytes()+8*WorkLenFor(width) for
// a positive RHS width, including panels and scalar tails. Use
// FootprintTape(maxTerms, 1) to force the smaller scalar work allocation.
func (p *MergeTree) FootprintTapeFor(maxTerms, width int) (*MergeTape, MergeFootprintStats, error) {
	if width < 1 {
		return nil, MergeFootprintStats{}, ErrShape
	}
	lanes := 1
	if width >= 4 {
		lanes = 4
	}
	return p.FootprintTape(maxTerms, lanes)
}

// FootprintTape minimizes RetainedBytes()+8*lanes*WorkLen() over the
// same arity choices as RunTape. Lanes counts simultaneous words per
// slot, not the number of RHS columns. A zero maxTerms is unrestricted.
// The result is exact even across the 16/32-bit reference threshold.
// See docs/MERGE_FOOTPRINT.md for the constrained-case running time.
func (p *MergeTree) FootprintTape(maxTerms, lanes int) (*MergeTape, MergeFootprintStats, error) {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || maxTerms < 0 || lanes < 1 {
		return nil, MergeFootprintStats{}, ErrShape
	}
	if maxTerms == 0 {
		maxTerms = linearMax
	}
	a := unpackTape(&p.program)
	b := newByteRunModel(a.capacities(maxTerms), a.inputs, len(a.products), len(a.gates))
	baseSlots := 1 + a.inputs + len(a.products) + len(a.gates) - b.expand
	if lanes > maxBandInt/8/baseSlots {
		return nil, MergeFootprintStats{}, ErrShape
	}
	path, states, optimum := b.footprint(lanes)
	v := b.measure(path)
	slots := baseSlots + v.loss
	if lanes > maxBandInt/8/slots {
		return nil, MergeFootprintStats{}, ErrShape
	}

	runs := make([]tapeRun, 0, v.runs)
	for i, d := range path {
		k := int32(runArity(b.cap[i], int(d)))
		if len(runs) == 0 || runs[len(runs)-1].arity != k {
			runs = append(runs, tapeRun{arity: k})
		}
		runs[len(runs)-1].end = int32(i + 1)
	}
	s := MergeRunStats{Expanded: b.expand - v.loss}
	t := a.runStream(runs, &s, 0)
	q := p.packTape(&a, t, MergeTapeLayout{Mode: MergeRunTape, Runs: len(runs)})
	q.runs = runs

	// All retained slices have exact capacities in this format.
	w := b.width(v)
	fixed := uint64(unsafe.Sizeof(*q)) + 8*uint64(len(p.program.constants))
	z := MergeFootprintStats{
		RetainedBytes: q.RetainedBytes(), WorkWords: lanes * slots, Lanes: lanes,
		IndexBytes: q.Stats().IndexBytes, IndexBits: q.layout.IndexBits,
		References: len(t.refs), Runs: v.runs, Widest: s.Widest, Expanded: s.Expanded,
		Skipped: s.Skipped, BudgetStates: states,
	}
	z.WorkBytes = 8 * uint64(z.WorkWords)
	z.TotalBytes = z.RetainedBytes + z.WorkBytes
	z.LowerBound = fixed + optimum + 8*uint64(lanes*baseSlots)
	if q.WorkLen() != slots || z.IndexBits != 8*w || z.IndexBytes != b.bytes(v, w) ||
		z.References != b.base+v.loss+v.rolled || !z.Exact() {
		panic("run footprint: inconsistent encoded size")
	}
	return q, z, nil
}
