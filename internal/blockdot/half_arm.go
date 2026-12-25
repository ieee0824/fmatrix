//go:build arm.6 && armprobe && !purego

package blockdot

import "unsafe"

//go:noescape
func halfTable4(src *int8, dst *uint32, n int)

//go:noescape
func halfNoTable4(src *int8, dst *uint32, n int)

//go:noescape
func halfRows4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m int)

//go:noescape
func halfSegments4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func rawPairRows4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m int)

//go:noescape
func rawPairSegments4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

// HalfProbe4 binds a validated natural-order stream to one of three
// right representations. All three execute the same Go call sequence.
// This restricted experiment requires k divisible by 16 and aligned B.
type HalfProbe4 struct {
	form func(*int8, *uint32, int)
	one  func(*uint32, *int32, *uint32, *uint32, *int8, *uint32, int)
	many func(*uint32, *int32, *uint32, *uint32, *int8, *uint32, int, int)
	a    *Patch4
	b    *int8
	ptr  *uint32
	y    *int32
}

func (q *HalfProbe4) Bind(p *Patch4, b []int8, w []uint32, y []int32, mode int) bool {
	if p == nil || p.stride == 0 || p.m == 0 || len(p.pairs) != 0 || p.k%16 != 0 || len(b) != 4*p.k ||
		len(y) != 4*p.m || !wordAligned(b) || uintptr(unsafe.Pointer(unsafe.SliceData(p.dense)))&3 != 0 {
		return false
	}
	switch mode {
	case 0:
		if len(w) != 2*p.k {
			return false
		}
		q.form, q.one, q.many = tableDense4, streamRows4, streamSegments4
		q.ptr = &w[0]
	case 1:
		if len(w) != p.k {
			return false
		}
		q.form, q.one, q.many = halfTable4, halfRows4, halfSegments4
		q.ptr = &w[0]
	case 2:
		if len(w) != 0 {
			return false
		}
		q.form, q.one, q.many = halfNoTable4, rawPairRows4, rawPairSegments4
		q.ptr = (*uint32)(unsafe.Pointer(&b[0]))
	default:
		return false
	}
	q.a, q.b, q.y = p, &b[0], &y[0]
	return true
}

//go:noinline
func (q *HalfProbe4) Run(fresh bool) {
	a := q.a
	if fresh {
		q.form(q.b, q.ptr, a.k/4)
	}
	if len(a.desc) == a.m {
		q.one(q.ptr, q.y, &a.desc[0], unsafe.SliceData(a.sparse), unsafe.SliceData(a.dense),
			unsafe.SliceData(a.outside), a.m)
	} else {
		q.many(q.ptr, q.y, &a.desc[0], unsafe.SliceData(a.sparse), unsafe.SliceData(a.dense),
			unsafe.SliceData(a.outside), a.m, len(a.desc)/a.m)
	}
}
