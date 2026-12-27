//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe && (!arm || !arm.6 || purego))

package indexpanel

func reg23(dst []byte, a []int8, m int) bool { return words23(dst, a, m) }
