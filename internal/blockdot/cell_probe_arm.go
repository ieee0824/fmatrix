//go:build arm.6 && armprobe && !purego

package blockdot

import "unsafe"

//go:noescape
func cellAC(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cellAB(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cellAD(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cell16(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cell4(src *int8, dst *uint32, n int, order *byte)

// CellProbe4 holds a private copy of the input and its order. All four
// modes consume the same ARMv6 stream reader, including the short tail.
type CellProbe4 struct {
	*Patch4
	order cellOrder
	form  func(*int8, *uint32, int, *byte)
}

func PackCellProbe4(src []int8, m, k, mode int) (*CellProbe4, error) {
	if k%4 != 0 || mode < 0 || mode > 3 {
		return nil, ErrShape
	}
	p, err := PackChain4(src, m, k, false, false)
	if err != nil || p.stride == 0 {
		return nil, ErrShape
	}
	q := &CellProbe4{Patch4: p, form: cellAC}
	switch mode {
	case 1:
		q.order = chooseCells(p, 16)
		switch q.order.codes[0] {
		case 1:
			q.form = cellAB
		case 2:
			q.form = cellAD
		}
	case 2:
		q.order = chooseCells(p, 2)
		q.form = cell16
	case 3:
		q.order = chooseCells(p, 0)
		q.form = cell4
	}
	return q, nil
}

func (q *CellProbe4) Codes() []byte { return q.order.codes }
func (q *CellProbe4) Groups() int   { return q.cellGroups() }

//go:noinline
func (q *CellProbe4) Run(b []int8, w []uint32, y []int32, fresh bool) bool {
	p := q.Patch4
	if len(b) != 4*p.k || !wordAligned(b) || len(w) != 2*((p.k+15)&^15) || len(y) != 4*p.m ||
		uintptr(unsafe.Pointer(unsafe.SliceData(p.dense)))&3 != 0 {
		return false
	}
	if fresh {
		q.form(&b[0], &w[0], p.k/4, unsafe.SliceData(q.order.codes))
		clear(w[2*p.k:])
	}
	if len(p.desc) == p.m {
		streamRows4(&w[0], &y[0], &p.desc[0], unsafe.SliceData(p.sparse), unsafe.SliceData(p.dense),
			unsafe.SliceData(p.outside), p.m)
	} else {
		streamSegments4(&w[0], &y[0], &p.desc[0], unsafe.SliceData(p.sparse), unsafe.SliceData(p.dense),
			unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
	}
	return true
}
