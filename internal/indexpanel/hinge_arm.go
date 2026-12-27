//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func hingeReadARM(dst *int32, rows *byte, base *uint32, m, stepB, kind int)

func (p *HingePlan) nativeHinge(dst []int32, b []int8, w []uint32) bool {
	n, pitch, base := p.Groups(), p.Pitch(), int(p.data[1])
	head := hingeHead + 2*n
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[head]))&3 != 0 {
		return false
	}
	at := head + p.m*n
	tmp, table := w[:1024/n], w[1024/n:]
	for j := range n {
		pos := hingeHead + 2*j
		g, q := int(p.data[pos]), int(p.data[pos+1])
		ptr := base + (j/2)*pitch
		if j%2 == 0 {
			putRoundEntry(table, ptr, 0)
			ptr -= q
		} else {
			ptr++
		}
		if q == 0 {
			continue
		}
		twinAllARM(&tmp[0], &b[g*(512/n)], 4, 32/n)
		twinJoinARM(&table[2*ptr], &p.data[at], &tmp[0], q, 16/n)
		at += q * (16 / n)
	}
	kind := n
	if p.bytesOnly {
		kind = 0
	}
	hingeReadARM(&dst[0], &p.data[head], &table[2*base], p.m, 8*pitch, kind)
	return true
}
