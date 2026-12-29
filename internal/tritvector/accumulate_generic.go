//go:build !arm64 || purego

package tritvector

func add2Native([]int32, []byte, []int8, int) bool { return false }
