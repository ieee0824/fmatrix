//go:build !arm64 || purego || armprobe

package trittail

func (*Plan) nativeThree([]int32, []int8, []uint32) bool { return false }
