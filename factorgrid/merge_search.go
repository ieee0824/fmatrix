package factorgrid

// MergeSearchOptions configures sparse tree searches. ByRows has the
// same transposition semantics as MergeOptions. Gates defaults to 2^20,
// Checks to 2^26. Each search documents its own charge against Checks.
type MergeSearchOptions struct {
	ByRows bool
	Gates  int
	Checks uint64
}

// Retain the input coordinates for execution. Only the search removes
// zero and singleton outputs and compacts unused leaves.
type mergeSearch struct {
	d, r, k       int
	entries, core []mergeEntry
	order, rank   []int
	opt           MergeSearchOptions
	room          uint64
}

func prepareMergeSearch(terms []MergeTerm, m, n int, opt MergeSearchOptions) (*mergeSearch, error) {
	if min(m, n) < 1 || max(m, n) > linearMax || len(terms) > linearMax || opt.Gates < 0 || opt.Gates > linearMax {
		return nil, ErrShape
	}
	if opt.Gates == 0 {
		opt.Gates = 1 << 20
	}
	if opt.Checks == 0 {
		opt.Checks = 1 << 26
	}
	used := uint64(m + n + len(terms))
	if opt.Checks < used {
		return nil, ErrMergeLimit
	}
	a, err := mergeTerms(terms, m, n, opt.ByRows)
	if err != nil {
		return nil, err
	}
	order, err := mergeEntryOrder(a)
	if err != nil {
		return nil, err
	}
	d, r := n, m
	if opt.ByRows {
		d, r = r, d
	}
	rank := make([]int, d)
	core, k := sparseCore(r, a, rank)
	return &mergeSearch{d, r, k, a, core, order, rank, opt, opt.Checks - used}, nil
}

func (s *mergeSearch) build(depth mergeMax) (*MergeTree, error) {
	p := &MergeTree{reverse: s.opt.ByRows}
	return emitMerges(p, s.d, s.r, s.opt.Gates, s.entries, s.order, s.rank, depth)
}

func (p *MergeTree) changeInAdds() int {
	if p.reverse {
		return p.program.revAdds - p.program.adds
	}
	return 0
}
