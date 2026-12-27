//go:build !armprobe || axisprobe

package indexpanel

// AxisPlan is an exact binary left panel with original row order.
// At row i*q+j each predicted column uses either i or j. Each wrong
// cell adds one signed RHS vector directly to the final output.
type AxisPlan struct {
	m, k   int
	data   []byte
	direct *Direct8
	lut    *BinaryLUT
}

type AxisMode byte

const (
	AxisMin   AxisMode = iota + 1 // minimize left bytes plus both scratch tables
	AxisWork                      // add eight per corrected cell
	AxisMinGo                     // identical to AxisMin with a portable cross
)

func (p *AxisPlan) Encoded() bool { return len(p.data) > 0 }

func (p *AxisPlan) Bytes() int {
	if p.direct != nil {
		return 1 + p.direct.Bytes()
	}
	if p.lut != nil {
		return 1 + p.lut.Bytes()
	}
	return len(p.data)
}

// Span is the length of the fast-changing axis or zero on fallback.
func (p *AxisPlan) Span() int {
	if !p.Encoded() {
		return 0
	}
	return int(p.data[1]) | int(p.data[2])<<8
}

func (p *AxisPlan) WorkLen4() int {
	if p.lut != nil {
		return p.lut.WorkLen4()
	}
	if p.direct != nil {
		return p.direct.WorkLen4()
	}
	q := p.Span()
	return 2 * (q + p.m/q)
}

// Corrections counts cells. Several may affect the same output row.
func (p *AxisPlan) Corrections() int {
	if !p.Encoded() {
		return 0
	}
	q := p.Span()
	d := p.data[4+int(p.data[3]):]
	for range q + p.m/q {
		d = d[1+int(d[0]):]
	}
	return len(d) / 3
}

// Emit all positive IDs first, then the negative IDs. Each line has
// at most k entries, even if it represents the inverse of the base.
func axisLine(x, base cutMask, out []byte) int {
	d := digitDelta{
		plus:  cutMask{x.lo &^ base.lo, x.hi &^ base.hi},
		minus: cutMask{x.lo & base.lo, x.hi & base.hi},
	}
	return d.put(out)
}

func (s *axisBuilder) encode(x []int8, c axisChoice, mode AxisMode) []byte {
	b := c.q
	a := s.m / b
	table := make([]cutMask, a+b)
	inv := ^uint32(0)/uint32(b) + 1
	var base cutMask
	for j := range s.k {
		if s.fit(j, a, b, inv, table).base {
			base.toggle(j)
		}
	}
	// Prefix, base positives, a+b length-prefixed signed lists,
	// then triples (uint16 row, signed column ID) in output order.
	n := c.score - (s.price-3)*c.errors - 8*(a+b)
	data := make([]byte, n)
	data[0], data[1], data[2] = byte(mode), byte(b), byte(b>>8)
	data[3] = byte(axisLine(base, cutMask{}, data[4:]))
	at := 4 + int(data[3])
	for _, line := range table {
		size := axisLine(line, base, data[at+1:])
		data[at] = byte(size)
		at += 1 + size
	}
	if c.errors != 0 {
		for i, u := range table[:a] {
			z := base.xor(u)
			for j, v := range table[a:] {
				t := i*b + j
				row := z.xor(v)
				for id, bit := range x[t*s.k : (t+1)*s.k] {
					if row.get(id) != byte(bit) {
						data[at], data[at+1] = byte(t), byte(t>>8)
						data[at+2] = byte(id) | (1-byte(bit))<<7
						at += 3
					}
				}
			}
		}
	}
	if at != len(data) {
		panic("axis cost and encoding disagree")
	}
	return data
}

// PackAxis tries all proper factors of m, preserving order. Fall back
// to a direct column list for fixed degrees or an eight-bit LUT for
// variable degrees when the chosen objective cannot strictly improve.
func PackAxis(x []int8, m, k int, mode AxisMode) (*AxisPlan, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k || mode < AxisMin || mode > AxisMinGo {
		return nil, ErrShape
	}
	price := 3
	if mode == AxisWork {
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
	p := &AxisPlan{m: m, k: k}
	if c := s.solve(limit, true); c.q != 0 {
		p.data = s.encode(x, c, mode)
	} else if d >= 0 {
		p.direct, err = PackDirect(x, m, k)
	} else {
		p.lut, err = PackBinaryLUT(x, m, k, 8)
	}
	return p, err
}
