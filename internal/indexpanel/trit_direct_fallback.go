//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func tritDirectDual(dst []byte, a []int8, m int) bool {
	return tritDirectDualGo(dst, a, m)
}
