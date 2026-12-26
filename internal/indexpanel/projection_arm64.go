//go:build !armprobe && !purego

package indexpanel

//go:noescape
func projectionRows(dst *int32, words, table *uint32, rows, groups int, starts, widths *[5]int)

func projectNative(dst []int32, words, w []uint32, groups int, starts, widths *[5]int) bool {
	projectionRows(&dst[0], &words[0], &w[0], len(words), groups, starts, widths)
	return true
}
