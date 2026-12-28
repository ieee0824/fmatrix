//go:build !arm.6 || purego

package tritone

func native(*Plan, []int32, []int8, []uint32) bool { return false }
