//go:build !arm64 || purego

package blockdot

func naturalWords4(width int) int                       { return 2 * width }
func naturalRight4(b []int8, buf []uint32, paired bool) { denseRight4(b, buf) }
