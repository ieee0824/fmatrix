package blockdot

import (
	"math"

	"fmatrix/colpair"
)

// Panel kernels use four contiguous signed bytes per right row and
// four contiguous int32 outputs per left row.
type lanes [4]int32

func (v lanes) put(dst []int32, i int) {
	copy(dst[i*4:i*4+4], v[:])
}

func (v *lanes) add(x lanes) {
	for j, w := range x {
		v[j] += w
	}
}

func panelShape(m, k int) bool { return k > 0 && m > 0 && m <= math.MaxInt/16 && k <= math.MaxInt/4 }

// Mul4 is an independent four-column CSR control. No packing of right.
func (a *CSR) Mul4(dst []int32, b []int8) error {
	if a == nil || !panelShape(a.m, a.k) || len(dst) != 4*a.m || len(b) != 4*a.k {
		return ErrShape
	}
	if len(a.items) == 0 {
		clear(dst)
		return nil
	}
	lo := 0
	if a.k <= csrWidth {
		if streamRaw(dst, b, a.items, a.ends, false) {
			return nil
		}
		for i, v := range a.ends {
			hi := int(v)
			csrPanel(a.items[lo:hi], b).put(dst, i)
			lo = hi
		}
		return nil
	}
	for i := range a.m {
		mid, hi := int(a.ends[i*2]), int(a.ends[i*2+1])
		sums := csrPanel(a.items[lo:mid], b[:4*csrWidth])
		sums.add(csrPanel(a.items[mid:hi], b[4*csrWidth:]))
		sums.put(dst, i)
		lo = hi
	}
	return nil
}

func scalarCSRPanel(items []uint32, b []int8) (out lanes) {
	for _, w := range items {
		i := 4 * int(w>>16)
		for t, v := range b[i : i+4] {
			out[t] += int32(int16(w)) * int32(v)
		}
	}
	return
}

// pairPanel processes the same two signed weights as nearRow. Each
// table entry is now four packed words, one for each output column.
func scalarPairPanel(items, buf []uint32) (out lanes) {
	for _, w := range items {
		i := 4 * int(w>>18)
		for t, v := range buf[i : i+4] {
			out[t] += int32(int8(w))*int32(int16(v)) + int32(int8(w>>8))*int32(int16(v>>16))
		}
	}
	return
}

func mulPanel(dst []int32, ends, items, buf []uint32, m, g, stride int) {
	if len(items) == 0 {
		clear(dst)
		return
	}
	lo := 0
	if g == 1 {
		if streamPairs(dst, buf, items, ends) {
			return
		}
		for i, v := range ends {
			hi := int(v)
			pairPanel(items[lo:hi], buf).put(dst, i)
			lo = hi
		}
		return
	}
	for i := range m {
		var sums lanes
		for h, v := range ends[i*g : (i+1)*g] {
			hi := int(v)
			sums.add(pairPanel(items[lo:hi], buf[4*h*stride:]))
			lo = hi
		}
		sums.put(dst, i)
	}
}

func (a *Near) WorkLen4() int { return 4 * a.WorkLen() }

func (a *Near) Right4(b []int8, buf []uint32) error {
	if a == nil || !panelShape(a.m, a.k) || len(b) != 4*a.k || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	if len(a.items) == 0 {
		return nil
	}
	for start := 0; start < a.k; start += a.span {
		length := min(a.k-start, a.span)
		part := b[4*start : 4*(start+length)]
		for d := 1; d <= a.radius; d++ {
			n := max(length-d, 0)
			if n > 0 {
				formPanel(part[:4*n], part[4*d:], buf[:4*n])
			}
			for j := 4 * n; j < 4*length; j++ {
				buf[j] = uint32(uint16(int16(part[j])))
			}
			buf = buf[4*length:]
		}
	}
	return nil
}

func (a *Near) Mul4(dst []int32, buf []uint32) error {
	if a == nil || !panelShape(a.m, a.k) || len(dst) != 4*a.m || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	mulPanel(dst, a.ends, a.items, buf, a.m, 1+(a.k-1)/a.span, a.span*a.radius)
	return nil
}

func (a *Shared) WorkLen4() int { return 4 * len(a.pairs) }

func (a *Shared) Right4(b []int8, buf []uint32) error {
	if a == nil || !panelShape(a.m, a.k) || len(b) != 4*a.k || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	gatherPanel(b, a.pairs, buf)
	return nil
}

func (a *Shared) Mul4(dst []int32, buf []uint32) error {
	if a == nil || !panelShape(a.m, a.k) || len(dst) != 4*a.m || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	mulPanel(dst, a.ends, a.items, buf, a.m, (len(a.pairs)+pairEntries-1)/pairEntries, pairEntries)
	return nil
}

func scalarGatherPanel(b []int8, pairs []colpair.Pair, buf []uint32) {
	for i, p := range pairs {
		for t := range 4 {
			w := uint32(uint16(int16(b[4*int(p.First)+t])))
			if p.Second >= 0 {
				w |= uint32(uint16(int16(b[4*int(p.Second)+t]))) << 16
			}
			buf[4*i+t] = w
		}
	}
}
