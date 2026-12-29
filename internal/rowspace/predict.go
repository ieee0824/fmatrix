package rowspace

// A row contributes an address, one constant bit and one target parity.
// Equal positions in a Walsh histogram combine all rows predicting the
// same address. With complete coverage and no repetitions, XOR components
// first: an even-sized component has no affine constant in its address.
type decoder struct {
	Bounds
	data   []int8
	n      int   // original number of observations
	rows   []int // row offsets, shortened only for the repetition tie
	word   []int
	parent []int
	hist   []int
	basis  []int
	forms  []Form
}

func (d *decoder) root(i int) int {
	for d.parent[i] >= 0 {
		p := d.parent[i]
		if d.parent[p] >= 0 {
			d.parent[i] = d.parent[p]
		}
		i = d.parent[i]
	}
	return i
}

func (d *decoder) link(i, j int) {
	i, j = d.root(i), d.root(j)
	if i == j {
		return
	}
	if d.parent[i] > d.parent[j] {
		i, j = j, i
	}
	d.parent[i] += d.parent[j]
	d.parent[j] = i
}

// In the folding case, assign only the total XOR of the erased cells:
// the completed column has parity Flips mod 2. All erased entries of a
// column end up in a single component, so their placement is immaterial.
func (d *decoder) column(j, bit int, fold bool) {
	first, parity := -1, d.Columns[j].Flips&1
	for i, row := range d.rows {
		switch d.data[row+j] {
		case -1:
			if !fold {
				d.parent[i] = 0
				continue
			}
			if first < 0 {
				first = i
			} else {
				d.link(first, i)
			}
		case 1:
			d.word[i] ^= bit
			parity ^= 1
		}
	}
	if first >= 0 && parity != 0 {
		d.word[first] ^= bit
	}
}

func walsh(x []int) {
	for step := 1; step < len(x); step *= 2 {
		for base := 0; base < len(x); base += 2 * step {
			for i := base; i < base+step; i++ {
				a, b := x[i], x[i+step]
				x[i], x[i+step] = a+b, a-b
			}
		}
	}
}

// Find affine predictors of the XOR of targets using the selected basis
// columns. Return a candidate and the number that meet the tolerance.
func (d *decoder) predict(basis, targets []int, fold bool) (Form, int) {
	high := 1 << len(basis)
	for i := range d.rows {
		d.word[i] = high
		d.parent[i] = -1
	}
	threshold := d.Replaced + d.extra(d.n)
	for i, j := range basis {
		d.column(j, 1<<i, fold)
		threshold += d.Columns[j].Flips
	}
	for _, j := range targets {
		d.column(j, 2*high, fold)
		threshold += d.Columns[j].Flips
	}
	if fold {
		// All unions are complete. Each non-root contributes its own
		// packed row directly to the final root, exactly once.
		for i := range d.rows {
			if d.parent[i] >= 0 {
				d.word[d.root(i)] ^= d.word[i]
			}
		}
	}
	h := d.hist[:2*high]
	clear(h)
	kept := 0
	for i := range d.rows {
		if d.parent[i] >= 0 {
			continue
		} // incomplete or non-root
		v := d.word[i]
		h[v&(2*high-1)] += 1 - 2*(v/(2*high))
		kept++
	}
	walsh(h)
	var result Form
	count := 0
	for j, score := range h {
		// score = kept - 2 * mismatches.
		if score >= kept-2*threshold {
			count++
			result = Form{j & (high - 1), int8(j >> len(basis))}
		}
	}
	return result, count
}
