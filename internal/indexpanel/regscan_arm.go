//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func regByteARM(dst *int32, rows *byte, w *uint32, m, pitchB, ng int)

//go:noescape
func regWordARM(dst *int32, rows *byte, w *uint32, m, pitchB, ng int)

//go:noescape
func regTurnARM(dst *int32, rows *byte, w *uint32, nbytes, pitchB, ng int)

//go:noescape
func regWideARM(dst *int32, rows *byte, w *uint32, m, pitchB int)

func (r *RegScanPlan) scanNative(dst []int32, b []int8, w []uint32) bool {
	p := &r.cuts
	// All modes rebuild the same RHS. Keep the existing BitCutPlan
	// entry point unchanged for the frozen instruction-count series.
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	ng, scratch := p.Groups(), 64*p.MaxWidth()
	tmp, table := w[:scratch:scratch], w[scratch:]
	pitch := int(binary.LittleEndian.Uint16(p.data[1:]))
	at := stripHeader + ng*4
	for i := range ng {
		j := stripHeader + 4*i
		width := (int(p.data[j]) + 7) / 8
		q, off := int(p.data[j+3])+1, int(p.data[j+2])
		var pack [8]uint32
		for h := range width {
			for d, g := range p.data[at : at+8] {
				pack[d] = *(*uint32)(unsafe.Pointer(&b[4*int(g)]))
			}
			twinAllARM(&tmp[h*64], (*int8)(unsafe.Pointer(&pack[0])), 4, 2)
			at += 8
		}
		start := &table[2*(i*pitch+off)]
		switch width {
		case 1, 2:
			twinJoinARM(start, &p.data[at], &tmp[0], q, width)
		case 3:
			trioJoinARM(start, &p.data[at], &tmp[0], q)
		default:
			wideJoinARM(start, &p.data[at], &tmp[0], q, width)
		}
		at += width * q
	}
	rows := p.data[at:]

	if r.mode >= RegPad && uintptr(unsafe.Pointer(&rows[0]))&3 != 0 {
		return false
	}
	if r.mode == RegOriginal {
		switch {
		case ng == 16:
			return pitchNative(dst, table, rows, 8*pitch)
		case ng == 8:
			return stripEightNative(dst, table, rows, 8*pitch)
		case ng > 8:
			twinScanARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, ng)
		default:
			trioShortARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, ng)
		}
		return true
	}
	if ng == 2 || ng == 4 {
		mode := int(DuoIssue)
		if r.mode >= RegWord {
			mode = int(DuoEarly)
		}
		if ng == 2 {
			duoTwoARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, mode)
		} else {
			duoFourARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, mode)
		}
		return true
	}
	if r.mode == RegWide && ng == 10 {
		regWideARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch)
		return true
	}
	// Word loops end at a four-byte boundary. The bidirectional
	// loop also requires a whole number of forward/backward pairs.
	done := 0
	if r.mode >= RegWord {
		turn := r.mode >= RegTurn && ng >= 5 && ng <= 10
		block := 4
		if ng&1 == 0 {
			block = 2
			if !turn && ng&3 == 0 {
				block = 1
			}
		}
		done = p.m / block * block
		if done > 0 {
			if turn {
				regTurnARM(&dst[0], &rows[0], &table[0], done*ng, 8*pitch, ng)
			} else {
				regWordARM(&dst[0], &rows[0], &table[0], done, 8*pitch, ng)
			}
		}
	}
	if done < p.m {
		regByteARM(&dst[4*done], &rows[ng*done], &table[0], p.m-done, 8*pitch, ng)
	}
	return true
}
