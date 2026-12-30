package factorgrid

func guardLimit(m, n int, opt MergeOptions) (int, error) {
	limit := opt.Checks
	if limit == 0 {
		limit = 1 << 26
	}
	if uint64(m+n) > limit {
		return 0, ErrMergeLimit
	}
	return int(min(limit-uint64(m+n), uint64(linearMax))), nil
}

// GuardBounds returns the mandatory pair count and a strengthened
// lower bound on the minimum additions, both adjusted to the direction
// of Mul. Available only for MergeGuarded. The first bound is attainable
// iff the two agree. A returned plan meeting the second bound is optimal
// even when it exceeds the first. Neither bound charges multiplication.
func (p *MergeTree) GuardBounds() (base, lower int, ok bool) {
	if p == nil || !p.guarded {
		return 0, 0, false
	}
	change := 0
	if p.reverse {
		change = p.program.revAdds - p.program.adds
	}
	return int(p.pairs) + change, p.lower + change, true
}
