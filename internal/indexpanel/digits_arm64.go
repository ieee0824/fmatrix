//go:build !purego && !armprobe

package indexpanel

//go:noescape
func gprRows(dst *int32, masks, table *uint32, rows, id int, even uint64)

func nativeDigits(dst []int32, u *Union, w []uint32, mode PivotMode, negate uint32) bool {
	id := u.groups - 3
	if len(u.positions) == 32 {
		id += 3
	}
	if mode == Half6 {
		id += 6
	}
	gprRows(&dst[0], &u.words[0], &w[0], len(u.words), id, uint64(negate))
	return true
}
