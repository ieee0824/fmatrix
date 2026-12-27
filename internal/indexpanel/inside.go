//go:build !armprobe || insideprobe

package indexpanel

import "unsafe"

// InsidePlan keeps the left format of RaggedPlan or TailPlan. The two
// temporary halfword tables borrow the destination before it is filled.
// Inputs, output and plan must be disjoint as for the original methods.
type InsidePlan struct {
	p                      *AxisPlan
	digits, quick, streams bool
}

func (p *RaggedPlan) Inside(quick bool) *InsidePlan {
	return &InsidePlan{(*AxisPlan)(p), false, quick, quick}
}
func (p *TailPlan) Inside(quick bool) *InsidePlan {
	return &InsidePlan{(*AxisPlan)(p), true, quick, quick}
}
func (z *InsidePlan) Encoded() bool { return z.p.Encoded() }
func (z *InsidePlan) Span() int     { return z.p.Span() }
func (z *InsidePlan) Bytes() int    { return z.p.Bytes() }
func (z *InsidePlan) WorkLen4() int {
	if z.p.Encoded() {
		return 0
	}
	return z.p.WorkLen4()
}

func insideTables(dst []int32, q int) (hi, lo []uint32) {
	m := len(dst) / 4
	b, a := m/q, (m+q-1)/q
	// Units below are 8-byte vectors, then doubled for uint32 indexing.
	// 2*b*q-q-a >= 0 even for one full stripe plus a short final one.
	end := 2 * b * q
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[0])), len(dst))
	return words[2*(end-q-a) : 2*(end-q)], words[2*(end-q) : 2*end]
}

// Issue the incomplete stripe first, beyond both tables. The full
// stripes then stream forward. Each high record is read before writing
// its stripe. On the last full stripe, each output consumes two records
// but starts q records earlier than its low source. This permits one
// forward pass provided a group is fully loaded before it is stored.
func insideCross(dst []int32, hi, lo []uint32, fast, quick bool) {
	m, q := len(dst)/4, len(lo)/2
	b, n := m/q, m%q
	if n > 0 {
		part := dst[4*b*q:]
		left, right := hi[2*b:], lo[:2*n]
		if !fast || !cartNativeCross(part, left, right) {
			cartCrossGo(part, left, right)
		}
	}
	out, left := dst[:4*b*q], hi[:2*b]
	if quick && fast && insideNativeCross(out, left, lo) {
		return
	}
	if !fast || !cartNativeCross(out, left, lo) {
		cartCrossGo(out, left, lo)
	}
}

func (z *InsidePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if z == nil || z.p == nil || z.p.m == 0 || len(dst) != z.p.m*4 || len(b) != z.p.k*4 || len(w) < z.WorkLen4() {
		return ErrShape
	}
	p := z.p
	if !p.Encoded() {
		return p.Mul4(dst, b, w)
	}
	hi, lo := insideTables(dst, p.Span())
	n := int(p.data[3])
	base := axisAccumulate(cartVec{}, b, p.data[4:4+n])
	d := p.data[4+n:]
	fast := AxisMode(p.data[0]&0x7f) != AxisMinGo
	cross := fast
	if z.digits {
		mode := RadixMode(p.data[0] & 0x7f)
		fast = mode == RadixMin || mode == RadixWork
		cross = mode != RadixGo
		d = radixHalf(lo, cartVec{}, b, d, fast)
		d = tailUpper(hi, base, b, d, fast)
	} else {
		if z.streams && fast {
			d = insideLines(hi, base, b, d)
			d = insideLines(lo, cartVec{}, b, d)
		} else {
			d = radixLines(hi, base, b, d, fast)
			d = radixLines(lo, cartVec{}, b, d, fast)
		}
	}
	insideCross(dst, hi, lo, cross, z.quick)
	if len(d) != 0 {
		if fast && z.streams && insideNativePatch(dst, b, d) {
			return nil
		}
		if !fast || !radixNativePatch(dst, b, d) {
			axisPatch(dst, b, d)
		}
	}
	return nil
}

func insideLines(w []uint32, base cartVec, b []int8, d []byte) []byte {
	n := insideNativeLines(w, b, d, radixPacked(base))
	if n > 0 {
		return d[n:]
	}
	return radixLines(w, base, b, d, true)
}
