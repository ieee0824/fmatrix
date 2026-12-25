package blockdot

import (
	"math"
	"unsafe"

	"fmatrix/colpair"
)

// Dense4 pads to the minimum width required by the four-column loop.
// An aligned, complete row is borrowed. Other inputs are copied.
type Dense4 struct {
	m, k, stride int
	data         []int8
}

func BindDense4(src []int8, m, k int) (*Dense4, error) {
	if !panelShape(m, k) || k > 131071 || len(src)/k != m || len(src)%k != 0 {
		return nil, ErrShape
	}
	stride := (k + 15) &^ 15
	if m > math.MaxInt/stride {
		return nil, ErrShape
	}
	a := &Dense4{m: m, k: k, stride: stride, data: src}
	if k != stride || uintptr(unsafe.Pointer(&src[0]))&3 != 0 {
		a.data = make([]int8, m*stride)
		for i := range m {
			copy(a.data[i*stride:], src[i*k:(i+1)*k])
		}
	}
	return a, nil
}

func (a *Dense4) Bytes() int    { return len(a.data) }
func (a *Dense4) WorkLen4() int { return naturalWords4(a.stride) }
func (a *Dense4) Right4(b []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(b) != 4*a.k || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	naturalRight4(b, buf[:a.WorkLen4()], false)
	return nil
}
func (a *Dense4) Mul4(dst []int32, buf []uint32) error {
	if a == nil || a.k == 0 || len(dst) != 4*a.m || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	if streamDense(dst, buf, a.data, a.stride) {
		return nil
	}
	for i := range a.m {
		densePanel(a.data[i*a.stride:(i+1)*a.stride], buf).put(dst, i)
	}
	return nil
}

// OffsetKind selects a signed four-column layout. The high halfword
// of each left record stores a byte offset into a 64 KiB right panel.
type OffsetKind uint8

const (
	OffsetCSR OffsetKind = iota
	OffsetNear1
	OffsetNear2
	OffsetShared
)
const segmentWords = 1 << 14

// Number of low bits skipped when writing the relative table slot.
// E.g. for four dual products a slot occupies 16 bytes, so j<<20
// encodes (16*j)<<16. A segment never addresses more than 64 KiB.
const (
	rawCSRShift    = 16
	rawPairShift   = 18
	panelCSRShift  = 19
	panelPairShift = 20
)

type Offset4 struct {
	m, k, work, extra int
	near              *Near
	shared            *Shared
	ends, items       []uint32
}

func (a *Offset4) Bytes() int    { return 4*(len(a.ends)+len(a.items)) + a.extra }
func (a *Offset4) Records() int  { return len(a.items) }
func (a *Offset4) WorkLen4() int { return a.work }

// PackOffset4 keeps the input values exact. Smaller addressable ranges
// can change the grouping of a row at a segment boundary.
func PackOffset4(src []int8, m, k int, kind OffsetKind) (*Offset4, error) {
	if !validShared(src, m, k) || !panelShape(m, k) || m > (math.MaxInt/4-k-1)/(k+16) {
		return nil, ErrShape
	}
	a := &Offset4{m: m, k: k}
	switch kind {
	case OffsetCSR:
		p, err := packCSRShift(src, m, k, panelCSRShift)
		if err != nil {
			return nil, err
		}
		a.ends, a.items = p.ends, p.items
		if len(p.items) > 0 {
			a.work = 2 * k
		}
	case OffsetNear1, OffsetNear2:
		p, err := packNearShift(src, m, k, int(kind), panelPairShift)
		if err != nil {
			return nil, err
		}
		a.ends, a.items, a.near, a.work = p.ends, p.items, p, p.WorkLen4()
	case OffsetShared:
		plan, err := colpair.Dense(src, m, k, colpair.Refine)
		if err != nil {
			return nil, ErrShape
		}
		p := packSharedShift(src, m, k, plan, panelPairShift)
		a.ends, a.items, a.shared, a.work = p.ends, p.items, p, p.WorkLen4()
		a.extra = 8 * len(p.pairs)
	default:
		return nil, ErrShape
	}
	return a, nil
}

func (a *Offset4) Right4(b []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(b) != 4*a.k || len(buf) < a.work {
		return ErrShape
	}
	if a.work == 0 {
		return nil
	}
	if a.near != nil {
		return a.near.Right4(b, buf)
	}
	if a.shared != nil {
		return a.shared.Right4(b, buf)
	}
	csrTable4(b, buf[:a.work])
	return nil
}

func (a *Offset4) Mul4(dst []int32, buf []uint32) error {
	if a == nil || a.k == 0 || len(dst) != 4*a.m || len(buf) < a.work {
		return ErrShape
	}
	if a.work == 0 {
		clear(dst)
		return nil
	}
	single := a.near == nil && a.shared == nil
	lo := 0
	if len(a.ends) == a.m {
		if streamOffsets(dst, buf, a.items, a.ends, single) {
			return nil
		}
		for i, v := range a.ends {
			hi := int(v)
			offsetPanel(a.items[lo:hi], buf, single).put(dst, i)
			lo = hi
		}
		return nil
	}
	g := (a.work + segmentWords - 1) / segmentWords
	for i := range a.m {
		var sums lanes
		for h, v := range a.ends[i*g : (i+1)*g] {
			hi := int(v)
			sums.add(offsetPanel(a.items[lo:hi], buf[h*segmentWords:], single))
			lo = hi
		}
		sums.put(dst, i)
	}
	return nil
}

// One word for columns 1,3 and one for 0,2. The ARM loop loads both
// with a single LDM instruction before four single-halfword MACs.
func scalarCSRTable4(b []int8, buf []uint32) {
	for i := 0; i < len(b); i += 4 {
		buf[i/2] = uint32(uint16(int16(b[i+1]))) | uint32(uint16(int16(b[i+3])))<<16
		buf[i/2+1] = uint32(uint16(int16(b[i]))) | uint32(uint16(int16(b[i+2])))<<16
	}
}
func scalarOffsetPanel(items, buf []uint32, single bool) (out lanes) {
	for _, w := range items {
		index := int(w >> 18)
		if single {
			x, y := buf[index], buf[index+1]
			z := int32(int16(w))
			out[0] += z * int32(int16(y))
			out[1] += z * int32(int16(x))
			out[2] += z * int32(int16(y>>16))
			out[3] += z * int32(int16(x>>16))
		} else {
			for j, x := range buf[index : index+4] {
				out[j] += int32(int8(w))*int32(int16(x)) + int32(int8(w>>8))*int32(int16(x>>16))
			}
		}
	}
	return
}
