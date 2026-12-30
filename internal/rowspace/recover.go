package rowspace

import "math/bits"

// Form evaluates a column on the binary address u. Mask bit i selects
// the i-th basis coordinate. Constant is either 0 or 1.
type Form struct {
	Mask     int
	Constant int8
}

func (f Form) Bit(u int) int8 {
	return f.Constant ^ int8(bits.OnesCount(uint(f.Mask&u))&1)
}

// Dictionary represents the entire set of words, including absent ones.
// Basis[i] is the original column index corresponding to address bit i.
// For u in [0,2^len(Basis)), Forms[j].Bit(u) gives column j of word u.
type Dictionary struct {
	Basis []int
	Forms []Form
}

// Recover reads a row-major table of 0, 1 or -1 (an erasure).
// Its precondition is that some explanation satisfies the bounds. It
// reports detected contradictions but does not test general feasibility.
// It returns ErrUncertain outside the worst-case guarantee. It never
// assigns ambiguous observations to dictionary entries.
func (b Bounds) Recover(data []int8) (Dictionary, error) {
	k := len(b.Columns)
	if k == 0 || len(data)%k != 0 {
		return Dictionary{}, ErrInput
	}
	n := len(data) / k
	mode, err := b.Class(n)
	if err != nil {
		return Dictionary{}, err
	}
	for j, c := range b.Columns {
		missing := 0
		for i := 0; i < n; i++ {
			v := data[i*k+j]
			if v < -1 || v > 1 {
				return Dictionary{}, ErrInput
			}
			if v < 0 {
				missing++
			}
		}
		if missing > c.Erased {
			return Dictionary{}, ErrInconsistent
		}
	}
	if mode == None {
		return Dictionary{}, ErrUncertain
	}
	d := decoder{Bounds: b, data: data, n: n, rows: make([]int, n), word: make([]int, n), parent: make([]int, n),
		hist: make([]int, 2<<b.Rank), basis: make([]int, 0, b.Rank), forms: make([]Form, k)}
	for i := range d.rows {
		d.rows[i] = i * k
	}
	if mode == Repetitions {
		err = d.repeated()
	} else {
		for j := range k {
			if err = d.extend(j, mode == Parity, false); err != nil {
				break
			}
		}
	}
	if err != nil || len(d.basis) != b.Rank {
		return Dictionary{}, ErrInconsistent
	}
	return Dictionary{d.basis, d.forms}, nil
}

func (d *decoder) independent(j int) {
	d.forms[j] = Form{Mask: 1 << len(d.basis)}
	d.basis = append(d.basis, j)
}

// Before the basis is full, predict on all its coordinates. Once full,
// an arbitrary extra column may exceed the guaranteed test budget. Omit
// one coordinate at a time; a successful test gives its coefficient 0.
// If none succeeds, every coefficient is 1; only the constant is unknown.
// direct is reserved for the strictly cheaper projections in repeated().
func (d *decoder) extend(j int, fold, direct bool) error {
	r := d.Rank
	if len(d.basis) < r || direct {
		f, count := d.predict(d.basis, []int{j}, fold)
		if count == 0 && len(d.basis) < r {
			d.independent(j)
			return nil
		}
		if count != 1 {
			return ErrInconsistent
		}
		d.forms[j] = f
		return nil
	}
	var buf [bits.UintSize]int
	for i := range r {
		reduced := append(buf[:0], d.basis[:i]...)
		reduced = append(reduced, d.basis[i+1:]...)
		f, count := d.predict(reduced, []int{j}, fold)
		if count > 1 {
			return ErrInconsistent
		}
		if count == 1 {
			low := 1<<i - 1
			f.Mask = (f.Mask & low) | ((f.Mask &^ low) << 1)
			d.forms[j] = f
			return nil
		}
	}
	z := append(buf[:0], d.basis...)
	f, count := d.predict(nil, append(z, j), fold)
	if count != 1 {
		return ErrInconsistent
	}
	d.forms[j] = Form{1<<r - 1, f.Constant}
	return nil
}
