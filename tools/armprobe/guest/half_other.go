//go:build arm && armprobe && !columns && (!arm.6 || purego)

package main

// The three-way instruction study requires the ARMv6 assembly kernels.
func halfProduct([]int8, []int8, []int32, int, int, int, bool) bool { return false }

func octetProduct([]int8, []int8, []int32, int, int, bool, uint32) bool { return false }

func cellProduct([]int8, []int8, []int32, int, int, bool) bool { return false }
