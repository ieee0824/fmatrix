//go:build arm.6 && armprobe && columns && indexprobe && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/roworder"
	"fmatrix/tools/armprobe/wire"
)

type binaryPlan interface {
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func indexCase(pos uintptr, h []uint32, reverse bool) bool {
	m, k := int(h[1]), int(h[2])
	if m < 1 || m > 65536 || k < 1 || k > 4096 || m > wire.MaxInput/k || h[3] != 4 || h[5] > 1 {
		return false
	}
	pad := func(n int) int { return (n + 31) &^ 31 }
	a0 := 32
	b0 := a0 + pad(m*k)
	c0 := b0 + pad(k*4)
	e := c0 + pad(16*m)
	if h[4] != 0 {
		e += pad(4 * m)
	}
	if int(h[0]) != e {
		return false
	}
	a, b := region[int8](pos+uintptr(a0), m*k), region[int8](pos+uintptr(b0), k*4)
	want := region[int32](pos+uintptr(c0), m*4)
	dst := region[int32](outputAddr, len(want)+1)
	var plans [6]binaryPlan
	base := blockdot.TryOnes4(a, m, k)
	if base == nil {
		return false
	}
	plans[0] = base
	if h[5] == 1 {
		p, err := indexpanel.PackDirect(a, m, k)
		if err != nil {
			return false
		}
		plans[1] = p
	}
	for j, rule := range [...]indexpanel.Strategy{indexpanel.Longest, indexpanel.Bytes, indexpanel.Minimum} {
		p, err := indexpanel.Pack(a, m, k, rule)
		if err != nil {
			return false
		}
		plans[2+j] = p
	}
	if h[4] != 0 {
		steps := h[(c0+pad(16*m))/4:]
		ord := roworder.Plan{Reads: int64(h[4]), Visits: make([]roworder.Visit, m)}
		for i, v := range steps[:m] {
			if v>>16 > 1 {
				return false
			}
			ord.Visits[i] = roworder.Visit{Row: int(v & 65535), Start: v>>16 != 0}
		}
		q, err := blockdot.PackFactors4(a, m, k, blockdot.RightPaired8)
		if err != nil {
			return false
		}
		p, err := q.OrderReferences(ord)
		if err != nil {
			return false
		}
		plans[5] = p
	}
	for i := range plans {
		j := i
		if reverse {
			j = len(plans) - 1 - i
		}
		p := plans[j]
		if p == nil {
			continue
		}
		n := p.WorkLen4()
		if n < 0 || n >= wire.MaxWork/4 {
			return false
		}
		scratch := region[uint32](workAddr, n+1)
		for i := range scratch {
			scratch[i] = 0x6b71ac23
		}
		for i, w := range want {
			dst[i] = ^w
		}
		dst[len(want)] = 0x5b49fe13
		put(uint32(j))
		put(uint32(p.Bytes()))
		put(uint32(4 * n))
		before := allocated()
		out, w := dst[:len(want):len(want)], scratch[:n:n]
		start()
		err := p.Mul4(out, b, w)
		end()
		if err != nil || allocated() != before || dst[len(want)] != 0x5b49fe13 || scratch[n] != 0x6b71ac23 {
			return false
		}
		for i, x := range want {
			if out[i] != x {
				put(uint32(i + 1))
				put(uint32(out[i]))
				put(uint32(x))
				return false
			}
		}
		put(0)
	}
	return true
}

func cases() bool {
	h := region[uint32](inputAddr, 8)
	if h[0] != 0x31584449 || h[1] < 32 || h[1] > wire.MaxInput || h[1]%32 != 0 || h[2] > 256 || h[3] > 1 {
		return false
	}
	all := region[uint32](inputAddr, int(h[1])/4)
	var starts [257]int
	starts[0] = 8
	for i := uint32(0); i < h[2]; i++ {
		a := all[starts[i]:]
		if len(a) < 8 || a[0] < 32 || a[0]%32 != 0 || a[0]/4 > uint32(len(a)) {
			return false
		}
		starts[i+1] = starts[i] + int(a[0])/4
	}
	if starts[h[2]] != len(all) {
		return false
	}
	for i := uint32(0); i < h[2]; i++ {
		reset()
		j := i
		if h[3] == 1 {
			j = h[2] - 1 - i
		}
		lo, hi := starts[j], starts[j+1]
		if !indexCase(inputAddr+uintptr(4*lo), all[lo:hi], h[3] == 1) {
			return false
		}
	}
	return true
}
