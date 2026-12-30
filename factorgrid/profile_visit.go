package factorgrid

// RowWorkLen counts words for a single-column row sweep. The
// caller can consume all coefficients for one label and move on
// without materializing an Order by Profiles array.
func (p *ProfileCube) RowWorkLen() int {
	return p.reverseWork - p.work + max(p.work, p.count)
}

// Visit evaluates all profiles on one column and calls emit once per
// logical row. row[c] is the entry of profile c for this row. Its
// storage is reused immediately after return. x and work are disjoint.
func (p *ProfileCube) Visit(x, work []int64, emit func(i int, row []int64)) error {
	if p == nil || p.count == 0 || len(x) != p.Order() || emit == nil {
		return ErrShape
	}
	if len(work) < p.RowWorkLen() {
		return ErrWork
	}
	at := p.reverseWork - p.work
	a, w := work[:at], work[at:]
	p.expand(a, x, 1, 0, nil, w)
	row := w[:p.count:p.count]
	for i, v := range x {
		row[0] = a[i] + v
		for j := 1; j < len(p.slots); j++ {
			s, z := p.slots[j], a[j*len(x)+i]
			for k, x := range row[:s] {
				row[s+k] = x + z
				row[2*s+k] = x - z
			}
		}
		emit(i, row)
	}
	return nil
}
