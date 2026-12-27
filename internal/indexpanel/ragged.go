//go:build !armprobe || raggedprobe

package indexpanel

// RaggedPlan extends AxisPlan to a short final row. The two table
// lengths are b and ceil(m/b), even for prime m. The original row
// count determines the truncation, with no new length field.
type RaggedPlan AxisPlan

func (p *RaggedPlan) Bytes() int    { return (*AxisPlan)(p).Bytes() }
func (p *RaggedPlan) Encoded() bool { return (*AxisPlan)(p).Encoded() }
func (p *RaggedPlan) Span() int     { return (*AxisPlan)(p).Span() }
func (p *RaggedPlan) WorkLen4() int {
	if !p.Encoded() {
		return (*AxisPlan)(p).WorkLen4()
	}
	b := p.Span()
	return 2 * (b + (p.m+b-1)/b)
}

func (p *RaggedPlan) Corrections() int {
	if !p.Encoded() {
		return 0
	}
	d := p.data[4+int(p.data[3]):]
	for range p.WorkLen4() / 2 {
		d = d[1+int(d[0]):]
	}
	return len(d) / 3
}

func (u *raggedBuilder) encodeRagged(x []int8, c axisChoice, mode AxisMode) []byte {
	s := shapeForWidth(u.m, c.q)
	table := make([]cutMask, s.a+s.b)
	var base cutMask
	for j := range u.k {
		if u.raw(s, j, table).base {
			base.toggle(j)
		}
	}
	n := c.score - (u.price-3)*c.errors - 8*len(table)
	data := make([]byte, n)
	data[0], data[1], data[2] = byte(mode), byte(s.b), byte(s.b>>8)
	data[3] = byte(axisLine(base, cutMask{}, data[4:]))
	at := 4 + int(data[3])
	for _, line := range table {
		size := axisLine(line, base, data[at+1:])
		data[at] = byte(size)
		at += 1 + size
	}
	if c.errors != 0 {
		for i, h := range table[:s.a] {
			m := h.xor(base)
			last := s.length(false, i)
			for j, l := range table[s.a : s.a+last] {
				t := i*s.b + j
				row := m.xor(l)
				for id, v := range x[t*u.k : (t+1)*u.k] {
					if row.get(id) != byte(v) {
						data[at], data[at+1], data[at+2] = byte(t), byte(t>>8), byte(id)|(1-byte(v))<<7
						at += 3
					}
				}
			}
		}
	}
	if at != n {
		panic("ragged price mismatch")
	}
	return data
}

// PackRagged considers every width 2..m-1 and every choice of one axis
// per column. The direct or LUT fallback wins on equal objective values.
func PackRagged(x []int8, m, k int, mode AxisMode) (*RaggedPlan, error) {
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
	p := &RaggedPlan{m: m, k: k}
	if m >= 3 && limit > 0 {
		u := newRagged(s)
		if c := u.solveAll(limit, true); c.q != 0 {
			p.data = u.encodeRagged(x, c, mode)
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

// Both calls have strictly positive dimensions. The second one sees
// only the tail of the destination and the matching prefix of lo.
func raggedCross(dst []int32, hi, lo []uint32, fast bool) {
	m, q := len(dst)/4, len(lo)/2
	rows, tail := m/q, m%q
	first := dst[:4*rows*q]
	if !fast || !cartNativeCross(first, hi[:2*rows], lo) {
		cartCrossGo(first, hi[:2*rows], lo)
	}
	if tail != 0 {
		part := dst[len(first):]
		if !fast || !cartNativeCross(part, hi[2*rows:], lo[:2*tail]) {
			cartCrossGo(part, hi[2*rows:], lo[:2*tail])
		}
	}
}

func (p *RaggedPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.Encoded() {
		return (*AxisPlan)(p).Mul4(dst, b, w)
	}
	off := 2 * p.Span()
	lo, hi := w[:off], w[off:p.WorkLen4()]
	n := int(p.data[3])
	base := axisAccumulate(cartVec{}, b, p.data[4:4+n])
	fast := AxisMode(p.data[0]) != AxisMinGo
	data := radixLines(hi, base, b, p.data[4+n:], fast)
	data = radixLines(lo, cartVec{}, b, data, fast)
	raggedCross(dst, hi, lo, fast)
	if len(data) > 0 && (!fast || !radixNativePatch(dst, b, data)) {
		axisPatch(dst, b, data)
	}
	return nil
}
