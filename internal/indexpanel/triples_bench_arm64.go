//go:build chainbench && !purego && !armprobe

package indexpanel

// SplitTripleBenchmark returns the two hot loops for isolated measurements.
// The row phase must use the same arguments and table as the preceding fill.
func SplitTripleBenchmark(plan Product, dst []int32, b []int8, work []uint32) (fill, rows func()) {
	if len(b) != 512 || len(work) != plan.WorkLen4() || !quotaNative(b, work) {
		panic("triple split layout")
	}
	switch p := plan.(type) {
	case *Circle:
		if len(dst) != 4*(len(p.words)/3) {
			panic("circle rows")
		}
		return func() { fillCircle(work, b, true) }, func() { adjacentRows(&dst[0], &p.words[0], &work[0], len(p.words)/3, p.schedule) }
	case *Triples:
		if len(dst) != 4*(len(p.words)/3) {
			panic("triple rows")
		}
		return func() { p.fill(work, b, true) }, func() { p.rows(dst, work, true) }
	default:
		panic("unknown split plan")
	}
}
