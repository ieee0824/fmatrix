//go:build !armprobe || radixprobe

package indexpanel

func radixPacked(d cartVec) uint64 {
	return uint64(uint16(d[0])) | uint64(uint16(d[1]))<<16 | uint64(uint16(d[2]))<<32 | uint64(uint16(d[3]))<<48
}

func radixLines(w []uint32, base cartVec, b []int8, data []byte, fast bool) []byte {
	if fast {
		if n := radixNativeLines(w, b, data, radixPacked(base)); n > 0 {
			return data[n:]
		}
	}
	return axisTable(w, base, b, data)
}

// On the first digit all rows start at base. On later digits the
// first block is the previously materialized table. Retain it until
// every other block is written, then shift the first block in place.
func radixHalf(w []uint32, base cartVec, b []int8, data []byte, fast bool) []byte {
	r := int(data[0]) + int(data[1])<<8
	data = radixLines(w[:2*r], base, b, data[2:], fast)
	for step := r; step < len(w)/2; {
		r = int(data[0]) + int(data[1])<<8
		data = data[2:]
		first := data[:1+int(data[0])]
		data = data[len(first):]
		for j := 1; j < r; j++ {
			n := int(data[0])
			shift := digitSum(b, data[1:1+n])
			data = data[1+n:]
			for i := range step {
				putRoundEntry(w, step*j+i, roundAdd(roundEntry(w, i), shift, false))
			}
		}
		if first[0] != 0 {
			shift := digitSum(b, first[1:])
			for i := range step {
				putRoundEntry(w, i, roundAdd(roundEntry(w, i), shift, false))
			}
		}
		step *= r
	}
	return data
}

func radixProduct(p *AxisPlan, dst []int32, b []int8, w []uint32, flat bool) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.Encoded() {
		return p.Mul4(dst, b, w)
	}
	off := 2 * p.Span()
	lo, hi := w[:off], w[off:p.WorkLen4()]
	n := int(p.data[3])
	base := axisAccumulate(cartVec{}, b, p.data[4:4+n])
	d := p.data[4+n:]
	mode := RadixMode(p.data[0])
	fast := flat || mode == RadixMin || mode == RadixWork
	if flat {
		d = radixLines(hi, base, b, d, true)
		d = radixLines(lo, cartVec{}, b, d, true)
	} else {
		d = radixHalf(lo, cartVec{}, b, d, fast)
		d = radixHalf(hi, base, b, d, fast)
	}
	if (!flat && mode == RadixGo) || !cartNativeCross(dst, hi, lo) {
		cartCrossGo(dst, hi, lo)
	}
	if len(d) > 0 && (!fast || !radixNativePatch(dst, b, d)) {
		axisPatch(dst, b, d)
	}
	return nil
}

func (p *RadixPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	return radixProduct((*AxisPlan)(p), dst, b, w, false)
}

// FastAxisPlan uses precisely the AxisMin bytes, changing only the
// evaluation of the two signed streams and of the cell corrections.
type FastAxisPlan AxisPlan

func (p *FastAxisPlan) WorkLen4() int { return (*AxisPlan)(p).WorkLen4() }
func (p *FastAxisPlan) Bytes() int    { return (*AxisPlan)(p).Bytes() }
func (p *FastAxisPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	return radixProduct((*AxisPlan)(p), dst, b, w, true)
}
