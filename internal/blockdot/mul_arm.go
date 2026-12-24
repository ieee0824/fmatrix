//go:build arm.6 && !purego

package blockdot

//go:noescape
func row4(a, meta, right, sums *uint32, blocks, dx, dm int) int32

//go:noescape
func rowSkip(a, meta, right, sums *uint32, blocks, dx, dm int) int32

//go:noescape
func row8(a, right *uint32, blocks int) int32

func product(a *Matrix, dst []int32, work []uint32, skip bool) {
	at, tag := a.x, a.meta
	if a.dm == 0 {
		for i := range dst {
			dst[i] = row8(&a.data[at], &work[0], a.blocks)
			at += a.blocks * 16
		}
		return
	}
	sum := &work[a.blocks*32]
	dx, dm := 4*a.dx, 4*a.dm
	for i := range dst {
		if skip {
			dst[i] = rowSkip(&a.data[at], &a.data[tag], &work[0], sum, a.blocks, dx, dm)
		} else {
			dst[i] = row4(&a.data[at], &a.data[tag], &work[0], sum, a.blocks, dx, dm)
		}
		at += a.blocks * a.dx
		tag += a.blocks * a.dm
	}
}
