//go:build arm.6 && armprobe && shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Force both ARM entry points, check the packed stream independently,
// compare all four output lanes and keep sentinels on either side.
func checkShift48Kernel(m, phase int, chain bool) bool {
	const rows = 132
	var aw [32*rows + 4]uint32
	var packed [4*rows + 4]uint32
	var bw [132]uint32
	var dst [4*rows + 4]int32
	var w [1021]uint32
	at, wp := 1+phase, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	for i := range w {
		w[i] = signsGuard
	}
	for i := range packed {
		packed[i] = signsGuard
		dst[i] = signsGuard
	}
	raw := (*[128 * rows]int8)(unsafe.Pointer(&aw[at]))
	a := raw[:m*128]
	for i := range a {
		j := i / 128
		a[i] = -1
		if j == 0 || j >= 2 && j < 130 && j-2 == i%128 || j >= 130 && ((i*197>>3)+phase)&1 != 0 {
			a[i] = 1
		}
	}
	beforeA := aw
	data := (*[16 * rows]byte)(unsafe.Pointer(&packed[at]))
	p := SignShift48{data[:16*m], m}
	ok, valid := nativeShift48Pack(p.data, a, m)
	ref, e := PackSignShift48Go(a, m, 128)
	if !ok || !valid || e != nil || aw != beforeA {
		return false
	}
	for i, c := range ref.data {
		if p.data[i] != c {
			return false
		}
	}
	beforeP := packed
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(97*j-51*phase), int8(83*j+19*phase)
	}
	beforeB := bw
	out := dst[at : at+4*m]
	n := p.WorkLen4()
	if chain {
		q := (*SignChain48)(&p)
		n = q.WorkLen4()
		if !q.nativeChain48(out, b[:], w[wp:wp+n]) || q.nativeChain48(out, b[:], w[wp+1:wp+1+n]) {
			return false
		}
	} else if !p.nativeShift48(out, b[:], w[wp:wp+n]) || p.nativeShift48(out, b[:], w[wp+1:wp+1+n]) {
		return false
	}
	if beforeB != bw || beforeP != packed {
		return false
	}
	for i, v := range dst {
		j := i - at
		if j < 0 || j >= 4*m {
			if v != signsGuard || packed[i] != signsGuard {
				return false
			}
			continue
		}
		x := int32(0)
		for k := range 128 {
			x += int32(a[j/4*128+k]) * int32(b[4*k+j%4])
		}
		if x != v {
			return false
		}
	}
	for i, v := range w {
		if (i < wp || i >= wp+n) && v != signsGuard {
			return false
		}
	}
	if !chain && m == 1 && phase == 0 {
		for j := range a {
			for _, bad := range [...]int8{0, -128, 127, 2, -2} {
				a[j] = bad
				if signShift48PackARM(&data[0], &a[0], 1) == 0 {
					return false
				}
			}
			a[j] = 1
		}
	}
	return aw == beforeA
}

func CheckSignShift48ARM() bool {
	for phase := range 2 {
		for _, m := range [...]int{1, 2, 3, 4, 5, 6, 7, 8, 132} {
			if !checkShift48Kernel(m, phase, false) || !checkShift48Kernel(m, phase, true) {
				return false
			}
		}
	}
	return true
}
