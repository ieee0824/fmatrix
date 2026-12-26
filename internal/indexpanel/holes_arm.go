//go:build arm.6 && armprobe && holesprobe && !purego

package indexpanel

//go:noescape
func halfOmissions(dst *int32, src *byte, w *uint32, rows, second, stride int)

//go:noescape
func omittedRows(dst *int32, src *byte, w *uint32, rows, count int, seed uint64)

//go:noescape
func omitTable(dst *uint32, keys *uint16, delta *uint64, n int, seed uint64)

func holeTableNative(w []uint32, keys []uint16, d *[32]uint64, seed uint64) bool {
	// The small deltas are on a Go stack and need only word alignment.
	omitTable(&w[0], &keys[0], &d[0], len(keys), seed)
	return true
}

func (p *Holes) holeNative(dst []int32, w []uint32, correction int64) int {
	if p.six {
		return 0
	}
	halfOmissions(&dst[0], &p.data[0], &w[0], p.m, p.second, p.stride)
	return p.m
}
func skipNative(dst []int32, data []byte, w []uint32, m, count int, seed uint64) bool {
	omittedRows(&dst[0], &data[0], &w[0], m, count, seed)
	return true
}
