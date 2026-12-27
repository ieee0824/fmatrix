//go:build !armprobe || tailprobe

package indexpanel

// TailPlan predicts from one mixed-radix digit per column. Only the last
// digit can extend the nominal length past m. Padding has neither votes,
// correction entries, scratch nor output. A Direct8 or BinaryLUT wins ties.
type TailPlan AxisPlan

func (p *TailPlan) Encoded() bool       { return (*AxisPlan)(p).Encoded() }
func (p *TailPlan) Span() int           { return (*AxisPlan)(p).Span() }
func (p *TailPlan) Bytes() int          { return (*AxisPlan)(p).Bytes() }
func (p *TailPlan) WorkLen4() int       { return (*RaggedPlan)(p).WorkLen4() }
func (p *TailPlan) Profile() (int, int) { return (*RadixPlan)(p).Profile() }

// Recount the chosen path on the actual left input. A column goes to
// its first cheapest digit. Among tied assignments use the smaller base.
func (s *tailSearch) masks(c tailChoice) (cutMask, []cutMask) {
	var base cutMask
	var offset [16]int
	n := 0
	for i, r := range c.widths[:c.n] {
		offset[i] = n
		n += r
	}
	table := make([]cutMask, n)
	var check radixBill
	for j := range s.k {
		best := radixInfinity
		chosen, step := 0, 1
		inv := 2*s.ones[j] > s.m
		// For column j count its rare occurrences by digit. Each
		// internal product is <m. Only the nominal product can exceed it.
		hist := func(u, r int) []uint16 {
			h := s.count[:r]
			clear(h)
			at, z := 0, 0
			for start := 0; start < s.m; start += u {
				end := s.rank(j, min(s.m, start+u))
				h[z] += uint16(end - at)
				at = end
				z++
				if z == r {
					z = 0
				}
			}
			return h
		}
		u := 1
		for i, r := range c.widths[:c.n] {
			f := tailTally(hist(u, r), s.m, u).fit(s.price, inv, false)
			p := radixBill{f.score, f.errors}
			if p.less(best) {
				best, chosen, step = p, i, u
			}
			u *= r
		}
		r := c.widths[chosen]
		counts := hist(step, r)
		fit := tailTally(counts, s.m, step).fit(s.price, inv, false)
		check = check.add(best)
		if fit.base {
			base.toggle(j)
		}
		for z, y := range counts {
			h := tailHeight(s.m, step, r, z)
			v := int(y)
			if inv {
				v = h - v
			}
			if 2*v != h && (2*v > h) != fit.base {
				table[offset[chosen]+z].toggle(j)
			}
		}
	}
	check.units += 4 + c.scratch(s.m) + 2*c.n + n
	if check.units != c.score || check.errors != c.errors {
		panic("tail votes disagree")
	}
	return base, table
}

// Expand digit masks only for real table entries, never for a padded
// rectangle. Each column occurs in at most one digit.
func (s *tailSearch) patches(out []byte, x []int8, c tailChoice, base cutMask, lines []cutMask) {
	q := c.q
	buf := make([]cutMask, q+(s.m+q-1)/q)
	step := 1
	for _, r := range c.widths[:c.n] {
		table, width := buf[:q], step
		if step >= q {
			table, width = buf[q:], step/q
		}
		for i, l := range lines[:r] {
			for start := i * width; start < len(table); start += width * r {
				for t := start; t < min(len(table), start+width); t++ {
					table[t] = table[t].xor(l)
				}
			}
		}
		lines = lines[r:]
		step *= r
	}
	for i, hi := range buf[q:] {
		a := hi.xor(base)
		for j, b := range buf[:min(q, s.m-i*q)] {
			t := i*q + j
			row := a.xor(b)
			for col, v := range x[t*s.k : (t+1)*s.k] {
				if row.get(col) != byte(v) {
					out[0], out[1], out[2] = byte(t), byte(t>>8), byte(col)|(1-byte(v))<<7
					out = out[3:]
				}
			}
		}
	}
	if len(out) != 0 {
		panic("missing tail corrections")
	}
}

func (s *tailSearch) encodeTail(x []int8, c tailChoice, mode RadixMode) []byte {
	base, table := s.masks(c)
	out := make([]byte, c.score-c.scratch(s.m)-(s.price-3)*c.errors)
	out[0], out[1], out[2] = byte(mode), byte(c.q), byte(c.q>>8)
	out[3] = byte(axisLine(base, cutMask{}, out[4:]))
	at := 4 + int(out[3])
	lines := table
	for _, r := range c.widths[:c.n] {
		out[at], out[at+1] = byte(r), byte(r>>8)
		at += 2
		for _, line := range lines[:r] {
			n := axisLine(line, base, out[at+1:])
			out[at] = byte(n)
			at += 1 + n
		}
		lines = lines[r:]
	}
	if len(out)-at != c.errors*3 {
		panic("tail code length")
	}
	if c.errors != 0 {
		s.patches(out[at:], x, c, base, table)
	}
	return out
}

// PackTail optimizes all ordered factorizations ending at or just past
// the true row count, all internal splits and all column assignments.
// The aggregate objective uses the prices and tie rules of PackRadix.
func PackTail(x []int8, m, k int, mode RadixMode) (*TailPlan, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k || mode < RadixMin || mode > RadixGo {
		return nil, ErrShape
	}
	price := 3
	if mode == RadixWork {
		price = 11
	}
	s, d, err := axisInput(x, m, k, price)
	if err != nil {
		return nil, err
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = d * m
	}
	p := &TailPlan{m: m, k: k}
	if m >= 3 && limit > 0 {
		u := newTail(newRagged(s), limit)
		if c := u.solveTail(); c.q != 0 {
			p.data = u.encodeTail(x, c, mode)
			return p, nil
		}
	}
	if d >= 0 {
		p.direct, err = PackDirect(x, m, k)
	} else {
		p.lut, err = PackBinaryLUT(x, m, k, 8)
	}
	return p, err
}
