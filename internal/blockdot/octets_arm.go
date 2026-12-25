//go:build arm.6 && armprobe && !purego

package blockdot

import "unsafe"

//go:noescape
func octetWords4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetIndex16(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetIndex12(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func frameFour(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func frameEight(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetSplit12(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetBase8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetPaired8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetRaw8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetWalk8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetJumpWords(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetJumpWalk(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func octetDirectChoice(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

// PackEntry4 includes a separate local rewrite of the existing counts
// in preparation time. No additional descriptor storage is allocated.
func PackEntry4(a []int8, m, k, mode int) (*Octets4, error) {
	switch mode {
	case DirectAll, DirectLocal, DirectBudget:
		return prepareFrameStream(a, m, k, mode)
	case JumpWords, JumpWalk:
		plain := mode == JumpWords
		underlying := Walk8
		if plain {
			underlying = Words8
		}
		q, err := PackOctets4(a, m, k, underlying)
		if err != nil {
			return nil, err
		}
		q.convertEntries(plain)
		return q, nil
	default:
		return PackOctets4(a, m, k, mode)
	}
}

func (q *Octets4) Ranges() (int, int, int, int) {
	return q.p.DensePairs(), q.p.DenseSegments(), q.p.MixedSegments(), q.p.ExtraRanges()
}

// The common probe uses an indirect call even for the four-word control.
// All methods use the exact same full signed right table.
//
//go:noinline
func (q *Octets4) Run(b []int8, w []uint32, dst []int32, fresh bool) bool {
	p := q.p
	if len(b) != 4*p.k || len(b)%16 != 0 || !wordAligned(b) || len(w) != q.WorkLen4() || len(dst) != 4*p.m || p.stride == 0 {
		return false
	}
	if fresh {
		cellAC(&b[0], &w[0], len(b)/16, nil)
		clear(w[len(b)/2:])
	}
	functions := [...]func(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int){
		streamSegments4, octetWords4, octetIndex16, octetIndex12, frameFour, frameEight,
		octetSplit12, octetBase8, octetBase8, octetPaired8, octetPaired8, octetRaw8, octetWalk8,
		octetJumpWords, octetJumpWalk,
		octetDirectChoice, octetDirectChoice, octetDirectChoice,
	}
	functions[q.mode](&w[0], &dst[0], &p.desc[0], unsafe.SliceData(p.sparse),
		unsafe.SliceData(p.dense), unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
	return true
}
