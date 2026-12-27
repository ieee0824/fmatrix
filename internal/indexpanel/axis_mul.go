//go:build !armprobe || axisprobe

package indexpanel

func axisAccumulate(v cartVec, b []int8, ids []byte) cartVec {
	for _, id := range ids {
		x := cartLoad(b, id&127)
		if id < 128 {
			v = v.plus(x)
		} else {
			v = v.minus(x)
		}
	}
	return v
}

// Each lane at every stage sums at most k different signed bytes.
func axisTable(w []uint32, base cartVec, b []int8, data []byte) []byte {
	for i := 0; i < len(w); i += 2 {
		n := int(data[0])
		d := axisAccumulate(base, b, data[1:1+n])
		w[i] = uint32(uint16(d[0])) | uint32(d[1])<<16
		w[i+1] = uint32(uint16(d[2])) | uint32(d[3])<<16
		data = data[1+n:]
	}
	return data
}

func axisPatch(dst []int32, b []int8, data []byte) {
	for len(data) > 0 {
		t := int(data[0]) | int(data[1])<<8
		id := data[2]
		y := dst[4*t : 4*t+4]
		d := cartLoad(b, id&127)
		if id >= 128 {
			y[0] -= d[0]
			y[1] -= d[1]
			y[2] -= d[2]
			y[3] -= d[3]
		} else {
			y[0] += d[0]
			y[1] += d[1]
			y[2] += d[2]
			y[3] += d[3]
		}
		data = data[3:]
	}
}

// Mul4 computes dst = left*b. Each table entry and their sum fit
// signed halfwords. Columns belong to only one axis, so entries of
// their sum have binary coefficients, including before repairs.
func (p *AxisPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.direct != nil {
		return p.direct.Mul4(dst, b, w)
	}
	if p.lut != nil {
		return p.lut.Mul4(dst, b, w)
	}
	off := 2 * p.Span()
	lo, hi := w[:off], w[off:p.WorkLen4()]
	n := int(p.data[3])
	base := axisAccumulate(cartVec{}, b, p.data[4:4+n])
	data := axisTable(hi, base, b, p.data[4+n:])
	data = axisTable(lo, cartVec{}, b, data)
	if AxisMode(p.data[0]) == AxisMinGo || !cartNativeCross(dst, hi, lo) {
		cartCrossGo(dst, hi, lo)
	}
	axisPatch(dst, b, data)
	return nil
}
