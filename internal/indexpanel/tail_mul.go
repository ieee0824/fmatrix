//go:build !armprobe || tailprobe

package indexpanel

// The first digit always fits. After that each nonzero block reads the
// first block, so add the zero shift last. Only the final block may be
// shorter than its step. In particular there is no overrun when m' > 65535.
func tailUpper(w []uint32, base cartVec, b []int8, data []byte, fast bool) []byte {
	r := int(data[0]) + 256*int(data[1])
	data = radixLines(w[:2*r], base, b, data[2:], fast)
	n := len(w) / 2
	for step := r; step < n; {
		r = int(data[0]) + 256*int(data[1])
		data = data[2:]
		first := data[:1+int(data[0])]
		data = data[len(first):]
		for j := 1; j < r; j++ {
			count := int(data[0])
			shift := digitSum(b, data[1:1+count])
			data = data[1+count:]
			for i := range min(step, n-j*step) {
				putRoundEntry(w, j*step+i, roundAdd(roundEntry(w, i), shift, false))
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

func (p *TailPlan) Mul4(dst []int32, b []int8, w []uint32) error {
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
	mode := RadixMode(p.data[0])
	fast := mode == RadixMin || mode == RadixWork
	d := radixHalf(lo, cartVec{}, b, p.data[4+n:], fast)
	d = tailUpper(hi, base, b, d, fast)
	raggedCross(dst, hi, lo, mode != RadixGo)
	if len(d) > 0 && (!fast || !radixNativePatch(dst, b, d)) {
		axisPatch(dst, b, d)
	}
	return nil
}
