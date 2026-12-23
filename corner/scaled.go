package corner

import "unsafe"

// ScaleInfo describes the exact normalization applied to the switch
// determinant. TimeShift is the base-2 logarithm of its common factor.
type ScaleInfo struct {
	TimeShift   uint8
	Shear       int64
	ResidueBits int
	Packed      bool
	Changes     int
}

// A negative owner is the complement of the slot index: this prefix
// has a zero level and its moment can occupy the entire payload.
type scaledEvent struct {
	id   int
	data uint32
}

// ScaledSwitchPlan stores one level/moment pair per folded update.
// A plan retains no input slices and can be shared across readers.
type ScaledSwitchPlan struct {
	m, k, n    int
	bias, mask uint32
	info       ScaleInfo
	signedLift bool
	shifts     []uint8
	events     []scaledEvent
	extra      []uint32
}

// ScaledSlot belongs to exactly one of the active or moment-only
// lists, or to neither. Its first four fields are loaded together on ARM.
type ScaledSlot struct {
	next, at, offset int
	data, high       uint32
	prev             int
}

// PrepareScaledSwitches factors powers of two out of the levels and
// their common time coordinate before testing the mixed output width.
// ErrWordRange indicates that the sufficient certificate failed.
func PrepareScaledSwitches(a, b *Matrix) (*ScaledSwitchPlan, error) {
	return prepareScaled(a, b, true)
}

func prepareScaled(a, b *Matrix, allowPacked bool) (*ScaledSwitchPlan, error) {
	wide, err := PrepareSwitches(a, b)
	if err != nil {
		return nil, err
	}
	p := &ScaledSwitchPlan{m: wide.m, k: wide.k, n: wide.n}
	if len(wide.events) == 0 {
		return p, nil
	}
	if wide.WorkLen() > int(^uint(0)>>1)-2 {
		return nil, ErrShape
	}
	p.shifts = scalePrefix(wide.events, wide.WorkLen())
	residue, d := commonShear(wide.events)
	lo, hi := scaledBounds(a, b, wide.events, p.shifts, d)
	if lo+hi >= wordLimit {
		return nil, ErrWordRange
	}
	p.signedLift = canLiftSigned(lo, hi, d, p.shifts, p.m)
	events, _ := foldChanges(wide.events, p.m, p.n)
	info := ScaleInfo{TimeShift: d, Shear: int64(residue), ResidueBits: 32, Changes: len(events)}
	p.mask, p.bias = ^uint32(0), uint32(lo)
	if lo+hi < 1<<16 {
		info.Packed = true
		info.ResidueBits = 16
		p.mask = 0xffff
	} else if c, ok := signedHalf(events, p.k, residue, d, true); ok {
		info.Packed = true
		info.Shear = c
	}
	info.Packed = info.Packed && allowPacked
	if !info.Packed {
		p.extra = make([]uint32, len(events))
	}
	p.events = make([]scaledEvent, len(events))
	p.info = info
	for i := range events {
		e := &events[i]
		// List heads 0,1 hold active levels. Heads 2,3 hold
		// inactive levels whose moments are still nonzero.
		id := e.owner + 2
		v := uint32(e.value) & p.mask
		h := quotient(e.moment, e.value, info.Shear, d) & p.mask
		if v == 0 {
			p.events[i] = scaledEvent{^id, h}
		} else if info.Packed {
			p.events[i] = scaledEvent{id, (v & 0xffff) | (h << 16)}
		} else {
			p.events[i] = scaledEvent{id, v}
			p.extra[i] = h
		}
	}
	return p, nil
}

// Dims returns the logical sizes of both operands.
func (p *ScaledSwitchPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// Info reports the representation actually selected at preparation.
func (p *ScaledSwitchPlan) Info() ScaleInfo { return p.info }

// Bytes counts retained array storage including per-owner shifts.
func (p *ScaledSwitchPlan) Bytes() int64 {
	return int64(cap(p.events))*int64(unsafe.Sizeof(scaledEvent{})) + 4*int64(cap(p.extra)) + int64(cap(p.shifts))
}

// WorkLen returns the number of ScaledSlots required by Mul.
func (p *ScaledSwitchPlan) WorkLen() int {
	if len(p.events) == 0 {
		return 0
	}
	return p.m + p.n + 4
}

// WorkBytes counts per-call scratch, without the result.
func (p *ScaledSwitchPlan) WorkBytes() int64 {
	return int64(p.WorkLen()) * int64(unsafe.Sizeof(ScaledSlot{}))
}

func (p *ScaledSwitchPlan) restore(dst []int64, z []uint32) {
	d := p.info.TimeShift
	if p.shifts == nil && d == 0 && p.mask == ^uint32(0) {
		lift(dst, z, p.n, p.bias)
		return
	}
	for i, base := 0, 0; i < p.m; i, base = i+1, base+p.n {
		shift := d
		if p.shifts != nil {
			shift += p.shifts[2+i]
		}
		var sum int64
		for j, v := range z[base : base+p.n] {
			s := shift
			if p.shifts != nil {
				s += p.shifts[p.m+2+j]
			}
			sum += (int64((v+p.bias)&p.mask) - int64(p.bias)) << s
			val := sum
			if i != 0 {
				val += dst[base-p.n+j]
			}
			dst[base+j] = val
		}
	}
}

// SMLAL interprets both inputs as signed 32-bit quantities. Allow its
// use only if the restored coefficient and every positive power-of-two
// multiplier fit. The generic path accepts the full one-word width.
func canLiftSigned(lo, hi uint64, d uint8, shifts []uint8, m int) bool {
	if lo > 1<<31 || hi >= 1<<31 {
		return false
	}
	left, right := uint8(0), uint8(0)
	for i, s := range shifts {
		if i < 2+m {
			left = max(left, s)
		} else {
			right = max(right, s)
		}
	}
	return left+right+d <= 30
}
