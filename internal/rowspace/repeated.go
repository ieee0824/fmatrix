package rowspace

// In this mode the clean coordinates have rank p. Every positive-cost
// column belongs to z and the sum of their costs is exactly 2^(r-1).
func (d *decoder) repeated() error {
	var z []int
	for j, c := range d.Columns {
		if c.Flips != 0 || c.Erased != 0 {
			z = append(z, j)
			continue
		}
		if err := d.extend(j, false, true); err != nil {
			return err
		}
	}
	p, s := len(d.basis), len(z)
	switch {
	case p+s < d.Rank:
		return ErrInconsistent
	case p+s == d.Rank:
		for _, j := range z {
			d.independent(j)
		}
		return nil
	case p+s > d.Rank+1:
		// At most r-p+1 <= s-1 columns in the test have positive cost.
		for _, j := range z {
			if err := d.extend(j, false, true); err != nil {
				return err
			}
		}
		return nil
	}

	// Exactly one relation involves z. A coordinate occurs in it iff
	// removing that coordinate leaves r independent coordinates.
	var support []int
	for _, j := range z {
		if d.fullProjection(z, j) {
			support = append(support, j)
		}
	}
	if len(support) == 0 {
		return ErrInconsistent
	}
	f, count := d.predict(d.basis, support, false)
	if count > 1 {
		if len(support) != s || !d.deduplicate(z) {
			return ErrInconsistent
		}
		f, count = d.predict(d.basis, z, true)
	}
	if count != 1 {
		return ErrInconsistent
	}
	// Solve the single relation for its first positive-cost column.
	dep := support[0]
	rest := support[1:]
	for _, j := range z {
		if j == dep {
			continue
		}
		if len(rest) > 0 && rest[0] == j {
			f.Mask |= 1 << len(d.basis)
			rest = rest[1:]
		}
		d.independent(j)
	}
	d.forms[dep] = f
	return nil
}

func (d *decoder) key(row int, cols []int) int {
	v := 0
	for i, j := range cols {
		bit := d.data[row+j]
		if bit < 0 {
			return -1
		}
		v |= int(bit) << i
	}
	return v
}

func (d *decoder) fullProjection(z []int, omit int) bool {
	cols := make([]int, len(d.basis), d.Rank)
	copy(cols, d.basis)
	flips := 0
	for _, j := range z {
		if j != omit {
			cols = append(cols, j)
			flips += d.Columns[j].Flips
		}
	}
	clear(d.hist)
	n := 0
	for _, row := range d.rows {
		v := d.key(row, cols)
		if v >= 0 && d.hist[v] == 0 {
			d.hist[v] = 1
			n++
		}
	}
	return n > 1<<(d.Rank-1)+flips
}

// Two tied explanations exhaust the entire budget in the fibers where
// their clean-coordinate predictions differ. Every overfull fiber must
// be intact. A minimal fiber can contain errors that create duplicates;
// never discard rows there, even when the visible rows are identical.
func (d *decoder) deduplicate(z []int) bool {
	groups := 1 << len(d.basis)
	want := 1 << (len(z) - 1)
	multiplicity := d.parent[:groups]
	clear(multiplicity)
	for i, row := range d.rows {
		g := d.key(row, d.basis) // clean
		d.word[i] = g
		multiplicity[g]++
	}
	for _, v := range multiplicity {
		if v < want {
			return false
		}
	}
	clear(d.hist)
	distinct := make([]int, groups)
	saved := d.rows[:0]
	for i, row := range d.rows {
		g := d.word[i]
		if multiplicity[g] > want {
			tail := d.key(row, z)
			if tail < 0 {
				return false
			}
			key := g | (tail << len(d.basis))
			if d.hist[key] != 0 {
				continue
			}
			d.hist[key] = 1
			distinct[g]++
		}
		saved = append(saved, row)
	}
	for g, n := range multiplicity {
		if n > want && distinct[g] != want {
			return false
		}
	}
	d.rows = saved
	return len(saved) == 1<<d.Rank
}
