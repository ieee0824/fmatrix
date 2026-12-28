//go:build !arm.6 || purego

package tritfew

func guardCount(dst []uint16, a []int8) { guardCountGo(dst, a) }
