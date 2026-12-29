//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func slotWordARM(dst *int32, rows *byte, w *uint32, m, pitchB, ng, variant int)

//go:noescape
func slotTurnARM(dst *int32, rows *byte, w *uint32, nbytes, pitchB, ng, variant int)

//go:noescape
func slotWideARM(dst *int32, rows *byte, w *uint32, m, pitchB, variant int)

// SlotPlan uses one of three topological orderings of the same loop.
// All formats come from PackRegPrefix. Only measured group counts are
// accepted so a missing kernel cannot silently enter a comparison.
type SlotPlan struct {
	*RegScanPlan
	variant int
}

func PackSlots(a []int8, m, k int, mode RegScanMode, variant int) (*SlotPlan, error) {
	if mode < RegWord || mode > RegWide || variant < 0 || variant > 2 {
		return nil, ErrShape
	}
	plan, err := PackRegPrefix(a, m, k, 16, mode)
	if err != nil {
		return nil, err
	}
	ng := plan.cuts.Groups()
	if ng != 3 && (ng < 5 || ng > 10) || m < 4 {
		return nil, ErrShape
	}
	return &SlotPlan{plan, variant}, nil
}

func (r *SlotPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if r == nil || r.RegScanPlan == nil || len(dst) != 4*r.cuts.m || len(b) != 4*r.cuts.k || len(w) < r.WorkLen4() {
		return ErrShape
	}
	p := &r.cuts
	// Same RHS table builder as regscan. Keep old measured symbols intact.
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return ErrShape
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

	if uintptr(unsafe.Pointer(&rows[0]))&3 != 0 {
		return ErrShape
	}

	if r.mode == RegWide && ng == 10 {
		slotWideARM(&dst[0], &rows[0], &table[0], p.m, 8*pitch, r.variant)
		return nil
	}
	turn := r.mode >= RegTurn && ng >= 5
	block := 4
	if ng&1 == 0 {
		block = 2
		if !turn && ng&3 == 0 {
			block = 1
		}
	}
	done := p.m / block * block
	if turn {
		slotTurnARM(&dst[0], &rows[0], &table[0], done*ng, 8*pitch, ng, r.variant)
	} else {
		slotWordARM(&dst[0], &rows[0], &table[0], done, 8*pitch, ng, r.variant)
	}
	if done < p.m {
		regByteARM(&dst[4*done], &rows[ng*done], &table[0], p.m-done, 8*pitch, ng)
	}
	return nil
}
