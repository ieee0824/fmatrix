//go:build !armprobe || digitprobe

package indexpanel

// Signed unit lists. Intermediate values, including table entries, may
// exceed int16. The exact ring operation is addition modulo 2^16 in
// each lane. Sign-extend the answer only after all contributions.
func digitSum(b []int8, ids []byte) uint64 {
	var x uint64
	for _, id := range ids {
		y := codeInput(b, int(id&127), false)
		if id >= 128 {
			y = cutNeg(y)
		}
		x = roundAdd(x, y, false)
	}
	return x
}

func digitPatchGo(dst []int32, x uint64) {
	for len(dst) > 0 {
		_ = dst[3]
		for j := range 4 {
			dst[j] = int32(int16(uint16(dst[j]) + uint16(x>>(16*j))))
		}
		dst = dst[4:]
	}
}

func digitMaterialize(w []uint32, g digitStage, step int, b []int8, data []byte, spans []uint16, u int) []byte {
	var shift uint64
	for j := 1; j < g.radix; j++ {
		span := g.span(j, u)
		spans[j-1] = uint16(span)
		n := int(data[0])
		d := digitSum(b, data[1:1+n])
		data = data[1+n:]
		if g.anchor(j) {
			shift = d
		} else {
			shift = roundAdd(shift, d, false)
		}
		for i := range step {
			putRoundEntry(w, j*step+i, roundAdd(roundEntry(w, i), shift, false))
		}
	}
	return data
}

// Mul4 reuses the same left plan for any signed byte RHS. Keep the two
// scratch tables in row order. No separate table of output positions,
// and no dependence on the previous contents of scratch or dst.
func (p *DigitPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.direct != nil {
		return p.direct.Mul4(dst, b, w)
	}
	if p.lut != nil {
		return p.lut.Mul4(dst, b, w)
	}
	native := DigitMode(p.data[0]) != DigitWorkGo
	q := p.Span()
	right, left := w[:2*q], w[2*q:p.WorkLen4()]
	n := int(p.data[3])
	putRoundEntry(right, 0, 0)
	putRoundEntry(left, 0, digitSum(b, p.data[4:4+n]))
	data := p.data[4+n:]
	var spans [128]uint16
	u, id := 1, 0
	for u < p.m {
		g := digitStage{int(data[0]), data[1]}
		t, step := right, u
		if u >= q {
			t, step = left, u/q
		}
		data = digitMaterialize(t, g, step, b, data[2:], spans[id:], u)
		id += g.radix - 1
		u *= g.radix
	}
	// With no patches the left entries are actual rows. Right entries
	// are differences from row zero. Both are bounded by 128*128, so
	// a widening add is correct too. Otherwise wrap BEFORE widening.
	if !native || !digitNativeCross(dst, left, right, len(data) == 0) {
		cartCrossGo(dst, left, right)
	}
	for len(data) > 0 {
		row := int(data[0]) | int(data[1])<<8
		span := int(spans[data[2]])
		n := int(data[3]) + 1
		x := digitSum(b, data[4:4+n])
		out := dst[row*4 : (row+span)*4]
		if !native || !digitNativePatch(out, x) {
			digitPatchGo(out, x)
		}
		data = data[4+n:]
	}
	return nil
}
