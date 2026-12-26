//go:build !armprobe && !purego

package indexpanel

//go:noescape
func wrapRows(dst *int32, masks, table *uint32, rows, id int, adjust *int64, delta int64)

func wrappedNative(dst []int32, u *Union, w []uint32, s *wrapState, centered bool) bool {
	id := u.groups - 3
	if len(u.positions) == 32 {
		id += 3
	}
	if centered {
		id += 6
	}
	wrapRows(&dst[0], &u.words[0], &w[0], len(u.words), id, &s.adjust[0], s.delta)
	return true
}
