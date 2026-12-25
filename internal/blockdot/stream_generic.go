//go:build (!arm64 && (!arm || !arm.6)) || purego

package blockdot

func streamDense([]int32, []uint32, []int8, int) bool { return false }

func (a *Slice4) stream(dst []int32, buf, extras []uint32) bool { return false }

func streamRaw([]int32, []int8, []uint32, []uint32, bool) bool { return false }
