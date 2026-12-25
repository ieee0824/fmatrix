//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/orderbench"
	"fmatrix/internal/roworder"
	"fmatrix/tools/armprobe/wire"
)

const orderMagic = 0x3144524f // ORD1

func orderPlan(buf []uint32, reads uint32) roworder.Plan {
	p := roworder.Plan{Reads: int64(reads), Visits: make([]roworder.Visit, len(buf))}
	for i, v := range buf {
		p.Visits[i] = roworder.Visit{Row: int(v & 65535), Start: v>>16 == 1}
	}
	return p
}

func orderedCase(pos uintptr, p []uint32, reverse bool) bool {
	m, k := int(p[1]), int(p[2])
	if m <= 0 || m > 65536 || k <= 0 || k > 131068 || k%4 != 0 || m > wire.MaxInput/k {
		return false
	}
	pad := func(n int) int { return (n + 31) &^ 31 }
	a0 := 32
	b0 := a0 + pad(m*k)
	c0 := b0 + pad(4*k)
	i0 := c0 + pad(16*m)
	if len(p)*4 != i0+pad(8*m) {
		return false
	}
	a, b := region[int8](pos+uintptr(a0), m*k), region[int8](pos+uintptr(b0), 4*k)
	want := region[int32](pos+uintptr(c0), 4*m)
	buf := p[i0/4:]
	for _, v := range buf[:2*m] {
		if v>>16 > 1 {
			return false
		}
	}
	u, v := orderPlan(buf[:m], p[3]), orderPlan(buf[m:2*m], p[4])
	study, err := orderbench.Prepare(a, m, k, u, v)
	if err != nil || uint32(study.Factor.Classes()) != p[5] || uint32(study.Factor.References()) != p[6] {
		return false
	}
	words := study.Factor.WorkLen4()
	if words >= wire.MaxWork/4 {
		return false
	}
	// Independent completed table. It must survive all intervening
	// full products, even if their work buffers overwrite the same IDs.
	z, err := study.Factor.Partial4(b, region[uint32](workAddr, words))
	if err != nil {
		return false
	}
	partial := append([]int32(nil), z...)
	dst := region[int32](outputAddr, len(want)+1)
	for j := range study.Methods {
		id := j
		if reverse {
			id = len(study.Methods) - 1 - j
		}
		subject := study.Methods[id]
		wl := subject.Full.WorkLen4()
		if wl < 0 || wl >= wire.MaxWork/4 {
			return false
		}
		work := region[uint32](workAddr, wl+1)
		for _, x := range [...]int{id, subject.Full.Bytes(), 4 * wl, subject.Reads, subject.Starts, subject.RefBytes} {
			put(uint32(x))
		}
		for mode := range 2 {
			restore := mode == 0
			if reverse {
				restore = !restore
			}
			if restore && subject.Part == nil {
				continue
			}
			for i, w := range want {
				dst[i] = ^w
			}
			for i := range work {
				work[i] = 0x761ede33
			}
			dst[len(want)] = 0x2e67ab13
			used := allocated()
			out := dst[:len(want):len(want)]
			if restore {
				copy(z, partial)
				start()
				err = subject.Part.Restore4(out, z)
				end()
			} else {
				start()
				err = subject.Full.Mul4(out, b, work[:wl:wl])
				end()
			}
			if err != nil || used != allocated() || dst[len(want)] != 0x2e67ab13 || work[wl] != 0x761ede33 {
				return false
			}
			for i, w := range want {
				if out[i] != w {
					put(uint32(i + 1))
					put(uint32(out[i]))
					put(uint32(w))
					return false
				}
			}
			put(0)
		}
	}
	return true
}

func orderCases(header []uint32) bool {
	if header[1] < 8 || header[1] > wire.MaxInput/4 || header[3] > 1 || header[2] > 256 {
		return false
	}
	// Reverse execution without changing an operand's cache-set mapping.
	all := region[uint32](inputAddr, int(header[1]))
	var at [257]int
	at[0] = 8
	for i := uint32(0); i < header[2]; i++ {
		p := all[at[i]:]
		if len(p) < 8 || p[0] < 8 || p[0] > uint32(len(p)) {
			return false
		}
		at[i+1] = at[i] + int(p[0])
	}
	for i := uint32(0); i < header[2]; i++ {
		reset()
		j := i
		if header[3] == 1 {
			j = header[2] - 1 - i
		}
		if !orderedCase(inputAddr+uintptr(at[j])*4, all[at[j]:at[j+1]], header[3] == 1) {
			return false
		}
	}
	return at[header[2]] == len(all)
}
