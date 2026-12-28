//go:build arm.6 && armprobe && positionprobe && pairs512probe && arborprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"

	"fmatrix/internal/arbor"
)

// Position512 keeps the original allocation and layout. Both schedules
// for a layout use this dispatch path. The high bit is never serialized.
type Position512 Pairs512

const positionAlt Pairs512Mode = 128

func (p *Position512) Bytes() int    { return len(p.data) }
func (p *Position512) WorkLen4() int { return (*Pairs512)(p).WorkLen4() }

func PackPosition512(a []int8, m, k int, r *arbor.Recipe, extra []byte, before, after int, mode Pairs512Mode, alt bool) (*Position512, error) {
	switch mode {
	case PairsFour, PairsOldTop, PairsTop, PairsSerial:
	case PairsHalf, PairsJoin:
		if alt {
			return nil, ErrShape
		}
	default:
		return nil, ErrShape
	}
	p, err := PackPairs512(a, m, k, mode, r, extra, before, after)
	if err != nil {
		return nil, err
	}
	if alt {
		p.mode |= positionAlt
	}
	return (*Position512)(p), nil
}

func (p *Position512) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		copy := Pairs512(*p)
		copy.mode &^= positionAlt
		copy.pairsGo(dst, b, w)
		return nil
	}
	d := int(binary.LittleEndian.Uint16(p.data))
	base := &w[2]
	arborCenterARM(base, &w[0], &b[0], &p.data[2])
	if d > 0 {
		arborPairsARM(base, &w[258], &p.data[18], d)
	}
	x := p.data[p.start:]
	switch p.mode {
	case PairsFour:
		pairsFourARM(&dst[0], &x[0], &w[0], len(x))
	case PairsFour | positionAlt:
		pairsRotateARM(&dst[0], &x[0], &w[0], len(x))
	case PairsSerial:
		pairsSerialARM(&dst[0], &x[0], &w[0], len(x))
	case PairsSerial | positionAlt:
		pairsAhead512ARM(&dst[0], &x[0], &w[0], len(x))
	case PairsHalf:
		pairsHalfARM(&dst[0], &x[0], &w[0], len(x))
	case PairsJoin:
		pairsJoinARM(&dst[0], &x[0], &w[0], len(x))
	case PairsTop, PairsOldTop:
		pairsTopARM(&dst[0], &x[0], &w[0], len(x))
	case PairsTop | positionAlt, PairsOldTop | positionAlt:
		pairsRotate3ARM(&dst[0], &x[0], &w[0], len(x))
	default:
		return ErrShape
	}
	return nil
}
