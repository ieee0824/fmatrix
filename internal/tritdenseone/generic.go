//go:build !arm.6 || purego

package tritdenseone

func native(*Plan, []int32, []int8, []uint32) bool { return false }
