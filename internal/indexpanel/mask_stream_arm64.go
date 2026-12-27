//go:build !armprobe && !purego

package indexpanel

//go:noescape
func maskStreamRows(dst *int32, masks *byte, table *uint32, count, id int)

func maskStreamRun(dst []int32, masks []byte, w []uint32, m, width, id int) int {
	count := m / 8
	if width == 32 {
		id += 8
	}
	if count > 0 {
		maskStreamRows(&dst[0], &masks[0], &w[0], count, id)
	}
	return 8 * count
}
